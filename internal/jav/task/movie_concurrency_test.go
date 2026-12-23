package task

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"gorm.io/gorm"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/models"
)

func TestMovieStageWaitsForCapacity(test *testing.T) {
	for _, outcome := range []string{"release", "cancel"} {
		test.Run(outcome, func(test *testing.T) {
			synctest.Test(test, func(test *testing.T) {
				ctx, cancel := context.WithCancel(test.Context())
				defer cancel()
				slots := make(chan struct{}, 1)
				slots <- struct{}{}
				started := make(chan struct{})
				done := make(chan error, 1)
				ran := false
				go func() {
					done <- runMovieStage(ctx, slots, started, func() error {
						ran = true
						return nil
					})
				}()
				synctest.Wait()
				select {
				case <-started:
					test.Fatal("reported execution before acquiring a slot")
				default:
				}
				if outcome == "cancel" {
					cancel()
					if err := <-done; !errors.Is(err, context.Canceled) || ran {
						test.Fatalf("canceled stage ran=%v err=%v", ran, err)
					}
					select {
					case <-started:
						test.Fatal("canceled stage reported execution")
					default:
					}
					return
				}
				<-slots
				<-started
				if err := <-done; err != nil || !ran || len(slots) != 0 {
					test.Fatalf("released stage ran=%v slots=%d err=%v", ran, len(slots), err)
				}
			})
		})
	}
}

func setupCoverMovie(test *testing.T) (*db.Store, *models.Jav) {
	test.Helper()
	store := taskDB(test)
	ctx := test.Context()
	if _, err := store.CreateDirectory(ctx, test.TempDir(), false); err != nil {
		test.Fatal(err)
	}
	movie, err := store.CreateScanJav(ctx, &scrape.JavInfo{Code: "ABC-001"})
	if err != nil {
		test.Fatal(err)
	}
	return store, movie
}

func TestQueuedCoverBlocksRetries(test *testing.T) {
	for _, previous := range []bool{false, true} {
		test.Run(fmt.Sprintf("previous=%t", previous), func(test *testing.T) {
			store, movie := setupCoverMovie(test)
			ctx := test.Context()
			if previous {
				if err := store.SaveMovieTask(&models.JavScrapeMovieTask{JavID: movie.ID, Status: "success", Started: 1, Finished: 2}); err != nil {
					test.Fatal(err)
				}
			}
			// Keep the sibling outside the running scan so only the movie can block its retry.
			priorScan := newBatch(test)
			sibling := queueMovieFile(test, priorScan, movie, "old.mp4")
			sibling.Status, sibling.Finished = "success", 2
			if err := store.SaveFileTask(sibling); err != nil {
				test.Fatal(err)
			}
			if err := priorScan.Finish(nil); err != nil {
				test.Fatal(err)
			}
			batch := newBatch(test)
			file := queueMovieFile(test, batch, movie, "new.mp4")
			file.Status = models.ScrapePendingCover
			if err := store.SaveFileTask(file); err != nil {
				test.Fatal(err)
			}
			if before, err := store.ScrapeDetail(ctx, sibling.ID); err != nil || !before.CanRetry {
				test.Fatalf("sibling before cover queue: %+v err=%v", before, err)
			}
			for range cap(coverSlots) {
				coverSlots <- struct{}{}
			}
			done := make(chan error, 1)
			go func() { done <- batch.Complete(file) }()
			defer func() {
				batch.cancel()
				defer func() {
					for range cap(coverSlots) {
						<-coverSlots
					}
				}()
				select {
				case err := <-done:
					if !errors.Is(err, context.Canceled) {
						test.Errorf("cancel waiting file: %v", err)
					}
					job, err := store.MovieTask(ctx, movie.ID)
					if (previous && (err != nil || job.Status != "success" || job.Finished != 2)) || (!previous && !errors.Is(err, gorm.ErrRecordNotFound)) {
						test.Errorf("canceled before cover slot: %+v err=%v", job, err)
					}
					if after, err := store.ScrapeDetail(ctx, sibling.ID); err != nil || !after.CanRetry {
						test.Errorf("sibling after cover cancellation: %+v err=%v", after, err)
					}
				case <-time.After(3 * time.Second):
					test.Error("cancellation blocked on cover capacity")
				}
			}()
			for deadline := time.Now().Add(3 * time.Second); ; {
				detail, err := store.ScrapeDetail(ctx, sibling.ID)
				if err == nil && !detail.CanRetry {
					break
				}
				if time.Now().After(deadline) {
					test.Fatalf("waiting for pending job: %+v err=%v", detail, err)
				}
				time.Sleep(time.Millisecond)
			}
			detail, err := store.ScrapeDetail(ctx, sibling.ID)
			if err != nil || detail.Status != "success" || detail.CanRetry {
				test.Fatalf("finished sibling: %+v err=%v", detail, err)
			}
			if _, err := store.ClaimScrape(ctx, sibling.ID, 99); !errors.Is(err, db.ErrScrapeBusy) {
				test.Fatalf("retry: %v", err)
			}
			if _, err := store.ClaimVideoScrape(ctx, sibling.VideoID, sibling.LocationID, scanID()); !errors.Is(err, db.ErrScrapeBusy) {
				test.Fatalf("video retry: %v", err)
			}
		})
	}
}

func TestCoverHandoff(test *testing.T) {
	for _, outcome := range []string{"changed code", "download error"} {
		test.Run(outcome, func(test *testing.T) {
			store, movie := setupCoverMovie(test)
			ctx := test.Context()
			if outcome == "download error" {
				cover.Init(test.TempDir(), func(context.Context, string) (*bool, int64, error) { return nil, 0, errors.New("cover lookup failed") })
				defer cover.Init("", nil)
			}
			batch := newBatch(test)
			for _, path := range []string{"first.mp4", "cached.mp4"} {
				file := queueMovieFile(test, batch, movie, path)
				file.Steps = []models.JavScrapeStep{{Name: "link", Status: "success"}}
				if outcome == "changed code" {
					file.Code = "OLD-001"
				}
				complete, err := batch.PrepareCover(file)
				if outcome == "changed code" {
					if err == nil || complete != nil {
						test.Fatalf("unexpected metadata handoff: callback=%t err=%v", complete != nil, err)
					}
					detail, err := store.ScrapeDetail(ctx, file.ID)
					if err != nil || detail.FileStatus != "failed" || detail.Finished == 0 || detail.MovieStage() != models.MovieStageCover || detail.CanRetry {
						test.Fatalf("cover failure: %+v err=%v", detail, err)
					}
					continue
				}
				if err != nil || complete == nil {
					test.Fatalf("missing metadata handoff: %v", err)
				}
				if err := complete(); err != nil {
					test.Fatal(err)
				}
				detail, err := store.ScrapeDetail(ctx, file.ID)
				if err != nil || detail.Status != "partial" || detail.MovieStage() != models.MovieStageEnrichment || len(detail.Steps) < 3 || detail.Steps[1].Status != "failed" || detail.Steps[2].Name != "studio" {
					test.Fatalf("recoverable download failure: %+v err=%v", detail, err)
				}
			}
			if err := batch.Finish(nil); err != nil {
				test.Fatal(err)
			}
			page, err := store.ScrapePage(ctx, batch.row.DirectoryID, "processed", "", 0)
			if err != nil || len(page.Tasks) != 2 || !page.Tasks[0].CanRetry || !page.Tasks[1].CanRetry {
				test.Fatalf("retry after scan: %+v err=%v", page, err)
			}
		})
	}
}
