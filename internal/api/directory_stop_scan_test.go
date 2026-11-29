package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"javboss/internal/db"
	"javboss/internal/directory"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestStopDirectoryScanAPI(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "stop-scan.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	deps := newTestDependencies()
	deps.database = conn
	deps.bindDatabase(t)
	directory.Init(t.Context(), "")
	t.Cleanup(func() { directory.Init(context.Background(), "") })
	dir, err := db.Default().CreateDirectory(t.Context(), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	// Hold the scan in a query callback to model an operation that cannot exit
	// immediately. The stop API must respond while the session remains occupied.
	started := make(chan context.Context, 1)
	release := make(chan struct{})
	var once, releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	waitForExit := func() {
		deadline := time.Now().Add(3 * time.Second)
		for directory.IsDirectoryScanning(dir.ID) {
			if time.Now().After(deadline) {
				t.Error("scan did not exit")
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	t.Cleanup(func() { finish(); waitForExit() })
	if err := conn.Callback().Query().Before("gorm:query").Register("test:block_scan", func(tx *gorm.DB) {
		if tx.Statement.Table == "video_location" {
			once.Do(func() { started <- tx.Statement.Context; <-release })
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := directory.StartManualDirectoryScan(*dir); err != nil {
		t.Fatal(err)
	}
	var scanCtx context.Context
	select {
	case scanCtx = <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("scan did not start")
	}
	router := gin.New()
	router.POST("/directories/:id/scan/stop", stopDirectoryScan)
	router.POST("/directories/:id/scan", scanDirectory)
	router.GET("/directories", listDirectories)
	request := func(method, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
		if response.Code != status {
			t.Fatalf("%s %s = %d: %s", method, path, response.Code, response.Body)
		}
		return response
	}
	base := "/directories/" + strconv.FormatInt(dir.ID, 10) + "/scan"
	for range 2 {
		response := request(http.MethodPost, base+"/stop", http.StatusAccepted)
		var result struct {
			WorkStatus string `json:"work_status"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.WorkStatus != "stopping" {
			t.Fatalf("stop response = %s, %v", response.Body, err)
		}
	}
	if scanCtx.Err() != context.Canceled {
		t.Fatal("stop did not cancel the scan context")
	}
	request(http.MethodPost, base, http.StatusConflict)
	response := request(http.MethodGet, "/directories", http.StatusOK)
	var listed []struct {
		IsScanning bool   `json:"is_scanning"`
		WorkStatus string `json:"work_status"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &listed); err != nil || len(listed) != 1 || !listed[0].IsScanning || listed[0].WorkStatus != "stopping" {
		t.Fatalf("listed scan status = %s, %v", response.Body, err)
	}
	finish()
	waitForExit()
	request(http.MethodPost, base+"/stop", http.StatusOK)
	request(http.MethodPost, "/directories/invalid/scan/stop", http.StatusBadRequest)
	request(http.MethodPost, "/directories/999/scan/stop", http.StatusNotFound)
	stored, err := db.Default().GetDirectory(t.Context(), dir.ID)
	if err != nil || !stored.AutoScanEnabled || stored.AutoScanIntervalMinutes != dir.AutoScanIntervalMinutes || stored.LastScanSummary != (models.DirectoryScanSummary{}) {
		t.Fatalf("stop changed settings or recorded a completed scan: %+v, %v", stored, err)
	}
}
