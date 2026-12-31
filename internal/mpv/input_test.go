package mpv

import (
	"context"
	"runtime"
	"strings"
	"testing"

	dbpkg "javboss/internal/db"
)

func TestBuildConfigContentIncludesRequiredDefaults(t *testing.T) {
	previousProvider := playerConfigProvider
	SetPlayerConfigProvider(nil)
	defer func() {
		SetPlayerConfigProvider(previousProvider)
	}()

	content, err := buildConfigContent()
	if err != nil {
		t.Fatalf("buildConfigContent returned error: %v", err)
	}

	if !strings.Contains(content, "keep-open=yes\n") {
		t.Fatalf("expected keep-open=yes in mpv config, got %q", content)
	}
	if !strings.Contains(content, "keepaspect-window=no\n") {
		t.Fatalf("expected keepaspect-window=no in mpv config, got %q", content)
	}
	if !strings.Contains(content, "save-position-on-quit=yes\n") {
		t.Fatalf("expected save-position-on-quit=yes in mpv config, got %q", content)
	}
	if !strings.Contains(content, "resume-playback=yes\n") {
		t.Fatalf("expected resume-playback=yes in mpv config, got %q", content)
	}
	if !strings.Contains(content, "osc=no\n") {
		t.Fatalf("expected osc=no in mpv config, got %q", content)
	}
	if !strings.Contains(content, "input-default-bindings=no\n") {
		t.Fatalf("expected input-default-bindings=no in mpv config, got %q", content)
	}
	if !strings.Contains(content, "auto-window-resize=no\n") {
		t.Fatalf("expected auto-window-resize=no in fixed-size mpv config, got %q", content)
	}
	if !strings.Contains(content, "ontop=no\n") {
		t.Fatalf("expected ontop=no in mpv config, got %q", content)
	}
	if strings.Contains(content, "osd-playing-msg-duration") {
		t.Fatalf("unexpected hint timeout in mpv config, got %q", content)
	}
	if !strings.Contains(content, "video-align-y=0\n") {
		t.Fatalf("expected video-align-y=0 in mpv config, got %q", content)
	}
	if !strings.Contains(content, "video-margin-ratio-bottom=0.105\n") {
		t.Fatalf("expected video-margin-ratio-bottom=0.105 in mpv config, got %q", content)
	}
	if !strings.Contains(content, "watch-later-options-remove=sub-pos,osd-margin-y\n") {
		t.Fatalf("expected watch-later overrides in mpv config, got %q", content)
	}
	if !strings.Contains(content, "geometry=80%x80%+50%+50%\n") {
		t.Fatalf("expected centered default geometry in mpv config, got %q", content)
	}
}

func TestBuildInputConfContentIncludesDefaultScreenshotKey(t *testing.T) {
	previousProvider := playerConfigProvider
	SetPlayerConfigProvider(nil)
	defer func() {
		SetPlayerConfigProvider(previousProvider)
	}()

	content, err := buildInputConfContent()
	if err != nil {
		t.Fatalf("buildInputConfContent returned error: %v", err)
	}

	if strings.Contains(content, "F9 ") {
		t.Fatal("default configuration still binds F9", content)
	}
	if strings.Contains(strings.ToLower(content), "ctrl+b ") {
		t.Fatal("unexpected Ctrl+B binding", content)
	}
	for _, binding := range []string{
		"a no-osd seek -1 exact", "A no-osd seek -1 exact",
		"e script-message-to playlist_sidebar take-screenshot", "E script-message-to playlist_sidebar take-screenshot",
		"q no-osd add volume -5", "Q no-osd add volume -5",
		"w no-osd add volume 5", "W no-osd add volume 5",
		"1 script-binding playlist_sidebar/toggle-playlist",
		"2 script-binding playlist_sidebar/toggle-screenshots",
		"3 script-binding playlist_sidebar/previous-screenshot",
		"4 script-binding playlist_sidebar/next-screenshot",
		"TAB script-binding playlist_sidebar/toggle-hotkey-hint",
	} {
		if !strings.Contains(content, binding+"\n") {
			t.Errorf("missing binding %q in %q", binding, content)
		}
	}
	if !strings.Contains(content, "SPACE cycle pause\n") {
		t.Fatalf("expected SPACE cycle pause in mpv input config, got %q", content)
	}
	if !strings.Contains(content, "ESC write-watch-later-config; stop; "+expectedEscapeAction()+"\n") {
		t.Fatalf("expected ESC to write watch-later before stop in mpv input config, got %q", content)
	}
}

func expectedEscapeAction() string {
	if runtime.GOOS == "darwin" {
		return "script-message-to window_geometry hide-player"
	}
	return "set window-minimized yes"
}

func TestBuildInputConfContentQuitsWhenReuseWindowDisabled(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerReuseWindowConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildInputConfContent()
	if err != nil {
		t.Fatalf("buildInputConfContent returned error: %v", err)
	}

	if !strings.Contains(content, "ESC quit\n") {
		t.Fatalf("expected ESC quit in mpv input config, got %q", content)
	}
	if strings.Contains(content, "ESC stop; set window-minimized yes\n") {
		t.Fatalf("expected ESC stop/minimize to be disabled, got %q", content)
	}
}

func TestBuildInputConfContentWritesWatchLaterWhenResumeEnabled(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerResumePlaybackConfigKey: "true",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildInputConfContent()
	if err != nil {
		t.Fatalf("buildInputConfContent returned error: %v", err)
	}

	if !strings.Contains(content, "ESC write-watch-later-config; stop; "+expectedEscapeAction()+"\n") {
		t.Fatalf("expected ESC to write watch-later before stop, got %q", content)
	}
}

func TestBuildInputConfContentSkipsWatchLaterWhenResumeDisabled(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerResumePlaybackConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildInputConfContent()
	if err != nil {
		t.Fatalf("buildInputConfContent returned error: %v", err)
	}

	if !strings.Contains(content, "ESC stop; "+expectedEscapeAction()+"\n") {
		t.Fatalf("expected ESC stop/minimize without watch-later, got %q", content)
	}
	if strings.Contains(content, "write-watch-later-config") {
		t.Fatalf("expected watch-later write to be disabled, got %q", content)
	}
}

func TestBuildStartupHotkeyHintIncludesDefaultHotkeys(t *testing.T) {
	previousProvider := playerConfigProvider
	SetPlayerConfigProvider(nil)
	defer func() {
		SetPlayerConfigProvider(previousProvider)
	}()

	content, err := buildStartupHotkeyHint()
	if err != nil {
		t.Fatalf("buildStartupHotkeyHint returned error: %v", err)
	}

	if strings.Contains(strings.ToLower(content), "ctrl+b") {
		t.Fatal("unexpected Ctrl+B hint", content)
	}
	if strings.Contains(content, "F9") {
		t.Fatal("default hint still advertises F9", content)
	}
	escapeHint := "ESC：停止播放并最小化"
	if runtime.GOOS == "darwin" {
		escapeHint = "ESC：停止播放并隐藏"
	}
	expected := []string{
		"A：进度 -1 秒",
		"X：进度 +5 秒",
		"Q：音量 -5%",
		"W：音量 +5%",
		"空格：暂停/继续\n" + escapeHint + "\n1：展开/收起播放列表\n2：展开/收起视频截图\n\n" +
			"E：截图\n3：跳转到上一张截图\n4：跳转到下一张截图\n右键点击截图：删除截图\n\n",
		"TAB：显示/隐藏 此快捷键提示",
		"您可在「设置 → 播放器 → MPV播放器」里关闭此信息的自动显示",
	}
	for _, line := range expected {
		if !strings.Contains(content, line) {
			t.Fatalf("expected %q in mpv hotkey hint, got %q", line, content)
		}
	}
}

func TestBuildStartupHotkeyHintQuitsWhenReuseWindowDisabled(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerReuseWindowConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildStartupHotkeyHint()
	if err != nil {
		t.Fatalf("buildStartupHotkeyHint returned error: %v", err)
	}

	if !strings.Contains(content, "ESC：退出播放器") {
		t.Fatalf("expected ESC quit hint, got %q", content)
	}
	if strings.Contains(content, "ESC：停止播放并最小化") {
		t.Fatalf("expected ESC stop/minimize hint to be disabled, got %q", content)
	}
}

func TestHotkeyHintIgnoresLegacyPreference(t *testing.T) {
	previous := playerConfigProvider
	defer SetPlayerConfigProvider(previous)
	SetPlayerConfigProvider(func() (map[string]string, error) {
		return map[string]string{"player_show_hotkey_hint": "false"}, nil
	})
	if show, err := loadConfiguredPlayerShowHotkeyHint(); err != nil || !show {
		t.Fatalf("expected updated hint visible after upgrade, got %v, %v", show, err)
	}
}

func TestHotkeyHintAvailableWhenInitiallyHidden(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerShowHotkeyHintConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildStartupHotkeyHint()
	if err != nil {
		t.Fatalf("buildStartupHotkeyHint returned error: %v", err)
	}

	if show, err := loadConfiguredPlayerShowHotkeyHint(); err != nil || show {
		t.Fatalf("expected hint hidden on startup, got %v, %v", show, err)
	}
	if !strings.Contains(content, "TAB：显示/隐藏 此快捷键提示") {
		t.Fatalf("missing toggle hint: %q", content)
	}
}

func TestPlayerTitleBar(t *testing.T) {
	previous := playerConfigProvider
	t.Cleanup(func() { SetPlayerConfigProvider(previous) })
	for _, value := range []string{"", "false", "true"} {
		cfg := map[string]string{}
		if value != "" {
			cfg[playerHideTitleBarConfigKey] = value
		}
		SetPlayerConfigProvider(func() (map[string]string, error) { return cfg, nil })
		content, err := buildConfigContent()
		if err != nil {
			t.Fatal(err)
		}
		hide := runtime.GOOS == "darwin" && value == "true"
		if strings.Contains(content, "border=no\n") != hide || strings.Contains(content, "border=yes") || strings.Contains(content, "title-bar=") {
			t.Fatalf("unexpected title bar settings for %q: %s", value, content)
		}
	}
}

func TestBuildConfigContentRespectsConfiguredOntop(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerOntopConfigKey: "true",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildConfigContent()
	if err != nil {
		t.Fatalf("buildConfigContent returned error: %v", err)
	}

	if !strings.Contains(content, "ontop=yes\n") {
		t.Fatalf("expected ontop=yes in mpv config, got %q", content)
	}
}

func TestBuildConfigContentEnablesResumePlayback(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerResumePlaybackConfigKey: "true",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildConfigContent()
	if err != nil {
		t.Fatalf("buildConfigContent returned error: %v", err)
	}

	if !strings.Contains(content, "save-position-on-quit=yes\n") {
		t.Fatalf("expected save-position-on-quit=yes in mpv config, got %q", content)
	}
}

func TestBuildConfigContentDisablesResumePlaybackLoading(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerResumePlaybackConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildConfigContent()
	if err != nil {
		t.Fatalf("buildConfigContent returned error: %v", err)
	}

	if !strings.Contains(content, "save-position-on-quit=no\n") {
		t.Fatalf("expected save-position-on-quit=no in mpv config, got %q", content)
	}
	if !strings.Contains(content, "resume-playback=no\n") {
		t.Fatalf("expected resume-playback=no in mpv config, got %q", content)
	}
}

func TestLoadConfiguredPlayerReuseWindowDefaultsToTrue(t *testing.T) {
	previousProvider := playerConfigProvider
	SetPlayerConfigProvider(nil)
	defer func() {
		SetPlayerConfigProvider(previousProvider)
	}()

	if !loadConfiguredPlayerReuseWindow() {
		t.Fatal("expected player reuse window to default to true")
	}
}

func TestLoadConfiguredPlayerReuseWindowCanBeDisabled(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerReuseWindowConfigKey: "false",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	if loadConfiguredPlayerReuseWindow() {
		t.Fatal("expected player reuse window to be disabled")
	}
}

func TestBuildConfigContentCentersConfiguredWindowSize(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerWindowWidthConfigKey:  "80",
		playerWindowHeightConfigKey: "60",
	}); err != nil {
		t.Fatalf("upsert config: %v", err)
	}

	content, err := buildConfigContent()
	if err != nil {
		t.Fatalf("buildConfigContent returned error: %v", err)
	}

	if !strings.Contains(content, "geometry=80%x60%+50%+50%\n") {
		t.Fatalf("expected centered configured geometry in mpv config, got %q", content)
	}
}

func openConfigTestDB(t *testing.T) *dbpkg.Store {
	t.Helper()

	previousProvider := playerConfigProvider
	db, err := dbpkg.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}

	SetPlayerConfigProvider(func() (map[string]string, error) { return dbpkg.NewStore(db).ListConfig(context.Background()) })
	t.Cleanup(func() {
		SetPlayerConfigProvider(previousProvider)
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})

	return dbpkg.NewStore(db)
}

func TestConfiguredF9IsNotOverridden(t *testing.T) {
	store := openConfigTestDB(t)
	if err := store.UpsertConfig(context.Background(), map[string]string{
		playerHotkeysConfigKey: `[{"key":"F9","action":"screenshot","amount":0}]`,
	}); err != nil {
		t.Fatal(err)
	}
	content, err := buildInputConfContent()
	if err != nil || strings.Count(content, "F9 ") != 1 || !strings.Contains(content, "F9 script-message-to playlist_sidebar take-screenshot\n") {
		t.Fatalf("configured F9 was lost or overridden: %q, %v", content, err)
	}
	hint, err := buildStartupHotkeyHint()
	if err != nil || !strings.Contains(hint, "F9：截图") || strings.Contains(hint, "字幕偏移") {
		t.Fatalf("incorrect F9 hint: %q, %v", hint, err)
	}
}

func TestPanelHotkeys(t *testing.T) {
	previous := playerConfigProvider
	defer SetPlayerConfigProvider(previous)
	for _, tc := range []struct {
		name, raw               string
		bindings, hints, absent []string
	}{
		{
			name:     "custom",
			raw:      `[{"key":"J","action":"toggle-playlist"},{"key":"k","action":"toggle-screenshots"},{"key":"n","action":"previous-screenshot"},{"key":"m","action":"next-screenshot"}]`,
			bindings: []string{"J script-binding playlist_sidebar/toggle-playlist", "j script-binding playlist_sidebar/toggle-playlist", "k script-binding playlist_sidebar/toggle-screenshots", "n script-binding playlist_sidebar/previous-screenshot", "m script-binding playlist_sidebar/next-screenshot"},
			hints:    []string{"J：展开/收起播放列表", "K：展开/收起视频截图", "N：跳转到上一张截图", "M：跳转到下一张截图"},
			absent:   []string{"1", "2", "3", "4"},
		},
		{
			name:     "saved without panels",
			raw:      `[{"key":"1","action":"seek","amount":10}]`,
			bindings: []string{"1 no-osd seek 10 exact"},
			absent:   []string{"1", "2", "3", "4"},
		},
		{
			name: "saved empty", raw: "[]",
			absent: []string{"1", "2", "3", "4"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetPlayerConfigProvider(func() (map[string]string, error) {
				return map[string]string{playerHotkeysConfigKey: tc.raw}, nil
			})
			input, err := buildInputConfContent()
			if err != nil {
				t.Fatal(err)
			}
			hint, err := buildStartupHotkeyHint()
			if err != nil {
				t.Fatal(err)
			}
			for _, binding := range tc.bindings {
				if !strings.Contains(input, binding+"\n") {
					t.Errorf("missing %q in %q", binding, input)
				}
			}
			for _, line := range tc.hints {
				if !strings.Contains(hint, line+"\n") {
					t.Errorf("missing %q in %q", line, hint)
				}
			}
			for _, key := range tc.absent {
				if strings.Contains(input, key+" script-binding") {
					t.Errorf("unexpected panel binding for %s in %q", key, input)
				}
			}
		})
	}
}
