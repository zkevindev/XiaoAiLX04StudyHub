package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/textbookpdf"
	"github.com/xiaoailx04/studyhub/internal/webdav"
)

type webDAVSettings struct {
	Enabled     bool   `json:"enabled"`
	URL         string `json:"url"`
	Username    string `json:"username"`
	MediaDir    string `json:"media_dir"`
	TextbookDir string `json:"textbook_dir"`
	BackupDir   string `json:"backup_dir"`
	DailyBackup bool   `json:"daily_backup"`
}

type webDAVState struct {
	webDAVSettings
	Password string       `json:"password,omitempty"`
	Backup   webDAVBackup `json:"backup"`
}

func (s *Server) registerWebDAVRoutes() {
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET /api/v1/admin/webdav":                   s.handleWebDAVSettings,
		"PUT /api/v1/admin/webdav":                   s.handleSaveWebDAV,
		"POST /api/v1/admin/webdav/test":             s.handleTestWebDAV,
		"GET /api/v1/admin/webdav/files":             s.handleWebDAVFiles,
		"GET /api/v1/admin/webdav/media":             s.handleWebDAVMedia,
		"POST /api/v1/admin/webdav/music/import":     s.handleImportWebDAVMusic,
		"POST /api/v1/admin/webdav/textbooks/import": s.handleImportWebDAVTextbook,
		"POST /api/v1/admin/webdav/backup":           s.handleStartWebDAVBackup,
	} {
		s.mux.HandleFunc(pattern, s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			handler(w, r)
		}))
	}
}

func (s *Server) webDAVStatePath() string { return filepath.Join(s.cfg.DataDir, "webdav.json") }

func (s *Server) readWebDAVState() (webDAVState, error) {
	var state webDAVState
	data, err := os.ReadFile(s.webDAVStatePath())
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(data, &state)
	return state, err
}

func (s *Server) writeWebDAVState(state webDAVState) error {
	file, err := os.CreateTemp(s.cfg.DataDir, ".webdav-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(state)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), s.webDAVStatePath())
}

func (s *Server) writeWebDAVSettings(w http.ResponseWriter, state webDAVState) {
	writeJSON(w, 200, struct {
		webDAVSettings
		PasswordSet bool         `json:"password_set"`
		Running     bool         `json:"backup_running"`
		Backup      webDAVBackup `json:"backup"`
	}{state.webDAVSettings, state.Password != "", s.webDAVRunning, state.Backup})
}

func (s *Server) handleWebDAVSettings(w http.ResponseWriter, r *http.Request) {
	s.webDAVMu.Lock()
	defer s.webDAVMu.Unlock()
	state, err := s.readWebDAVState()
	if err != nil {
		writeError(w, 500, "无法读取 WebDAV 设置")
		return
	}
	s.writeWebDAVSettings(w, state)
}

func decodeWebDAVJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		writeError(w, 415, "请使用 JSON 请求")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	if err := decoder.Decode(dst); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, 400, "JSON 格式不正确")
		return false
	}
	return true
}

func (s *Server) webDAVInput(w http.ResponseWriter, r *http.Request, current webDAVState) (webDAVState, *webdav.Client) {
	var input struct {
		webDAVSettings
		Password *string `json:"password"`
	}
	if !decodeWebDAVJSON(w, r, &input) {
		return webDAVState{}, nil
	}
	input.Username = strings.TrimSpace(input.Username)
	input.MediaDir = strings.Trim(strings.TrimSpace(input.MediaDir), "/")
	input.TextbookDir = strings.Trim(strings.TrimSpace(input.TextbookDir), "/")
	input.BackupDir = strings.Trim(strings.TrimSpace(input.BackupDir), "/")
	for _, folder := range []string{input.MediaDir, input.TextbookDir, input.BackupDir} {
		if !webdav.ValidPath(folder) {
			writeError(w, 400, "目录请填写相对于 WebDAV 地址的路径，例如「共享/教材」")
			return webDAVState{}, nil
		}
	}
	if input.DailyBackup && input.BackupDir == "" {
		writeError(w, 400, "启用自动备份前请填写备份目录")
		return webDAVState{}, nil
	}
	for _, readerDir := range []string{input.MediaDir, input.TextbookDir} {
		if webDAVDirectoriesOverlap(readerDir, input.BackupDir) {
			writeError(w, 400, "备份目录请与媒体、教材目录分开")
			return webDAVState{}, nil
		}
	}
	password := ""
	if input.Password != nil && input.Username != "" {
		password = *input.Password
	}
	client, err := webdav.New(input.URL, input.Username, password)
	if err != nil {
		writeError(w, 400, err.Error())
		return webDAVState{}, nil
	}
	input.URL = client.BaseURL()
	sameAccount := input.URL == current.URL && input.Username == current.Username
	if input.Password == nil && sameAccount {
		password = current.Password
		client, err = webdav.New(input.URL, input.Username, password)
		if err != nil {
			writeError(w, 400, err.Error())
			return webDAVState{}, nil
		}
	}
	state := webDAVState{webDAVSettings: input.webDAVSettings, Password: password}
	if sameAccount && input.BackupDir == current.BackupDir {
		state.Backup = current.Backup
	}
	return state, client
}

func webDAVDirectoriesOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = strings.ToLower(a)+"/", strings.ToLower(b)+"/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (s *Server) handleSaveWebDAV(w http.ResponseWriter, r *http.Request) {
	s.webDAVMu.Lock()
	defer s.webDAVMu.Unlock()
	if s.webDAVRunning {
		writeError(w, 409, "备份正在运行，请完成后再保存设置")
		return
	}
	current, err := s.readWebDAVState()
	if err != nil {
		writeError(w, 500, "无法读取 WebDAV 设置")
		return
	}
	state, client := s.webDAVInput(w, r, current)
	if client == nil {
		return
	}
	if err := s.writeWebDAVState(state); err != nil {
		writeError(w, 500, "无法保存 WebDAV 设置")
		return
	}
	s.writeWebDAVSettings(w, state)
}

func (s *Server) handleTestWebDAV(w http.ResponseWriter, r *http.Request) {
	current, err := s.readWebDAVState()
	if err != nil {
		writeError(w, 500, "无法读取 WebDAV 设置")
		return
	}
	state, client := s.webDAVInput(w, r, current)
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	directories := map[string]string{"媒体目录": state.MediaDir, "教材目录": state.TextbookDir, "备份目录": state.BackupDir}
	if state.MediaDir == "" && state.TextbookDir == "" && state.BackupDir == "" {
		directories = map[string]string{"WebDAV 根目录": ""}
	}
	for label, dir := range directories {
		if dir == "" && label != "WebDAV 根目录" {
			continue
		}
		if _, err := client.List(ctx, dir, 0); err != nil {
			writeWebDAVError(w, label+"：", err)
			return
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func writeWebDAVError(w http.ResponseWriter, prefix string, err error) {
	status := http.StatusBadGateway
	if webdav.Status(err) == http.StatusNotFound {
		status = http.StatusNotFound
	}
	writeError(w, status, prefix+err.Error())
}

func (s *Server) webDAVDirectory(w http.ResponseWriter, kind string) (*webdav.Client, string) {
	state, err := s.readWebDAVState()
	if err != nil {
		writeError(w, 500, "无法读取 WebDAV 设置")
		return nil, ""
	}
	if !state.Enabled {
		writeError(w, 409, "请先在「WebDAV 与备份」中启用 WebDAV")
		return nil, ""
	}
	dir := state.MediaDir
	if kind == "textbooks" {
		dir = state.TextbookDir
	}
	if dir == "" {
		writeError(w, 409, "请先在「WebDAV 与备份」中填写对应目录")
		return nil, ""
	}
	client, err := webdav.New(state.URL, state.Username, state.Password)
	if err != nil {
		writeError(w, 500, err.Error())
		return nil, ""
	}
	return client, dir
}

func (s *Server) handleWebDAVFiles(w http.ResponseWriter, r *http.Request) {
	kind, dir := r.URL.Query().Get("kind"), r.URL.Query().Get("path")
	if (kind != "media" && kind != "textbooks") || !webdav.ValidPath(dir) {
		writeError(w, 400, "目录路径不正确")
		return
	}
	client, root := s.webDAVDirectory(w, kind)
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	folder := path.Join(root, dir)
	items, err := client.List(ctx, folder, 1)
	if err != nil {
		writeWebDAVError(w, "", err)
		return
	}
	visible := items[:0]
	for _, item := range items {
		if kind == "textbooks" && !item.Directory && !strings.EqualFold(path.Ext(item.Name), ".pdf") {
			continue
		}
		item.Path = path.Join(dir, item.Name)
		visible = append(visible, item)
	}
	writeJSON(w, 200, map[string]any{"items": visible})
}

var webDAVMediaTypes = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".flac": "audio/flac", ".aac": "audio/aac", ".mp4": "video/mp4", ".webm": "video/webm",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif",
}

func (s *Server) handleWebDAVMedia(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if !webdav.ValidPath(name) || name == "" {
		writeError(w, 400, "媒体路径不正确")
		return
	}
	client, root := s.webDAVDirectory(w, "media")
	if client == nil {
		return
	}
	const timeout = 30 * time.Minute
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
	resp, err := client.Open(ctx, r.Method, path.Join(root, name), r.Header.Get("Range"))
	if err != nil {
		writeWebDAVError(w, "", err)
		return
	}
	defer resp.Body.Close()
	disposition, contentType := "inline", webDAVMediaTypes[strings.ToLower(path.Ext(name))]
	if contentType == "" || r.URL.Query().Get("download") == "1" {
		disposition, contentType = "attachment", "application/octet-stream"
	}
	if resp.StatusCode == http.StatusPartialContent {
		kind, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err == nil && kind == "multipart/byteranges" && params["boundary"] != "" {
			contentType = mime.FormatMediaType(kind, map[string]string{"boundary": params["boundary"]})
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(name)}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	for _, header := range []string{"Content-Length", "Accept-Ranges", "Content-Range"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" {
		w.Header().Set("Content-Encoding", encoding)
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (s *Server) handleImportWebDAVTextbook(w http.ResponseWriter, r *http.Request) {
	var input struct {
		store.Textbook
		Path string `json:"path"`
	}
	if !decodeWebDAVJSON(w, r, &input) {
		return
	}
	if !webdav.ValidPath(input.Path) || !strings.EqualFold(path.Ext(input.Path), ".pdf") {
		writeError(w, 400, "请选择 WebDAV 上的教材 PDF")
		return
	}
	// Copy metadata only. File identity and publication state are assigned by importTextbook.
	book := store.Textbook{
		Title: strings.TrimSpace(input.Title), SchoolGrade: input.SchoolGrade, Semester: input.Semester,
		Subject: input.Subject, Publisher: input.Publisher, Edition: input.Edition,
		ISBN: input.ISBN, SourceURL: input.SourceURL,
	}
	if err := store.ValidateTextbookMetadata(book); err != nil {
		textbookError(w, err)
		return
	}
	client, root := s.webDAVDirectory(w, "textbooks")
	if client == nil {
		return
	}
	const timeout = 2 * time.Minute
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
	resp, err := client.Open(ctx, http.MethodGet, path.Join(root, input.Path), "")
	if err != nil {
		writeWebDAVError(w, "", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeError(w, 502, "未能从 WebDAV 读取完整的教材 PDF")
		return
	}
	if resp.ContentLength > textbookpdf.MaxBytes {
		writeError(w, 413, "PDF不能超过50 MiB")
		return
	}
	s.importTextbook(w, r.WithContext(ctx), book, resp.Body)
}

func (s *Server) handleImportWebDAVMusic(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Path     string `json:"path"`
		Playlist string `json:"playlist"`
	}
	if !decodeWebDAVJSON(w, r, &input) {
		return
	}
	if !webdav.ValidPath(input.Path) || !music.IsAudio(input.Path) {
		writeError(w, 400, "请选择 WebDAV 上支持的音频文件")
		return
	}
	client, root := s.webDAVDirectory(w, "media")
	if client == nil {
		return
	}
	const timeout = 3 * time.Minute
	const maxAudioBytes = 128 << 20
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
	resp, err := client.Open(ctx, http.MethodGet, path.Join(root, input.Path), "")
	if err != nil {
		writeWebDAVError(w, "", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeError(w, 502, "未能从 WebDAV 读取完整的音频")
		return
	}
	if resp.ContentLength > maxAudioBytes {
		writeError(w, 413, "单个音频不能超过 128 MiB")
		return
	}
	track, err := s.music.ImportTrack(input.Playlist, path.Base(input.Path), resp.Body, maxAudioBytes)
	switch {
	case errors.Is(err, os.ErrExist):
		writeError(w, 409, "歌单里已有同名音频，请选择其他歌单")
	case errors.Is(err, music.ErrTrackTooLarge):
		writeError(w, 413, "单个音频不能超过 128 MiB")
	case err != nil:
		writeError(w, 400, "未能导入音频："+err.Error())
	default:
		s.hub.Broadcast(DeviceEvent{Type: "music_updated", Data: track})
		writeJSON(w, 201, track)
	}
}
