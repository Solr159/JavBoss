package db

import "testing"

func TestCreateDirectoryWithScanSettings(t *testing.T) {
	deps := newTestDependencies()
	openTestDB(deps, t)
	enabled, interval := false, 30
	dir, err := deps.store.CreateDirectoryWithScanSettings(t.Context(), t.TempDir(), true, &enabled, &interval)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := deps.store.GetDirectory(t.Context(), dir.ID)
	if err != nil || stored.AutoScanEnabled || stored.AutoScanIntervalMinutes != interval || !stored.CloudScanMode {
		t.Fatalf("initial settings = %+v, %v", stored, err)
	}
	deleted := true
	if _, err := deps.store.UpdateDirectory(t.Context(), dir.ID, nil, &deleted, nil); err != nil {
		t.Fatal(err)
	}
	enabled, interval = true, 60
	restored, err := deps.store.CreateDirectoryWithScanSettings(t.Context(), dir.Path, false, &enabled, &interval)
	if err != nil || restored.ID != dir.ID || restored.IsDelete || !restored.AutoScanEnabled || restored.AutoScanIntervalMinutes != interval || restored.CloudScanMode {
		t.Fatalf("restored settings = %+v, %v", restored, err)
	}
	interval = 0
	if _, err := deps.store.CreateDirectoryWithScanSettings(t.Context(), t.TempDir(), true, &enabled, &interval); err == nil {
		t.Fatal("expected invalid interval to fail")
	}
	dirs, err := deps.store.ListDirectories(t.Context())
	if err != nil || len(dirs) != 1 {
		t.Fatalf("failed creation was not rolled back: %+v, %v", dirs, err)
	}
}

func TestDirectoryCloudScanModeCreateUpdateAndRestore(t *testing.T) {
	deps := newTestDependencies()
	openTestDB(deps, t)
	for _, initial := range []bool{false, true} {
		dir, err := deps.store.CreateDirectory(t.Context(), t.TempDir(), initial)
		if err != nil {
			t.Fatal(err)
		}
		if dir.CloudScanMode != initial {
			t.Fatalf("created cloud mode = %t", dir.CloudScanMode)
		}
		for _, mode := range []bool{true, false} {
			updated, err := deps.store.UpdateDirectoryScanSettings(t.Context(), dir.ID, nil, nil, &mode)
			if err != nil {
				t.Fatal(err)
			}
			if updated.CloudScanMode != mode || !updated.AutoScanEnabled || updated.AutoScanIntervalMinutes != 1 {
				t.Fatalf("updated settings = %+v", updated)
			}
		}
		deleted := true
		if _, err := deps.store.UpdateDirectory(t.Context(), dir.ID, nil, &deleted, nil); err != nil {
			t.Fatal(err)
		}
		restored, err := deps.store.CreateDirectory(t.Context(), dir.Path, true)
		if err != nil {
			t.Fatal(err)
		}
		if restored.ID != dir.ID || restored.IsDelete || !restored.CloudScanMode {
			t.Fatalf("restored directory = %+v", restored)
		}
	}
}
