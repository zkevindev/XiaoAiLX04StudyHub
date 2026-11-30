package music

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
)

var ErrTrackTooLarge = errors.New("音频超过大小限制")

var allowedExt = map[string]bool{
	".mp3":  true,
	".m4a":  true,
	".wav":  true,
	".ogg":  true,
	".flac": true,
	".aac":  true,
}

type Track struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
	Playlist string `json:"playlist"`
	Size     int64  `json:"size"`
	Stream   string `json:"stream_url"`
}

type Playlist struct {
	Name   string  `json:"name"`
	Tracks []Track `json:"tracks"`
}

type Library struct {
	rootDir string
}

func NewLibrary(rootDir string) (*Library, error) {
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, err
	}
	// Ensure a few kid-friendly default folders exist for easy media drop-in
	for _, folder := range []string{"儿歌与流行", "英语磨耳朵", "睡前故事"} {
		_ = os.MkdirAll(filepath.Join(rootDir, folder), 0o755)
	}
	return &Library{rootDir: rootDir}, nil
}

func (l *Library) ListPlaylists() ([]Playlist, error) {
	entries, err := os.ReadDir(l.rootDir)
	if err != nil {
		return nil, err
	}
	playlists := make([]Playlist, 0)
	rootTracks := make([]Track, 0)

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			tracks, err := l.scanDir(e.Name(), filepath.Join(l.rootDir, e.Name()))
			if err != nil {
				continue
			}
			playlists = append(playlists, Playlist{Name: e.Name(), Tracks: tracks})
		} else if IsAudio(e.Name()) {
			info, _ := e.Info()
			var sz int64
			if info != nil {
				sz = info.Size()
			}
			rootTracks = append(rootTracks, makeTrack("默认歌单", e.Name(), sz))
		}
	}
	if len(rootTracks) > 0 {
		playlists = append([]Playlist{{Name: "默认歌单", Tracks: rootTracks}}, playlists...)
	}
	sort.Slice(playlists, func(i, j int) bool { return playlists[i].Name < playlists[j].Name })
	return playlists, nil
}

func (l *Library) scanDir(playlist, dir string) ([]Track, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	tracks := make([]Track, 0)
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !IsAudio(e.Name()) {
			continue
		}
		info, _ := e.Info()
		var sz int64
		if info != nil {
			sz = info.Size()
		}
		tracks = append(tracks, makeTrack(playlist, e.Name(), sz))
	}
	sort.Slice(tracks, func(i, j int) bool { return tracks[i].Name < tracks[j].Name })
	return tracks, nil
}

func (l *Library) ResolveTrackPath(playlist, filename string) (string, error) {
	if strings.Contains(playlist, "..") || strings.Contains(filename, "..") ||
		strings.ContainsAny(playlist, "/\\") || strings.ContainsAny(filename, "/\\") {
		return "", fmt.Errorf("invalid path")
	}
	var full string
	if playlist == "" || playlist == "默认歌单" {
		full = filepath.Join(l.rootDir, filename)
	} else {
		full = filepath.Join(l.rootDir, playlist, filename)
	}
	absRoot, _ := filepath.Abs(l.rootDir)
	absFull, _ := filepath.Abs(full)
	if !strings.HasPrefix(absFull, absRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escape blocked")
	}
	if _, err := os.Stat(absFull); err != nil {
		return "", err
	}
	return absFull, nil
}

func (l *Library) SaveTrack(playlist, filename string, r io.Reader) (Track, error) {
	filename = filepath.Base(strings.TrimSpace(filename))
	if !IsAudio(filename) {
		return Track{}, fmt.Errorf("不支持的音频格式，仅支持 mp3/m4a/wav/ogg/flac/aac")
	}
	playlist = strings.TrimSpace(playlist)
	if playlist == "" || playlist == "默认歌单" {
		playlist = "儿歌与流行"
	}
	if strings.Contains(playlist, "..") || strings.ContainsAny(playlist, "/\\") {
		return Track{}, fmt.Errorf("非法歌单名")
	}
	dir := filepath.Join(l.rootDir, playlist)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Track{}, err
	}
	dest := filepath.Join(dir, filename)
	f, err := os.Create(dest)
	if err != nil {
		return Track{}, err
	}
	defer f.Close()
	n, err := io.Copy(f, r)
	if err != nil {
		return Track{}, err
	}
	return makeTrack(playlist, filename, n), nil
}

// ImportTrack publishes a complete remote track without replacing an existing one.
func (l *Library) ImportTrack(playlist, filename string, r io.Reader, maxBytes int64) (Track, error) {
	if filename != filepath.Base(filename) || strings.ContainsAny(filename, "/\\") || strings.Contains(filename, "..") ||
		strings.HasPrefix(filename, ".") || !IsAudio(filename) {
		return Track{}, fmt.Errorf("音频文件名或格式不受支持")
	}
	playlist = strings.TrimSpace(playlist)
	if playlist == "" || playlist == "默认歌单" {
		playlist = "儿歌与流行"
	}
	if strings.HasPrefix(playlist, ".") || strings.Contains(playlist, "..") || strings.ContainsAny(playlist, "/\\") || len(playlist) > 200 {
		return Track{}, fmt.Errorf("非法歌单名")
	}
	root, err := os.OpenRoot(l.rootDir)
	if err != nil {
		return Track{}, err
	}
	defer root.Close()
	if err := root.MkdirAll(playlist, 0755); err != nil {
		return Track{}, err
	}
	staging := filepath.Join(playlist, ".music-"+uuid.NewString())
	file, err := root.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return Track{}, err
	}
	defer root.Remove(staging)
	n, err := io.Copy(file, io.LimitReader(r, maxBytes+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	switch {
	case err != nil:
		return Track{}, err
	case n > maxBytes:
		return Track{}, ErrTrackTooLarge
	case n == 0:
		return Track{}, fmt.Errorf("音频文件为空")
	}
	if err := root.Link(staging, filepath.Join(playlist, filename)); err != nil {
		return Track{}, err
	}
	return makeTrack(playlist, filename, n), nil
}

func (l *Library) DeleteTrack(playlist, filename string) error {
	full, err := l.ResolveTrackPath(playlist, filename)
	if err != nil {
		return err
	}
	return os.Remove(full)
}

func IsAudio(name string) bool {
	return allowedExt[strings.ToLower(filepath.Ext(name))]
}

func makeTrack(playlist, filename string, size int64) Track {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	stream := fmt.Sprintf("/api/v1/music/stream/%s/%s", url.PathEscape(playlist), url.PathEscape(filename))
	return Track{
		Name:     name,
		Filename: filename,
		Playlist: playlist,
		Size:     size,
		Stream:   stream,
	}
}
