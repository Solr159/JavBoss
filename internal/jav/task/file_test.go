package task

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/jav/scrape"
	"javboss/internal/models"
)

func TestJavScrapeCodesForVideo(test *testing.T) {
	for _, tc := range []struct {
		filename, forced          string
		censored, uncensored, all []string
	}{
		{"ABC-001 DEF-002.mp4", "XYZ-999", []string{"XYZ-999"}, []string{"XYZ-999"}, []string{"XYZ-999"}},
		{"IPX-633.mp4", "", []string{"IPX-633"}, []string{"IPX-633"}, []string{"IPX-633"}},
		{"HEYZO-0945.mp4", "", []string{"HEYZO-945"}, []string{"HEYZO-0945"}, []string{"HEYZO-945", "HEYZO-0945"}},
		{"PT-82.mp4", "", []string{"PT-082"}, []string{"PT-82"}, []string{"PT-082", "PT-82"}},
		{"030919_047.mp4", "", nil, []string{"030919_047"}, []string{"030919_047"}},
		{"IPX-714C.mp4", "", []string{"IPX-714", "IPX-714C"}, nil, []string{"IPX-714", "IPX-714C"}},
	} {
		test.Run(tc.filename, func(test *testing.T) {
			got := javScrapeCodesForVideo(tc.filename, tc.forced)
			if !slices.Equal(got.Censored, tc.censored) || !slices.Equal(got.Uncensored, tc.uncensored) || !slices.Equal(got.All(), tc.all) {
				test.Fatalf("candidates = %+v, all = %v, want %+v", got, got.All(), tc)
			}
		})
	}
}

func TestForcedJavScrapeCodeSupportsManualOverride(test *testing.T) {
	got := forcedJavScrapeCode(":manual:abc-001")
	if got != "ABC-001" {
		test.Fatalf("forcedJavScrapeCode() = %q, want ABC-001", got)
	}
}

func TestJavScrapeCodesForVideoFC2(test *testing.T) {
	for _, tc := range []struct{ filename, override string }{
		{"hhd800.com@FC2PPV-0012345.mp4", ""},
		{"ABC-001.mp4", "FC2-PPV-0012345"},
		{"ABC-001.mp4", ":manual:fc2ppv0012345"},
		{"ABC-001.mp4", ":manual:FC2_PPV_0012345"},
	} {
		got := javScrapeCodesForVideo(tc.filename, forcedJavScrapeCode(tc.override))
		want := []string{"FC2-PPV-0012345"}
		if !slices.Equal(got.FC2, want) || !slices.Equal(got.All(), want) || len(got.Censored)+len(got.Uncensored) != 0 {
			test.Fatalf("filename=%s override=%s: got %+v, want only FC2 %v", tc.filename, tc.override, got, want)
		}
	}
}

func TestManualFC2LinkOnRescan(test *testing.T) {
	conn, err := db.Open(filepath.Join(test.TempDir(), "scan.db"))
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() {
		if sqlDB, err := conn.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	prev := db.SetDefault(db.NewStore(conn))
	test.Cleanup(func() { db.SetDefault(prev) })

	dir := models.Directory{Path: test.TempDir()}
	video := models.Video{Fingerprint: "manual-fc2"}
	canonical := models.Jav{Code: "FC2-PPV-0012345"}
	different := models.Jav{Code: "FC2-PPV-12345"}
	for _, row := range []any{&dir, &video, &canonical, &different} {
		if err := conn.Create(row).Error; err != nil {
			test.Fatal(err)
		}
	}
	loc, err := db.Default().UpsertVideoLocation(test.Context(), video.ID, dir.ID, "manual.mp4", time.Now())
	if err != nil {
		test.Fatal(err)
	}
	manual, err := db.Default().SaveManualJavInfoAndLinkVideoLocations(test.Context(), &scrape.JavInfo{
		Code: "FC2PPV0012345", Title: "Manual", Provider: scrape.ProviderManualScrape,
	}, video.ID)
	if err != nil || manual == nil {
		test.Fatalf("save manual record: %v", err)
	}

	for _, tc := range []struct {
		name, override string
		linked         *int64
		want           int64
	}{
		{"preserve manual", manual.Code, &manual.ID, manual.ID},
		{"preserve equivalent spelling", "FC2_PPV_0012345", &manual.ID, manual.ID},
		{"respect leading zeros", manual.Code, &different.ID, manual.ID},
		{"prefer exact local code", manual.Code, nil, manual.ID},
		{"fall back to canonical code", "FC2_PPV_0012345", nil, canonical.ID},
	} {
		test.Run(tc.name, func(test *testing.T) {
			if err := conn.Model(&video).UpdateColumn("jav_scrape_override", models.JavScrapeOverrideManualPrefix+tc.override).Error; err != nil {
				test.Fatal(err)
			}
			if err := conn.Model(loc).UpdateColumn("jav_id", tc.linked).Error; err != nil {
				test.Fatal(err)
			}
			batch, err := Start(test.Context(), dir.ID, "test", nil)
			if err != nil {
				test.Fatal(err)
			}
			defer batch.Finish(nil)
			row, err := batch.Queue(loc.ID, video.ID)
			if err != nil {
				test.Fatal(err)
			}
			if err := batch.Run(row); err != nil {
				test.Fatal(err)
			}
			if tc.linked != nil && *tc.linked == tc.want {
				if len(row.Steps) != 2 || row.Steps[1].Name != "existing_link" || row.Steps[1].Status != "success" || row.Steps[1].Data["code"] != row.Code {
					test.Fatalf("expected a single existing link check after eligibility, got %+v", row.Steps)
				}
			} else if tc.linked != nil {
				if len(row.Steps) != 5 || row.Steps[2].Name != "link_mismatch" || row.Steps[4].Name != "replace_link" {
					test.Fatalf("expected replacement, got %+v", row.Steps)
				}
			} else if len(row.Steps) != 4 || row.Steps[2].Name != "local" || row.Steps[3].Name != "link" {
				test.Fatalf("expected local lookup and new link, got %+v", row.Steps)
			}
			got, err := db.Default().GetVideoForJavScan(test.Context(), loc.ID)
			if err != nil || got == nil || got.JavID == nil || *got.JavID != tc.want {
				test.Fatalf("scan result = %+v, err = %v, want jav_id %d", got, err, tc.want)
			}
		})
	}
}

type noMatchCache struct {
	fakeCache
	onLookup func()
}

func (cache *noMatchCache) Get(string, time.Time) ([]byte, bool, error) {
	if cache.onLookup != nil {
		cache.onLookup()
	}
	return []byte(`{"status":"not_found"}`), true, nil
}

func TestRecheckAutomaticLinks(test *testing.T) {
	conn, err := db.Open(filepath.Join(test.TempDir(), "links.db"))
	if err != nil {
		test.Fatal(err)
	}
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := conn.DB(); sqlDB.Close() }()
	defer scrape.SetCache(nil)
	dir := models.Directory{Path: test.TempDir()}
	video := models.Video{Fingerprint: "rescan"}
	old, replacement := models.Jav{Code: "ABC-001"}, models.Jav{Code: "DEF-002"}
	copyLoc := models.VideoLocation{Filename: "ABC-001.mp4", RelativePath: "ABC-001.mp4"}
	for _, row := range []any{&dir, &video, &old, &replacement} {
		if err := conn.Create(row).Error; err != nil {
			test.Fatal(err)
		}
	}
	copyLoc.VideoID, copyLoc.DirectoryID, copyLoc.JavID = video.ID, dir.ID, &old.ID
	if err := conn.Create(&copyLoc).Error; err != nil {
		test.Fatal(err)
	}

	for _, tc := range []struct {
		filename, status, step string
		want                   int64
	}{
		{"DEF-002 ABC-001-CD1.mp4", "pending_cover", "existing_link", old.ID},
		{"DEF-002.mp4", "pending_cover", "replace_link", replacement.ID},
		{"收藏.mp4", "unmatched", "clear_link", 0},
		{"XYZ-900.mp4", "unmatched", "clear_link", 0},
		{"XYZ-901.mp4", "canceled", "metadata", old.ID},
		{"XYZ-902.mp4", "failed", "clear_link", 0},
	} {
		test.Run(tc.filename, func(test *testing.T) {
			loc := models.VideoLocation{VideoID: video.ID, DirectoryID: dir.ID, Filename: tc.filename, RelativePath: tc.filename, JavID: &old.ID}
			if err := conn.Create(&loc).Error; err != nil {
				test.Fatal(err)
			}
			batch := newBatch(test)
			cache := &noMatchCache{}
			if tc.status == "canceled" {
				cache.onLookup = batch.cancel
			}
			if tc.status == "failed" {
				// Simulate a lookup that timed out for another file in this batch.
				key, _ := json.Marshal([]any{"", javScrapeCodesForVideo(tc.filename, "")})
				_, _ = batch.shared(test.Context(), "resolve:"+string(key), models.JavScrapeMovieTask{}, nil, func(context.Context, *models.JavScrapeMovieTask, *flight) error {
					return context.DeadlineExceeded
				})
			}
			scrape.SetCache(cache)
			row, err := batch.Queue(loc.ID, video.ID)
			if err != nil {
				test.Fatal(err)
			}
			err = batch.Link(row)
			if row.Status != tc.status || len(row.Steps) == 0 || row.Steps[len(row.Steps)-1].Name != tc.step || (tc.status == "unmatched" && !errors.Is(err, errUnmatched)) {
				test.Fatalf("task %+v, err %v", row, err)
			}
			if tc.status == "canceled" && (row.Error != "" || !errors.Is(err, context.Canceled)) {
				test.Fatalf("unexpected cancellation: task error %q, returned %v", row.Error, err)
			}
			if tc.status == "failed" && (!errors.Is(err, context.DeadlineExceeded) || row.Error == "") {
				test.Fatalf("original failure lost: %v", err)
			}
			got, err := store.GetVideoForJavScan(test.Context(), loc.ID)
			if err != nil || got == nil || (tc.want == 0 && got.JavID != nil) || (tc.want != 0 && (got.JavID == nil || *got.JavID != tc.want)) {
				test.Fatalf("location %+v, err %v, want %d", got, err, tc.want)
			}
			if tc.status == "failed" {
				// A retry should read the current filename and discard the old failure.
				const newPath = "renamed/DEF-002.mp4"
				if _, err := store.UpdateVideoLocationPath(test.Context(), loc.ID, newPath, time.Now()); err != nil {
					test.Fatal(err)
				}
				// A rename is visible even before the user retries the task.
				files, err := store.VideoScrapes(test.Context(), video.ID)
				if err != nil {
					test.Fatal(err)
				}
				index := slices.IndexFunc(files, func(file db.ScrapeListItem) bool { return file.ID == row.ID })
				if index < 0 || files[index].Filename != newPath || files[index].VideoID != video.ID {
					test.Fatalf("missing renamed file in video tasks: %+v", files)
				}
				for query, want := range map[string]int64{newPath: 1, tc.filename: 0} {
					page, err := store.ScrapePage(test.Context(), dir.ID, "", query, 0)
					if err != nil || page.Total != want {
						test.Fatalf("search %q: total %d, want %d, err %v", query, page.Total, want, err)
					}
				}
				if _, err := store.ClaimScrape(test.Context(), row.ID, 99); !errors.Is(err, db.ErrScrapeBusy) {
					test.Fatalf("renamed file retry during scan: %v", err)
				}
				if err := batch.Finish(nil); err != nil {
					test.Fatal(err)
				}
				retry, err := store.ClaimScrape(test.Context(), row.ID, 99)
				if err != nil {
					test.Fatal(err)
				}
				batch, err := Start(test.Context(), 0, "retry", nil)
				if err != nil {
					test.Fatal(err)
				}
				defer batch.Finish(nil)
				if retry.VideoID != video.ID {
					test.Fatalf("retry video id: %d", retry.VideoID)
				}
				if err := batch.Link(&retry); err != nil || retry.JavID != replacement.ID || retry.Error != "" {
					test.Fatalf("retry %+v, err %v", retry, err)
				}
				detail, err := store.ScrapeDetail(test.Context(), row.ID)
				if err != nil || detail.Filename != newPath {
					test.Fatalf("retry path %q, err %v", detail.Filename, err)
				}
			}
		})
	}
	snapshot, err := store.GetVideoForJavScan(test.Context(), copyLoc.ID)
	if err != nil || snapshot == nil || snapshot.JavID == nil || *snapshot.JavID != old.ID {
		test.Fatalf("other file changed: %+v, err %v", snapshot, err)
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", ":manual:ABC-001").Error; err != nil {
		test.Fatal(err)
	}
	if err := store.ClearScanLocationLink(test.Context(), snapshot); err == nil {
		test.Fatal("stale unlink accepted")
	}
}

func TestSkippedFileStaysActiveUntilPublished(t *testing.T) {
	for _, tc := range []struct {
		reason string
		video  db.JavScanVideo
	}{
		{"override", db.JavScanVideo{JavScrapeOverride: models.JavScrapeOverrideSkip}},
		{"short", db.JavScanVideo{DurationSec: 60}},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			file := models.JavScrapeFileTask{Status: models.ScrapeScraping}
			link := fileLink{task: &file, video: &tc.video, recorder: steps{
				list: &file.Steps,
				flush: func() error {
					if file.Status != models.ScrapeScraping {
						t.Fatalf("published %q before file completion", file.Status)
					}
					return nil
				},
			}}
			if err := link.check(""); err != nil {
				t.Fatal(err)
			}
			finishFile(&file, nil)
			if file.Status != "skipped" || file.Finished == 0 || len(file.Steps) != 1 || file.Steps[0].SkipReason != tc.reason {
				t.Fatalf("skipped result: %+v", file)
			}
		})
	}
}

func TestDirectoryTakesOverStandaloneScrape(test *testing.T) {
	conn := openTaskDB(test)
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	defer db.SetDefault(prev)
	ctx := test.Context()
	check := func(err error) {
		test.Helper()
		if err != nil {
			test.Fatal(err)
		}
	}
	dir := models.Directory{Path: test.TempDir()}
	video := models.Video{Fingerprint: "takeover", JavScrapeOverride: models.JavScrapeOverrideSkip}
	check(conn.Create(&dir).Error)
	check(conn.Create(&video).Error)
	loc, err := store.UpsertVideoLocation(ctx, video.ID, dir.ID, "test.mp4", time.Now())
	check(err)
	walk, err := Start(ctx, dir.ID, "manual", nil)
	check(err)

	claim := func() (models.JavScrapeFileTask, error) {
		return store.ClaimVideoScrape(ctx, video.ID, loc.ID, scanID())
	}
	standalone, err := claim()
	check(err)
	single, err := Start(ctx, 0, "retry", nil)
	check(err)
	defer single.Finish(nil)

	// Pause the standalone worker inside its stage while the older directory
	// batch reaches this file. Its deferred save must not overwrite the result.
	err = single.runLink(&standalone, func(active context.Context, file *models.JavScrapeFileTask) error {
		check(store.SaveFileTask(file))
		if _, err := claim(); !errors.Is(err, db.ErrScrapeBusy) {
			test.Fatalf("retry while running: %v", err)
		}
		queued, err := walk.Queue(loc.ID, video.ID)
		check(err)
		if queued.ID != file.ID || queued.ScanID >= file.ScanID {
			test.Fatalf("expected older directory batch to reuse task %d", file.ID)
		}
		if _, err := claim(); !errors.Is(err, db.ErrScrapeBusy) {
			test.Fatalf("retry while queued: %v", err)
		}
		if active.Err() == nil {
			test.Fatal("standalone worker was not canceled on enqueue")
		}
		check(walk.Run(queued))
		return active.Err()
	})
	if !errors.Is(err, context.Canceled) {
		test.Fatalf("standalone result: %v", err)
	}
	var stored models.JavScrapeFileTask
	check(conn.First(&stored, standalone.ID).Error)
	if stored.ScanID != walk.ID() || stored.Status != "skipped" || stored.Finished == 0 {
		test.Fatalf("directory result: %+v", stored)
	}
	if _, err := claim(); !errors.Is(err, db.ErrScrapeBusy) {
		test.Fatalf("video retry before directory scan finished: %v", err)
	}
	check(walk.Finish(nil))
	retry, err := claim()
	check(err)
	check(single.runLink(&retry, func(current context.Context, file *models.JavScrapeFileTask) error {
		// A delayed stage with the larger standalone ID must not steal execution.
		if err := single.Link(&standalone); !errors.Is(err, context.Canceled) || current.Err() != nil {
			test.Fatalf("stale stage: %v, retry: %v", err, current.Err())
		}
		file.Status = "success"
		return nil
	}))
}

func TestIdentifyStepPersistsCandidateGroups(t *testing.T) {
	store := taskDB(t)
	dir, err := store.CreateDirectory(t.Context(), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	scrape.SetCache(&noMatchCache{})
	defer scrape.SetCache(nil)
	batch := newBatch(t)
	for _, test := range []struct {
		filename                         string
		codes, censored, uncensored, fc2 []string
	}{
		{"FUN2048.mp4", []string{"FUN-2048", "FUN2048"}, []string{"FUN-2048"}, []string{"FUN2048", "FUN-2048"}, nil},
		{"FC2PPV0012345.mp4", []string{"FC2-PPV-0012345"}, nil, nil, []string{"FC2-PPV-0012345"}},
	} {
		t.Run(test.filename, func(t *testing.T) {
			video := models.Video{Fingerprint: test.filename}
			if err := store.CreateVideo(t.Context(), &video); err != nil {
				t.Fatal(err)
			}
			loc, err := store.UpsertVideoLocation(t.Context(), video.ID, dir.ID, test.filename, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			row, err := batch.Queue(loc.ID, video.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := batch.Link(row); !errors.Is(err, errUnmatched) {
				t.Fatalf("expected a cache miss, got %v", err)
			}
			detail, err := store.ScrapeDetail(t.Context(), row.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(detail.Steps) < 2 || detail.Steps[1].Name != "identify" {
				t.Fatalf("missing identification step: %+v", detail.Steps)
			}
			data, err := json.Marshal(detail.Steps[1].Data)
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Codes  []string            `json:"codes"`
				Groups map[string][]string `json:"codes_by_group"`
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(result.Codes, test.codes) || !slices.Equal(result.Groups["censored"], test.censored) ||
				!slices.Equal(result.Groups["uncensored"], test.uncensored) || !slices.Equal(result.Groups["fc2"], test.fc2) {
				t.Fatalf("unexpected identification data: %s", data)
			}
		})
	}
}
