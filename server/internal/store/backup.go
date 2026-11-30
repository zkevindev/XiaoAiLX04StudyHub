package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BackupDatabase writes a consistent SQLite snapshot using VACUUM INTO and retains
// only the most recent keepCount backup files in backupDir.
func (s *Store) BackupDatabase(backupDir string, now time.Time, keepCount int) (string, error) {
	if keepCount <= 0 {
		keepCount = 7
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("studyhub-%s.db", now.Format("2006-01-02"))
	target := filepath.Join(backupDir, name)
	tmp := target + ".tmp"
	_ = os.Remove(tmp)

	escaped := strings.ReplaceAll(tmp, "'", "''")
	if _, err := s.db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return target, nil
	}
	var backups []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "studyhub-") && strings.HasSuffix(e.Name(), ".db") {
			backups = append(backups, e.Name())
		}
	}
	sort.Strings(backups)
	for len(backups) > keepCount {
		_ = os.Remove(filepath.Join(backupDir, backups[0]))
		backups = backups[1:]
	}
	return target, nil
}

// BackupTextbookFiles reads the PDF names referenced by a published SQLite snapshot.
func BackupTextbookFiles(ctx context.Context, snapshot string) ([]string, error) {
	snapshot, err := filepath.Abs(snapshot)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: snapshot, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT DISTINCT file_name FROM textbooks ORDER BY file_name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		files = append(files, name)
	}
	return files, rows.Err()
}
