package tts

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneCacheEvictsOldestFiles(t *testing.T) {
	dir := t.TempDir()
	eng, err := NewEngine(dir)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	names := []string{"old1.mp3", "old2.wav", "mid.mp3", "new.wav"}
	for i, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 1024), 0o644); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(time.Duration(i-len(names)) * time.Minute)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := eng.PruneCache(2600)
	if err != nil {
		t.Fatalf("PruneCache error: %v", err)
	}
	if removed != 2 {
		t.Fatalf("expected 2 oldest files removed, got %d", removed)
	}
	for _, gone := range names[:2] {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be pruned", gone)
		}
	}
	for _, kept := range names[2:] {
		if _, err := os.Stat(filepath.Join(dir, kept)); err != nil {
			t.Fatalf("expected %s to remain: %v", kept, err)
		}
	}
}
