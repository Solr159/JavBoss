package mpv

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDarwinEscapeHidesAndReusesPlayer(t *testing.T) {
	path := os.Getenv("JAVBOSS_TEST_MPV_GUI")
	if path == "" {
		t.Skip("set JAVBOSS_TEST_MPV_GUI to run with a real macOS window")
	}
	t.Setenv("MPV_PATH", path)
	previous := playerConfigProvider
	SetPlayerConfigProvider(func() (map[string]string, error) {
		return map[string]string{playerResumePlaybackConfigKey: "false"}, nil
	})
	t.Cleanup(func() { SetPlayerConfigProvider(previous) })
	image, err := filepath.Abs("../../web/public/icon-192.png")
	if err != nil {
		t.Fatal(err)
	}
	session := &playerSession{}
	t.Cleanup(session.Reset)
	play := func() {
		t.Helper()
		if err := session.PlayVideo(image, PlayOptions{}); err != nil {
			t.Fatal(err)
		}
		waitMPVTestProperty(t, session.ipcPath, "idle-active", false)
		waitMPVTestProperty(t, session.ipcPath, "focused", true)
	}
	play()
	endpoint := session.ipcPath
	waitMPVTestProperty(t, endpoint, "border", true)
	waitMPVTestProperty(t, endpoint, "title-bar", true)
	pid := session.cmd.Process.Pid
	for _, fullscreen := range []bool{false, true} {
		if fullscreen {
			if err := runIPCCommand(endpoint, []any{"set_property", "fullscreen", true}); err != nil {
				t.Fatal(err)
			}
			waitMPVTestProperty(t, endpoint, "fullscreen", true)
			time.Sleep(time.Second)
		}
		if err := runIPCCommand(endpoint, []any{"keypress", "ESC"}); err != nil {
			t.Fatal(err)
		}
		waitMPVTestProperty(t, endpoint, "idle-active", true)
		waitMPVTestProperty(t, endpoint, "focused", false)
		time.Sleep(time.Second)
		if readMPVTestProperty(t, endpoint, "window-minimized") != false {
			t.Fatal("mpv was minimized instead of hidden")
		}
		if darwinProcessHasWindow(pid) || readMPVTestProperty(t, endpoint, "focused") != false {
			t.Fatalf("mpv remained visible or regained focus after ESC (fullscreen=%v)", fullscreen)
		}
		play()
		if session.cmd.Process.Pid != pid {
			t.Fatal("mpv process was replaced")
		}
	}
}
