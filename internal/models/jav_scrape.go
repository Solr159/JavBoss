package models

// 文件调度阶段由队列和 worker 写入。影片任务只记录共享工作的进度和结果。
const (
	ScrapePendingScrape     = "pending_scrape"
	ScrapeScraping          = "scraping"
	ScrapePendingCover      = "pending_cover"
	ScrapeDownloadingCover  = "downloading_cover"
	ScrapePendingEnrichment = "pending_enrichment"
	ScrapeEnriching         = "enriching"
)

// 每个文件位置保留稳定的任务 ID 和最近一次结果，首次执行完成前为 unprocessed。
type JavScrapeFileTask struct {
	ID          int64           `json:"id" gorm:"primaryKey"`
	LocationID  int64           `json:"location_id" gorm:"uniqueIndex"`
	Location    *VideoLocation  `json:"-" gorm:"foreignKey:LocationID;constraint:OnDelete:CASCADE"`
	DirectoryID int64           `json:"directory_id" gorm:"index:idx_scrape_scan"`
	ScanID      int64           `json:"scan_id" gorm:"index:idx_scrape_scan"`
	VideoID     int64           `json:"video_id" gorm:"->;-:migration"` // From video_location, also checked before linking.
	Code        string          `json:"code"`
	JavID       int64           `json:"jav_id" gorm:"index"`
	Status      string          `json:"status"`
	Started     int64           `json:"started"`
	Finished    int64           `json:"finished"`
	Error       string          `json:"error"`
	Steps       []JavScrapeStep `json:"steps,omitempty" gorm:"serializer:json;type:text"`
}

type JavScrapeMovieTask struct {
	JavID    int64           `json:"jav_id" gorm:"primaryKey;autoIncrement:false"`
	Movie    *Jav            `json:"-" gorm:"foreignKey:JavID;constraint:OnDelete:CASCADE"`
	Code     string          `json:"-" gorm:"-"` // Expected code during execution.
	Status   string          `json:"status"`
	Started  int64           `json:"started"`
	Finished int64           `json:"finished"`
	Error    string          `json:"error"`
	Steps    []JavScrapeStep `json:"steps" gorm:"serializer:json;type:text"`
}

// 运行进度只在执行期间存在。文件位置被替换时随旧任务级联删除。
type JavScrapeFileRun struct {
	TaskID  int64              `gorm:"primaryKey;autoIncrement:false"`
	Task    *JavScrapeFileTask `gorm:"foreignKey:TaskID;references:ID;constraint:OnDelete:CASCADE"`
	ScanID  int64
	Code    string
	JavID   int64 `gorm:"index"`
	Status  string
	Started int64
	Steps   []JavScrapeStep `gorm:"serializer:json;type:text"`
}

type JavScrapeMovieRun struct {
	JavID   int64 `gorm:"primaryKey;autoIncrement:false"`
	Movie   *Jav  `gorm:"foreignKey:JavID;constraint:OnDelete:CASCADE"`
	Started int64
	Steps   []JavScrapeStep `gorm:"serializer:json;type:text"`
}

type JavScrapeStep struct {
	Name       string          `json:"name"`
	Reused     bool            `json:"reused,omitempty"`
	Status     string          `json:"status"`
	SkipReason string          `json:"skip_reason,omitempty"`
	Error      string          `json:"error,omitempty"`
	Data       map[string]any  `json:"data,omitempty"`
	Attempts   []ScrapeAttempt `json:"attempts,omitempty"`
	Started    int64           `json:"started"`
	Finished   int64           `json:"finished"`
}

type ScrapeAttempt struct {
	Provider  string `json:"provider"`
	Code      string `json:"code"`
	CodeGroup string `json:"code_group,omitempty"`
	Cached    bool   `json:"cached,omitempty"`
	Status    string `json:"status"`
	Duration  int64  `json:"duration_ms"`
}

const (
	MovieStageCover      = "cover"
	MovieStageEnrichment = "enrichment"
)

// 关联步骤保存文件实际进入的影片阶段，取消和结束不会覆盖它。
func (task *JavScrapeFileTask) linkStep() *JavScrapeStep {
	for index := len(task.Steps) - 1; index >= 0; index-- {
		step := &task.Steps[index]
		switch step.Name {
		case "link", "existing_link", "replace_link":
			if step.Status == "success" {
				return step
			}
		}
	}
	return nil
}

func (task *JavScrapeFileTask) SetMovieStage(stage string) {
	if link := task.linkStep(); link != nil {
		if link.Data == nil {
			link.Data = make(map[string]any)
		}
		link.Data["movie_stage"] = stage
	}
}

func (task *JavScrapeFileTask) MovieStage() string {
	if link := task.linkStep(); link != nil {
		stage, _ := link.Data["movie_stage"].(string)
		return stage
	}
	return ""
}
