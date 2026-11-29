package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"javboss/internal/db"
	"javboss/internal/directory"
	"javboss/internal/models"

	"github.com/gin-gonic/gin"
)

func TestDirectoryAPICloudScanMode(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	deps := newTestDependencies()
	deps.database = conn
	deps.bindDatabase(t)
	// Creation still requests a scan; a canceled application context prevents external I/O here.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	directory.Init(ctx, "")
	t.Cleanup(func() { directory.Init(context.Background(), "") })
	router := gin.New()
	router.POST("/directories", createDirectory)
	router.PATCH("/directories/:id", updateDirectory)
	request := func(method, path string, payload map[string]any, status int) models.Directory {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body)
		}
		var dir models.Directory
		if err := json.Unmarshal(response.Body.Bytes(), &dir); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	created := request(http.MethodPost, "/directories", map[string]any{
		"path": t.TempDir(), "cloud_scan_mode": true,
		"auto_scan_enabled": false, "auto_scan_interval_minutes": 30,
	}, http.StatusCreated)
	if !created.CloudScanMode || created.AutoScanEnabled || created.AutoScanIntervalMinutes != 30 {
		t.Fatalf("creation discarded initial scan settings: %+v", created)
	}
	// First created ID is 1 in this isolated database.
	updated := request(http.MethodPatch, "/directories/1", map[string]any{"auto_scan_enabled": false}, http.StatusOK)
	if !updated.CloudScanMode {
		t.Fatal("unrelated setting reset cloud mode")
	}
	updated = request(http.MethodPatch, "/directories/1", map[string]any{"cloud_scan_mode": false}, http.StatusOK)
	if updated.CloudScanMode || updated.AutoScanEnabled {
		t.Fatalf("updated settings = %+v", updated)
	}
	stored, err := db.Default().GetDirectory(t.Context(), created.ID)
	if err != nil || stored.CloudScanMode || stored.AutoScanEnabled || stored.AutoScanIntervalMinutes != 30 {
		t.Fatalf("persisted mode = %+v, %v", stored, err)
	}
	ordinary := request(http.MethodPost, "/directories", map[string]any{"path": t.TempDir()}, http.StatusCreated)
	if ordinary.CloudScanMode || !ordinary.AutoScanEnabled || ordinary.AutoScanIntervalMinutes != 1 {
		t.Fatalf("unexpected default scan settings: %+v", ordinary)
	}
	for _, interval := range []int{0, -1, maxDirectoryAutoScanIntervalMinutes + 1} {
		request(http.MethodPost, "/directories", map[string]any{
			"path": t.TempDir(), "auto_scan_interval_minutes": interval,
		}, http.StatusBadRequest)
	}
	dirs, err := db.Default().ListDirectories(t.Context())
	if err != nil || len(dirs) != 2 {
		t.Fatalf("invalid settings created directories: %+v, %v", dirs, err)
	}
}
