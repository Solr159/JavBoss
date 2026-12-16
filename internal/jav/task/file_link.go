package task

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"javboss/internal/db"
	"javboss/internal/models"
	"javboss/internal/util"
)

type fileLink struct {
	batch    *Batch
	task     *models.JavScrapeFileTask
	video    *db.JavScanVideo
	recorder steps
}

func (batch *Batch) link(ctx context.Context, task *models.JavScrapeFileTask) error {
	select {
	case linkSlots <- struct{}{}:
		defer func() { <-linkSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	task.Started = now()
	if err := progress(batch.store.SaveFileTask(task)); err != nil {
		return err
	}

	video, err := batch.store.GetVideoForJavScan(ctx, task.LocationID)
	if err != nil {
		return err
	}
	if video == nil || task.VideoID != 0 && video.VideoID != task.VideoID {
		return errors.New("video location missing or replaced")
	}

	link := fileLink{
		batch: batch,
		task:  task,
		video: video,
		recorder: steps{
			list:  &task.Steps,
			flush: func() error { return progress(batch.store.SaveFileTask(task)) },
		},
	}
	forcedCode := forcedJavScrapeCode(video.JavScrapeOverride)
	if err := link.check(forcedCode); err != nil || task.Status == "skipped" {
		return err
	}
	filename := filepath.Base(filepath.FromSlash(video.Filename))
	candidates := javScrapeCodesForVideo(filename, forcedCode)
	return link.identify(ctx, forcedCode, candidates)
}

func (link fileLink) check(forcedCode string) error {
	video := link.video
	if strings.EqualFold(strings.TrimSpace(video.JavScrapeOverride), models.JavScrapeOverrideSkip) {
		link.task.Status = "skipped"
		return link.recorder.skip("check", "override")
	}
	if forcedCode == "" && video.JavID == nil && video.DurationSec > 0 && video.DurationSec < 900 {
		link.task.Status = "skipped"
		return link.recorder.skip("check", "short")
	}
	check := models.JavScrapeStep{Name: "check", Status: "success"}
	if forcedCode != "" {
		check.Data = map[string]any{"code": forcedCode}
	}
	return link.recorder.record(check)
}

func (link fileLink) identify(ctx context.Context, forcedCode string, candidates util.JavCodeCandidates) error {
	codes := candidates.All()
	if len(codes) == 0 {
		if err := link.recorder.record(models.JavScrapeStep{Name: "identify", Status: "not_found"}); err != nil {
			return err
		}
		return link.clearInvalid(ctx, errUnmatched)
	}
	if forcedCode != "" && forcedCode != codes[0] {
		codes = append([]string{forcedCode}, codes...)
	}
	video, task := link.video, link.task
	reuse := video.JavID != nil && slices.ContainsFunc(codes, func(code string) bool {
		return matchesJavCode(video.JavCode, code)
	})
	task.Code = codes[0]
	if reuse {
		task.Code = video.JavCode
	}
	if forcedCode == "" || !reuse {
		step := models.JavScrapeStep{Name: "identify", Status: "success", Data: map[string]any{"codes": codes}}
		if err := link.recorder.record(step); err != nil {
			return err
		}
	}
	if reuse {
		return link.save(ctx, "existing_link", *video.JavID)
	}
	return link.resolveMovie(ctx, forcedCode, codes, candidates)
}

func (link fileLink) resolveMovie(ctx context.Context, forcedCode string, codes []string, candidates util.JavCodeCandidates) error {
	name := "link"
	if link.video.JavID != nil {
		mismatch := models.JavScrapeStep{Name: "link_mismatch", Status: "success", Data: map[string]any{"code": link.video.JavCode}}
		if err := link.recorder.record(mismatch); err != nil {
			return err
		}
		name = "replace_link"
	}
	key, _ := json.Marshal([]any{forcedCode, candidates})
	movie := models.JavScrapeMovieTask{Code: link.task.Code}
	resolve := func(workCtx context.Context, job *models.JavScrapeMovieTask, shared *flight) error {
		return link.batch.resolve(workCtx, job, codes, candidates, shared)
	}
	job, err := link.batch.shared(ctx, "resolve:"+string(key), movie, link.task, resolve)
	if err != nil {
		if job.Status == "unmatched" || job.Status == "failed" {
			return link.clearInvalid(ctx, err)
		}
		return err
	}
	link.task.Code = job.Code
	return link.save(ctx, name, job.JavID)
}

func (link fileLink) save(ctx context.Context, name string, movieID int64) error {
	err := link.recorder.run(ctx, name, func(ctx context.Context) (stepResult, error) {
		data := map[string]any{"code": link.task.Code}
		if name == "replace_link" {
			data["previous_code"] = link.video.JavCode
		}
		return stepResult{data: data}, link.batch.store.LinkScanLocation(ctx, link.video, movieID)
	})
	if err != nil {
		return err
	}
	link.task.JavID = movieID
	link.task.Status = "pending"
	return nil
}

func (link fileLink) clearInvalid(ctx context.Context, cause error) error {
	if link.video.JavID == nil || ctx.Err() != nil {
		return cause
	}
	err := link.recorder.run(ctx, "clear_link", func(ctx context.Context) (stepResult, error) {
		return stepResult{data: map[string]any{"code": link.video.JavCode}}, link.batch.store.ClearScanLocationLink(ctx, link.video)
	})
	if err != nil {
		return err
	}
	return cause
}
