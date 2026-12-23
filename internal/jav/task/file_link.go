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

// fileLink 只在一次关联过程中使用。video 是读取时的快照，task 保存本次处理结果。
type fileLink struct {
	batch    *Batch
	task     *models.JavScrapeFileTask
	video    *db.JavScanVideo
	recorder steps
}

// link 先核对文件位置和视频身份，再检查跳过规则、识别番号并建立关联。
func (batch *Batch) link(ctx context.Context, task *models.JavScrapeFileTask) error {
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
		return link.skip("override")
	}
	// 短片过滤只用于未关联且未手动指定番号的视频。
	if forcedCode == "" && video.JavID == nil && video.DurationSec > 0 && video.DurationSec < 900 {
		return link.skip("short")
	}
	check := models.JavScrapeStep{Name: "check", Status: "success"}
	if forcedCode != "" {
		check.Data = map[string]any{"code": forcedCode}
	}
	return link.recorder.record(check)
}

func (link fileLink) skip(reason string) error {
	// 步骤会立即写入运行记录，文件的最终状态只在结束时发布。
	if err := link.recorder.skip("check", reason); err != nil {
		return err
	}
	link.task.Status = "skipped"
	return nil
}

// 先用候选番号核对已有关联。匹配时直接复用，避免再次查询外部数据源。
func (link fileLink) identify(ctx context.Context, forcedCode string, candidates util.JavCodeCandidates) error {
	codes := candidates.All()
	if len(codes) == 0 {
		if err := link.recorder.record(models.JavScrapeStep{Name: "identify", Status: "not_found"}); err != nil {
			return err
		}
		return link.clearInvalid(ctx, errUnmatched)
	}
	// 规范化后的番号可能与手动输入不同，本地查询优先保留原始写法。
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
		// 同一番号可以命中多条规则。保留各组原始顺序，同时兼容使用合并列表的客户端。
		step := models.JavScrapeStep{Name: "identify", Status: "success", Data: map[string]any{
			"codes": codes,
			"codes_by_group": map[string][]string{
				"censored":   candidates.Censored,
				"uncensored": candidates.Uncensored,
				"fc2":        candidates.FC2,
			},
		}}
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
	// 此时还没有目标影片 ID。手动番号和候选集都相同的文件可以共享一次查询。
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

// 关联写入成功后才设置 JavID，扫描器据此决定是否把文件交给影片队列。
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
	return nil
}

// 无法识别番号或重新查找失败时清理失效关联。取消任务时保留原关联。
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
