package util

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestIsVideoCandidateUsesFilenameWithoutRequiringAFile(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"video.mp4", true}, {"video.MKV", true}, {"video.ogv", true},
		{"video.rmvb", true}, {"video.m2ts", true},
		{"video.nfo", false}, {"video.jpg", false}, {"video.srt", false},
		{"video.mp4.part", false}, {"video.data", false}, {"video", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No file is created: this API is also used with names from remote listings.
			if got := IsVideoCandidate(filepath.Join(root, tc.name)); got != tc.want {
				t.Fatalf("IsVideoCandidate(%q) = %t, want %t", tc.name, got, tc.want)
			}
		})
	}
}

func TestIsVideoCandidateDoesNotSniffUnknownExtensions(t *testing.T) {
	for _, name := range []string{"movie.jpg", "movie.data", "movie"} {
		path := filepath.Join(t.TempDir(), name)
		// AVI content must not turn an attachment or unknown extension into a candidate.
		if err := os.WriteFile(path, []byte("RIFF0000AVI LIST"), 0600); err != nil {
			t.Fatal(err)
		}
		if IsVideoCandidate(path) {
			t.Fatalf("recognized video content in %q", name)
		}
	}
}

func TestDetectContainerRecognizesRMVBExtension(t *testing.T) {
	if got := detectContainer("rm", "/videos/sample.rmvb", ""); got != "rmvb" {
		t.Fatalf("detectContainer() = %q, want %q", got, "rmvb")
	}
}

func TestFindFFmpegPathUsesPersistentDataTool(t *testing.T) {
	t.Setenv("JAVBOSS_BUILD_MODE", "development")
	originalWorkingDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(originalWorkingDir); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	baseDir := t.TempDir()
	if err := os.Chdir(baseDir); err != nil {
		t.Fatalf("change working directory: %v", err)
	}
	t.Setenv("JAVBOSS_CONTAINER", "")

	ignoredEnvPath := filepath.Join(baseDir, "ignored-env-ffmpeg")
	if err := os.WriteFile(ignoredEnvPath, []byte("ignored ffmpeg"), 0o755); err != nil {
		t.Fatalf("write ignored environment FFmpeg fixture: %v", err)
	}
	t.Setenv("FFMPEG_PATH", ignoredEnvPath)

	ffmpegPath := filepath.Join(baseDir, FFmpegToolRelativePath())
	if err := os.MkdirAll(filepath.Dir(ffmpegPath), 0o755); err != nil {
		t.Fatalf("create FFmpeg directory: %v", err)
	}
	if err := os.WriteFile(ffmpegPath, []byte("test ffmpeg"), 0o755); err != nil {
		t.Fatalf("write FFmpeg fixture: %v", err)
	}

	got, err := findFFmpegPath()
	if err != nil {
		t.Fatalf("find FFmpeg: %v", err)
	}
	gotInfo, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat resolved FFmpeg: %v", err)
	}
	wantInfo, err := os.Stat(ffmpegPath)
	if err != nil {
		t.Fatalf("stat FFmpeg fixture: %v", err)
	}
	// os.Getwd may return /private/var while TempDir uses /var on macOS.
	if !os.SameFile(gotInfo, wantInfo) {
		t.Fatalf("findFFmpegPath() = %q, want %q", got, ffmpegPath)
	}
}

func TestFindFFmpegPathOnlyUsesProjectFiles(t *testing.T) {
	t.Setenv("JAVBOSS_BUILD_MODE", "development")
	t.Setenv("JAVBOSS_CONTAINER", "")
	for _, source := range []string{"none", "bundled", "downloaded"} {
		t.Run(source, func(t *testing.T) {
			baseDir := t.TempDir()
			t.Chdir(baseDir)
			binName := filepath.Base(FFmpegToolRelativePath())
			systemDir := t.TempDir()
			systemPath := filepath.Join(systemDir, binName)
			if err := os.WriteFile(systemPath, []byte("system ffmpeg"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", systemDir)
			t.Setenv("FFMPEG_PATH", systemPath)

			want := ""
			if source == "bundled" {
				want = filepath.Join(baseDir, "internal", "bin", binName)
			} else if source == "downloaded" {
				want = filepath.Join(baseDir, FFmpegToolRelativePath())
			}
			if want != "" {
				if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(want, []byte("project ffmpeg"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if source == "bundled" {
				want = ""
			}
			got, err := findFFmpegPath()
			if want == "" {
				if err == nil || got != "" {
					t.Fatalf("unmanaged FFmpeg was accepted: %q, %v", got, err)
				}
			} else if err != nil || got != want {
				t.Fatalf("findFFmpegPath() = %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestFindFFprobePathIgnoresEnvironmentAndSystemPath(t *testing.T) {
	t.Setenv("JAVBOSS_BUILD_MODE", "development")
	baseDir := t.TempDir()
	t.Chdir(baseDir)
	t.Setenv("JAVBOSS_CONTAINER", "")
	binName := "ffprobe" + filepath.Ext(FFmpegToolRelativePath())
	systemDir := t.TempDir()
	systemPath := filepath.Join(systemDir, binName)
	if err := os.WriteFile(systemPath, []byte("system ffprobe"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FFPROBE_PATH", systemPath)
	t.Setenv("PATH", systemDir)
	if got, err := findFFprobePath(); err == nil || got != "" {
		t.Fatalf("environment/system FFprobe was accepted: %q, %v", got, err)
	}

	bundledPath := filepath.Join(baseDir, "internal", "bin", binName)
	if err := os.MkdirAll(filepath.Dir(bundledPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundledPath, []byte("bundled ffprobe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := findFFprobePath(); err != nil || got != bundledPath {
		t.Fatalf("findFFprobePath() = %q, %v; want %q", got, err, bundledPath)
	}
}

func TestReleaseFFBinaryLookupOnlyUsesExecutableDirectory(t *testing.T) {
	t.Setenv("JAVBOSS_BUILD_MODE", "release")
	t.Setenv("JAVBOSS_CONTAINER", "")
	t.Chdir(t.TempDir())
	execPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	execDir := filepath.Dir(execPath)
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		for _, installed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/installed=%t", name, installed), func(t *testing.T) {
				binName := name + filepath.Ext(FFmpegToolRelativePath())
				want := filepath.Join(execDir, "internal", "bin", binName)
				if name == "ffmpeg" {
					want = filepath.Join(execDir, FFmpegToolRelativePath())
				}
				calls := 0
				lookup := func(candidate string) (string, error) {
					calls++
					if candidate != want {
						t.Errorf("unexpected release lookup path: %q, want %q", candidate, want)
						return candidate, nil
					}
					if installed {
						return candidate, nil
					}
					return "", os.ErrNotExist
				}
				got, err := findFFBinaryPathWithLookup(name, lookup)
				if calls != 1 {
					t.Fatalf("lookup calls = %d, want 1", calls)
				}
				if installed {
					if err != nil || got != want {
						t.Fatalf("got %q, %v; want %q", got, err, want)
					}
				} else if err == nil || got != "" {
					t.Fatalf("missing release binary must fail without fallback: %q, %v", got, err)
				}
			})
		}
	}
}

func TestDockerFFBinaryLookupOnlyUsesFixedImagePath(t *testing.T) {
	t.Setenv("JAVBOSS_BUILD_MODE", "release")
	t.Setenv("JAVBOSS_CONTAINER", "1")
	t.Chdir(t.TempDir())
	t.Setenv("FFMPEG_PATH", "/ignored/ffmpeg")
	t.Setenv("FFPROBE_PATH", "/ignored/ffprobe")
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		for _, installed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/installed=%t", name, installed), func(t *testing.T) {
				want := "/app/internal/bin/" + name
				var calls []string
				lookup := func(candidate string) (string, error) {
					calls = append(calls, candidate)
					if candidate == want && !installed {
						return "", os.ErrNotExist
					}
					// Other paths would succeed, exposing any unwanted fallback.
					return candidate, nil
				}
				got, err := findFFBinaryPathWithLookup(name, lookup)
				if len(calls) != 1 || calls[0] != want {
					t.Fatalf("lookup paths = %v, want only %s", calls, want)
				}
				if installed {
					if err != nil || got != want {
						t.Fatalf("got %q, %v; want %q", got, err, want)
					}
				} else if err == nil || got != "" {
					t.Fatalf("missing image binary must fail without fallback: %q, %v", got, err)
				}
			})
		}
	}
}

func TestContainerFromProbeWithMisleadingExtension(t *testing.T) {
	for _, tt := range []struct{ format, name, brand, want string }{
		{"mov,mp4,m4a,3gp,3g2,mj2", "MBD-152.avi", "isom", "mp4"},
		{"mov,mp4,m4a,3gp,3g2,mj2", "movie.avi", "qt  ", "mov"},
		{"avi", "movie.mp4", "", "avi"},
		{"matroska,webm", "movie.webm", "", "webm"},
		{"matroska,webm", "movie.avi", "", "mkv"},
	} {
		if got := detectContainer(tt.format, tt.name, tt.brand); got != tt.want {
			t.Errorf("%s (%s): got %q, want %q", tt.name, tt.format, got, tt.want)
		}
	}
}
