package tts

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const defaultMaxCacheBytes int64 = 300 * 1024 * 1024 // 300 MiB

type cachedFile struct {
	path    string
	size    int64
	modTime time.Time
}

func (e *Engine) pruneAfterWrite() {
	go func() {
		_, _ = e.PruneCache(e.maxCacheBytes)
	}()
}

// PruneCache removes oldest cached audio files when total size exceeds maxBytes,
// keeping the cache bounded to roughly 80% of maxBytes.
func (e *Engine) PruneCache(maxBytes int64) (int, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxCacheBytes
	}
	e.pruneMu.Lock()
	defer e.pruneMu.Unlock()

	entries, err := os.ReadDir(e.cacheDir)
	if err != nil {
		return 0, err
	}
	var files []cachedFile
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !(strings.HasSuffix(entry.Name(), ".mp3") || strings.HasSuffix(entry.Name(), ".wav")) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, cachedFile{
			path:    filepath.Join(e.cacheDir, entry.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		total += info.Size()
	}
	if total <= maxBytes {
		return 0, nil
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	target := maxBytes * 4 / 5
	removed := 0
	for _, f := range files {
		if total <= target {
			break
		}
		if err := os.Remove(f.path); err == nil || os.IsNotExist(err) {
			total -= f.size
			removed++
		}
	}
	return removed, nil
}
