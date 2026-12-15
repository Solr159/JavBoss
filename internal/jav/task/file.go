package task

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"javboss/internal/jav/scrape"
	"javboss/internal/models"
	"javboss/internal/util"
)

var errUnmatched = errors.New("no matching movie")
var linkSlots = make(chan struct{}, 8)
var movieSlots = make(chan struct{}, 8)

func (b *Batch) Queue(location, video int64, path string) (*models.JavScrapeTask, error) {
	t := &models.JavScrapeTask{DirectoryID: b.row.DirectoryID, ScanID: b.ID(), Sequence: b.sequence.Add(1), LocationID: location, VideoID: video, Filename: path, Status: "pending"}
	return t, progress(b.store.QueueScrape(t))
}

// Run keeps individual retries synchronous through both stages.
func (b *Batch) Run(t *models.JavScrapeTask) error {
	if err := b.Link(t); err != nil || t.JavID == 0 {
		return err
	}
	return b.Complete(t)
}

// Link hands successfully linked files back to the scanner for the movie queue.
func (b *Batch) Link(t *models.JavScrapeTask) error {
	return b.runStage(t, linkSlots, b.link)
}

func (b *Batch) Complete(t *models.JavScrapeTask) error {
	return b.runStage(t, movieSlots, b.complete)
}

func (b *Batch) runStage(t *models.JavScrapeTask, slots chan struct{}, run func(context.Context, *models.JavScrapeTask) error) (err error) {
	ctx, cancel := context.WithCancel(b.ctx)
	defer cancel()
	coordinator.Lock()
	file := &activeFile{scanID: t.ScanID, cancel: cancel}
	if prior := coordinator.tasks[t.ID]; prior != nil {
		if prior.scanID > t.ScanID {
			coordinator.Unlock()
			return context.Canceled
		}
		prior.cancel()
	}
	coordinator.tasks[t.ID] = file
	coordinator.Unlock()
	defer func() {
		coordinator.Lock()
		if coordinator.tasks[t.ID] == file {
			delete(coordinator.tasks, t.ID)
		}
		coordinator.Unlock()
	}()
	if b.row.Trigger == "retry" {
		ctx = scrape.RefreshMovie(ctx)
	}
	defer func() {
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		if errors.Is(err, context.Canceled) {
			t.Status = "canceled"
			if n := len(t.Steps); n > 0 && t.Steps[n-1].Status == "running" {
				t.Steps[n-1].Status = "canceled"
				t.Steps[n-1].Finished = now()
			}
		} else if err != nil {
			t.Error = displayError(err)
			t.Status = "failed"
			if errors.Is(err, errUnmatched) {
				t.Status = "unmatched"
			}
		}
		if t.Status != "pending" {
			t.Finished = now()
		}
		if e := progress(b.store.SaveTask(t)); e != nil {
			err = e
		}
	}()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	t.Status = "running"
	return run(ctx, t)
}

func (b *Batch) link(ctx context.Context, t *models.JavScrapeTask) error {
	t.Started = now()
	if err := progress(b.store.SaveTask(t)); err != nil {
		return err
	}

	v, err := b.store.GetVideoForJavScan(ctx, t.LocationID)
	if err != nil {
		return err
	}
	if v == nil || t.VideoID != 0 && v.VideoID != t.VideoID {
		return errors.New("video location missing or replaced")
	}

	t.VideoID = v.VideoID
	if t.Filename == "" {
		t.Filename = v.Filename
	}
	r := steps{list: &t.Steps, flush: func() error { return progress(b.store.SaveTask(t)) }}
	forced := forcedJavScrapeCode(v.JavScrapeOverride)
	if strings.EqualFold(strings.TrimSpace(v.JavScrapeOverride), models.JavScrapeOverrideSkip) {
		t.Status = "skipped"
		return r.skip("check", "override")
	}
	if forced == "" && v.JavID == nil && v.DurationSec > 0 && v.DurationSec < 900 {
		t.Status = "skipped"
		return r.skip("check", "short")
	}

	check := models.JavScrapeStep{Name: "check", Status: "success"}
	if forced != "" {
		check.Data = map[string]any{"code": forced}
	}
	if err = r.record(check); err != nil {
		return err
	}
	candidates := javScrapeCodesForVideo(filepath.Base(filepath.FromSlash(v.Filename)), forced)
	local := candidates.All()
	clearInvalidLink := func(cause error) error {
		if v.JavID == nil || ctx.Err() != nil {
			return cause
		}
		if err := r.run(ctx, "clear_link", func(ctx context.Context) (stepResult, error) {
			return stepResult{data: map[string]any{"code": v.JavCode}}, b.store.ClearScanLocationLink(ctx, v)
		}); err != nil {
			return err
		}
		return cause
	}
	if len(local) == 0 {
		if err = r.record(models.JavScrapeStep{Name: "identify", Status: "not_found"}); err != nil {
			return err
		}
		return clearInvalidLink(errUnmatched)
	}
	if forced != "" && forced != local[0] {
		local = append([]string{forced}, local...)
	}
	reuse := v.JavID != nil && slices.ContainsFunc(local, func(code string) bool {
		return matchesJavCode(v.JavCode, code)
	})
	t.Code = local[0]
	if reuse {
		t.Code = v.JavCode
	}
	if forced == "" || !reuse {
		if err = r.record(models.JavScrapeStep{Name: "identify", Status: "success", Data: map[string]any{"codes": local}}); err != nil {
			return err
		}
	}

	var movieID int64
	linkStep := "link"
	if reuse {
		movieID = *v.JavID
		linkStep = "existing_link"
	} else {
		if v.JavID != nil {
			if err = r.record(models.JavScrapeStep{Name: "link_mismatch", Status: "success", Data: map[string]any{"code": v.JavCode}}); err != nil {
				return err
			}
			linkStep = "replace_link"
		}
		key, _ := json.Marshal([]any{forced, candidates})
		job, err := b.shared(ctx, "resolve:"+string(key), models.JavScrapeJob{Code: t.Code}, t, func(work context.Context, j *models.JavScrapeJob, f *flight) error {
			return b.resolve(work, j, local, candidates, f)
		})
		if err != nil {
			if job.Status == "unmatched" || job.Status == "failed" {
				return clearInvalidLink(err)
			}
			return err
		}
		movieID, t.Code = job.JavID, job.Code
	}
	if err = r.run(ctx, linkStep, func(ctx context.Context) (stepResult, error) {
		data := map[string]any{"code": t.Code}
		if linkStep == "replace_link" {
			data["previous_code"] = v.JavCode
		}
		return stepResult{data: data}, b.store.LinkScanLocation(ctx, v, movieID)
	}); err != nil {
		return err
	}
	t.JavID = movieID
	t.Status = "pending"
	return nil
}

func (b *Batch) complete(ctx context.Context, t *models.JavScrapeTask) error {
	if _, err := b.enrich(ctx, t); err != nil {
		// A saved movie error follows the shared job on subsequent retries.
		// Storage failures without a movie result belong to this file run.
		if ctx.Err() == nil {
			j, readErr := b.store.MovieJob(ctx, t.JavID)
			if readErr != nil || j.Finished == 0 || j.Status != "failed" {
				return err
			}
		}
	}
	t.Status = "success"
	return ctx.Err()
}

func (b *Batch) resolve(ctx context.Context, j *models.JavScrapeJob, codes []string, candidates util.JavCodeCandidates, f *flight) error {
	r := steps{list: &j.Steps, flush: func() error { return f.publish(j.Steps) }}
	for _, c := range codes {
		existing, err := b.store.GetJavByCode(ctx, c)
		if err != nil {
			return err
		}
		if existing != nil {
			j.JavID, j.Code = existing.ID, existing.Code
			return r.record(models.JavScrapeStep{Name: "local", Status: "success", Data: map[string]any{"code": j.Code}})
		}
	}
	if err := r.record(models.JavScrapeStep{Name: "local", Status: "not_found"}); err != nil {
		return err
	}
	var info *scrape.JavInfo
	err := r.run(ctx, "metadata", func(ctx context.Context) (stepResult, error) {
		var e error
		info, e = scrape.ResolveJavByCodes(ctx, candidates)
		if e != nil {
			return stepResult{}, e
		}
		return stepResult{data: map[string]any{"code": info.Code, "title": info.Title}}, nil
	})
	if errors.Is(err, scrape.ErrNotFound) {
		return errUnmatched
	}
	if err != nil {
		return err
	}
	return r.run(ctx, "save", func(ctx context.Context) (stepResult, error) {
		m, e := b.store.CreateScanJav(ctx, info)
		if e != nil {
			return stepResult{}, e
		}
		j.JavID, j.Code = m.ID, m.Code
		return stepResult{data: map[string]any{"code": j.Code}}, nil
	})
}

func matchesJavCode(linked, candidate string) bool {
	if strings.EqualFold(strings.TrimSpace(linked), candidate) {
		return true
	}
	fc2, ok := util.NormalizeFC2Code(candidate)
	if !ok {
		return false
	}
	current, ok := util.NormalizeFC2Code(linked)
	return ok && current == fc2
}

func javScrapeCodesForVideo(filename, forcedCode string) util.JavCodeCandidates {
	forcedCode = strings.TrimSpace(forcedCode)
	if fc2, ok := util.NormalizeFC2Code(forcedCode); ok {
		return util.JavCodeCandidates{FC2: []string{fc2}}
	}
	if forcedCode != "" {
		return util.JavCodeCandidates{Censored: []string{forcedCode}, Uncensored: []string{forcedCode}}
	}
	return util.ExtractJavCodeCandidates(filename)
}

func forcedJavScrapeCode(override string) string {
	override = util.NormalizeJavScrapeOverride(override)
	if override == "" || override == models.JavScrapeOverrideSkip {
		return ""
	}
	return strings.TrimPrefix(override, models.JavScrapeOverrideManualPrefix)
}
