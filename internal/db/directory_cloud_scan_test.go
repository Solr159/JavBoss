package db

import "testing"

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
