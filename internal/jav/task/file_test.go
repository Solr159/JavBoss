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

func TestJavScrapeCodesForVideo(t *testing.T) {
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
		t.Run(tc.filename, func(t *testing.T) {
			got := javScrapeCodesForVideo(tc.filename, tc.forced)
			if !slices.Equal(got.Censored, tc.censored) || !slices.Equal(got.Uncensored, tc.uncensored) || !slices.Equal(got.All(), tc.all) {
				t.Fatalf("candidates = %+v, all = %v, want %+v", got, got.All(), tc)
			}
		})
	}
}

func TestForcedJavScrapeCodeSupportsManualOverride(t *testing.T) {
	got := forcedJavScrapeCode(":manual:abc-001")
	if got != "ABC-001" {
		t.Fatalf("forcedJavScrapeCode() = %q, want ABC-001", got)
	}
}

func TestJavScrapeCodesForVideoFC2(t *testing.T) {
	for _, tc := range []struct{ filename, override string }{
		{"hhd800.com@FC2PPV-0012345.mp4", ""},
		{"ABC-001.mp4", "FC2-PPV-0012345"},
		{"ABC-001.mp4", ":manual:fc2ppv0012345"},
		{"ABC-001.mp4", ":manual:FC2_PPV_0012345"},
	} {
		got := javScrapeCodesForVideo(tc.filename, forcedJavScrapeCode(tc.override))
		want := []string{"FC2-PPV-0012345"}
		if !slices.Equal(got.FC2, want) || !slices.Equal(got.All(), want) || len(got.Censored)+len(got.Uncensored) != 0 {
			t.Fatalf("filename=%s override=%s: got %+v, want only FC2 %v", tc.filename, tc.override, got, want)
		}
	}
}

func TestManualFC2LinkOnRescan(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "scan.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := conn.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	prev := db.SetDefault(db.NewStore(conn))
	t.Cleanup(func() { db.SetDefault(prev) })

	dir := models.Directory{Path: t.TempDir()}
	video := models.Video{Fingerprint: "manual-fc2"}
	canonical := models.Jav{Code: "FC2-PPV-0012345"}
	different := models.Jav{Code: "FC2-PPV-12345"}
	for _, row := range []any{&dir, &video, &canonical, &different} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	loc, err := db.Default().UpsertVideoLocation(t.Context(), video.ID, dir.ID, "manual.mp4", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	manual, err := db.Default().SaveManualJavInfoAndLinkVideoLocations(t.Context(), &scrape.JavInfo{
		Code: "FC2PPV0012345", Title: "Manual", Provider: scrape.ProviderManualScrape,
	}, video.ID)
	if err != nil || manual == nil {
		t.Fatalf("save manual record: %v", err)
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
		t.Run(tc.name, func(t *testing.T) {
			if err := conn.Model(&video).UpdateColumn("jav_scrape_override", models.JavScrapeOverrideManualPrefix+tc.override).Error; err != nil {
				t.Fatal(err)
			}
			if err := conn.Model(loc).UpdateColumn("jav_id", tc.linked).Error; err != nil {
				t.Fatal(err)
			}
			b, err := Start(t.Context(), dir.ID, "test", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Finish(nil)
			row, err := b.Queue(loc.ID, video.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Run(row); err != nil {
				t.Fatal(err)
			}
			if tc.linked != nil && *tc.linked == tc.want {
				if len(row.Steps) != 2 || row.Steps[1].Name != "existing_link" || row.Steps[1].Status != "success" || row.Steps[1].Data["code"] != row.Code {
					t.Fatalf("expected a single existing link check after eligibility, got %+v", row.Steps)
				}
			} else if tc.linked != nil {
				if len(row.Steps) != 5 || row.Steps[2].Name != "link_mismatch" || row.Steps[4].Name != "replace_link" {
					t.Fatalf("expected replacement, got %+v", row.Steps)
				}
			} else if len(row.Steps) != 4 || row.Steps[2].Name != "local" || row.Steps[3].Name != "link" {
				t.Fatalf("expected local lookup and new link, got %+v", row.Steps)
			}
			got, err := db.Default().GetVideoForJavScan(t.Context(), loc.ID)
			if err != nil || got == nil || got.JavID == nil || *got.JavID != tc.want {
				t.Fatalf("scan result = %+v, err = %v, want jav_id %d", got, err, tc.want)
			}
		})
	}
}

type noMatchCache struct {
	fakeCache
	onLookup func()
}

func (c *noMatchCache) Get(string, time.Time) ([]byte, bool, error) {
	if c.onLookup != nil {
		c.onLookup()
	}
	return []byte(`{"status":"not_found"}`), true, nil
}

func TestRecheckAutomaticLinks(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	prev := db.SetDefault(store)
	defer func() { db.SetDefault(prev); sqlDB, _ := conn.DB(); sqlDB.Close() }()
	defer scrape.SetCache(nil)
	dir := models.Directory{Path: t.TempDir()}
	video := models.Video{Fingerprint: "rescan"}
	old, replacement := models.Jav{Code: "ABC-001"}, models.Jav{Code: "DEF-002"}
	copyLoc := models.VideoLocation{Filename: "ABC-001.mp4", RelativePath: "ABC-001.mp4"}
	for _, row := range []any{&dir, &video, &old, &replacement} {
		if err := conn.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	copyLoc.VideoID, copyLoc.DirectoryID, copyLoc.JavID = video.ID, dir.ID, &old.ID
	if err := conn.Create(&copyLoc).Error; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		filename, status, step string
		want                   int64
	}{
		{"DEF-002 ABC-001-CD1.mp4", "pending", "existing_link", old.ID},
		{"DEF-002.mp4", "pending", "replace_link", replacement.ID},
		{"收藏.mp4", "unmatched", "clear_link", 0},
		{"XYZ-900.mp4", "unmatched", "clear_link", 0},
		{"XYZ-901.mp4", "canceled", "metadata", old.ID},
		{"XYZ-902.mp4", "failed", "clear_link", 0},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			loc := models.VideoLocation{VideoID: video.ID, DirectoryID: dir.ID, Filename: tc.filename, RelativePath: tc.filename, JavID: &old.ID}
			if err := conn.Create(&loc).Error; err != nil {
				t.Fatal(err)
			}
			b := newBatch(t)
			cache := &noMatchCache{}
			if tc.status == "canceled" {
				cache.onLookup = b.cancel
			}
			if tc.status == "failed" {
				// Simulate a lookup that timed out for another file in this batch.
				key, _ := json.Marshal([]any{"", javScrapeCodesForVideo(tc.filename, "")})
				_, _ = b.shared(t.Context(), "resolve:"+string(key), models.JavScrapeMovieTask{}, nil, func(context.Context, *models.JavScrapeMovieTask, *flight) error {
					return context.DeadlineExceeded
				})
			}
			scrape.SetCache(cache)
			row, err := b.Queue(loc.ID, video.ID)
			if err != nil {
				t.Fatal(err)
			}
			err = b.Link(row)
			if row.Status != tc.status || len(row.Steps) == 0 || row.Steps[len(row.Steps)-1].Name != tc.step || (tc.status == "unmatched" && !errors.Is(err, errUnmatched)) {
				t.Fatalf("task %+v, err %v", row, err)
			}
			if tc.status == "canceled" && (row.Error != "" || !errors.Is(err, context.Canceled)) {
				t.Fatalf("unexpected cancellation: task error %q, returned %v", row.Error, err)
			}
			if tc.status == "failed" && (!errors.Is(err, context.DeadlineExceeded) || row.Error == "") {
				t.Fatalf("original failure lost: %v", err)
			}
			got, err := store.GetVideoForJavScan(t.Context(), loc.ID)
			if err != nil || got == nil || (tc.want == 0 && got.JavID != nil) || (tc.want != 0 && (got.JavID == nil || *got.JavID != tc.want)) {
				t.Fatalf("location %+v, err %v, want %d", got, err, tc.want)
			}
			if tc.status == "failed" {
				// A retry should read the current filename and discard the old failure.
				const newPath = "renamed/DEF-002.mp4"
				if _, err := store.UpdateVideoLocationPath(t.Context(), loc.ID, newPath, time.Now()); err != nil {
					t.Fatal(err)
				}
				// A rename is visible even before the user retries the task.
				files, err := store.VideoScrapes(t.Context(), video.ID)
				if err != nil {
					t.Fatal(err)
				}
				index := slices.IndexFunc(files, func(f db.ScrapeListItem) bool { return f.ID == row.ID })
				if index < 0 || files[index].Filename != newPath || files[index].VideoID != video.ID {
					t.Fatalf("missing renamed file in video tasks: %+v", files)
				}
				for query, want := range map[string]int64{newPath: 1, tc.filename: 0} {
					page, err := store.ScrapePage(t.Context(), dir.ID, "", query, 0)
					if err != nil || page.Total != want {
						t.Fatalf("search %q: total %d, want %d, err %v", query, page.Total, want, err)
					}
				}
				retry, err := store.ClaimScrape(t.Context(), row.ID)
				if err != nil {
					t.Fatal(err)
				}
				batch, err := Start(t.Context(), 0, "retry", nil)
				if err != nil {
					t.Fatal(err)
				}
				defer batch.Finish(nil)
				if retry.VideoID != video.ID {
					t.Fatalf("retry video id: %d", retry.VideoID)
				}
				if err := batch.Link(&retry); err != nil || retry.JavID != replacement.ID || retry.Error != "" {
					t.Fatalf("retry %+v, err %v", retry, err)
				}
				detail, err := store.ScrapeDetail(t.Context(), row.ID)
				if err != nil || detail.Filename != newPath {
					t.Fatalf("retry path %q, err %v", detail.Filename, err)
				}
			}
		})
	}
	snapshot, err := store.GetVideoForJavScan(t.Context(), copyLoc.ID)
	if err != nil || snapshot == nil || snapshot.JavID == nil || *snapshot.JavID != old.ID {
		t.Fatalf("other file changed: %+v, err %v", snapshot, err)
	}
	if err := conn.Model(&video).UpdateColumn("jav_scrape_override", ":manual:ABC-001").Error; err != nil {
		t.Fatal(err)
	}
	if err := store.ClearScanLocationLink(t.Context(), snapshot); err == nil {
		t.Fatal("stale unlink accepted")
	}
}
