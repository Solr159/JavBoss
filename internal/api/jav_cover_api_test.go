package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"javboss/internal/common"
	"javboss/internal/jav/scrape/cover"
)

func TestGetJavCoverOnlyReadsLocalFiles(t *testing.T) {
	dir := t.TempDir()
	previous := common.SetConfig(&common.Config{JavCoverDir: dir})
	t.Cleanup(func() { common.SetConfig(previous) })
	cover.Init(dir, func(context.Context, string) (*bool, int64, error) {
		t.Error("GET triggered a cover metadata lookup")
		return nil, 0, errors.New("unexpected download")
	})
	t.Cleanup(func() { cover.Init("", nil) })

	router := gin.New()
	router.GET("/jav/:code/cover", getJavCover)
	for _, test := range []struct {
		name   string
		size   int
		status int
	}{
		{"missing", 0, http.StatusNotFound},
		{"too small", 100, http.StatusNotFound},
		{"available", 8192, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := bytes.Repeat([]byte{1}, test.size)
			if test.size > 0 {
				if err := os.WriteFile(filepath.Join(dir, "abc-001.jpg"), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/jav/ABC-001/cover", nil))
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if test.status == http.StatusOK && !bytes.Equal(response.Body.Bytes(), data) {
				t.Fatal("response differs from local cover")
			}
		})
	}
}
