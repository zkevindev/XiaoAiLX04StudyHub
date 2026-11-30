package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupDatabaseAndRetention(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SetSettings(map[string]string{"wake_word": "小智备份测试"}); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(dir, "backups")
	base := time.Date(2026, 11, 20, 0, 5, 0, 0, time.UTC)
	var latest string
	for i := 0; i < 5; i++ {
		latest, err = st.BackupDatabase(backupDir, base.AddDate(0, 0, i), 3)
		if err != nil {
			t.Fatalf("BackupDatabase day %d: %v", i, err)
		}
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 retained backups, got %d", len(entries))
	}

	// Verify latest snapshot is a valid readable SQLite DB containing the setting.
	checkDir := t.TempDir()
	data, err := os.ReadFile(latest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkDir, "studyhub.db"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(checkDir)
	if err != nil {
		t.Fatalf("open backup snapshot: %v", err)
	}
	defer restored.Close()
	if got := restored.GetSetting("wake_word"); got != "小智备份测试" {
		t.Fatalf("backup setting mismatch: got %q", got)
	}
}
