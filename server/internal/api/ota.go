package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type otaChannels struct {
	Stable int `json:"stable"`
	Test   int `json:"test"`
}

const maxOtaAPKBytes = 80 << 20

func normalizeOtaChannel(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "test") {
		return "test"
	}
	return "stable"
}

func (s *Server) otaReleaseAPK(code int) string {
	return filepath.Join(s.otaDir(), "releases", fmt.Sprintf("%d.apk", code))
}

func (s *Server) otaReleaseMeta(code int) string {
	return filepath.Join(s.otaDir(), "releases", fmt.Sprintf("%d.json", code))
}

func readOtaJSON(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func writeOtaJSONAtomic(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ota-meta-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func copyOtaFileAtomic(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(destination), ".ota-apk-*")
	if err != nil {
		return err
	}
	name := out.Name()
	defer os.Remove(name)
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(name, destination)
}

func (s *Server) loadOtaRelease(code int) *OtaMeta {
	if code <= 0 {
		return nil
	}
	var m OtaMeta
	if readOtaJSON(s.otaReleaseMeta(code), &m) == nil && m.VersionCode == code {
		if info, err := os.Stat(s.otaReleaseAPK(code)); err == nil && info.Size() > 0 {
			m.DownloadURL = "/api/v1/ota/download"
			return &m
		}
	}
	if latest := s.loadOtaMeta(); latest != nil && latest.VersionCode == code {
		return latest
	}
	return nil
}

func (s *Server) loadOtaChannels() otaChannels {
	var channels otaChannels
	_ = readOtaJSON(filepath.Join(s.otaDir(), "channels.json"), &channels)
	if channels.Stable <= 0 {
		if latest := s.loadOtaMeta(); latest != nil {
			channels.Stable = latest.VersionCode
		}
	}
	return channels
}

func (s *Server) loadOtaMetaForChannel(channel string) *OtaMeta {
	channel = normalizeOtaChannel(channel)
	channels := s.loadOtaChannels()
	if channel == "test" && channels.Test > 0 {
		if m := s.loadOtaRelease(channels.Test); m != nil {
			m.Channel = "test"
			return m
		}
	}
	if m := s.loadOtaRelease(channels.Stable); m != nil {
		m.Channel = "stable"
		return m
	}
	if latest := s.loadOtaMeta(); latest != nil {
		latest.Channel = "stable"
		return latest
	}
	return nil
}

func (s *Server) otaMetaForDevice(deviceID string) *OtaMeta {
	channel := "stable"
	if deviceID != "" {
		if d, err := s.store.GetDevice(deviceID); err == nil {
			channel = normalizeOtaChannel(d.OTAChannel)
		}
	}
	return s.loadOtaMetaForChannel(channel)
}

func (s *Server) otaMetaForRequest(r *http.Request) *OtaMeta {
	deviceID := s.recordDeviceFromRequest(r, false)
	return s.otaMetaForDevice(deviceID)
}

func (s *Server) otaAPKPath(m *OtaMeta) string {
	if m == nil {
		return ""
	}
	release := s.otaReleaseAPK(m.VersionCode)
	if info, err := os.Stat(release); err == nil && info.Size() > 0 {
		return release
	}
	latest := filepath.Join(s.otaDir(), "latest.apk")
	if latestMeta := s.loadOtaMeta(); latestMeta != nil && latestMeta.VersionCode == m.VersionCode {
		if info, err := os.Stat(latest); err == nil && info.Size() > 0 {
			return latest
		}
	}
	return ""
}

func (s *Server) ensureOtaHistoryLocked() error {
	latest := s.loadOtaMeta()
	if latest == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.otaReleaseAPK(latest.VersionCode)), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(s.otaReleaseAPK(latest.VersionCode)); os.IsNotExist(err) {
		if err := copyOtaFileAtomic(filepath.Join(s.otaDir(), "latest.apk"), s.otaReleaseAPK(latest.VersionCode)); err != nil {
			return err
		}
	}
	if _, err := os.Stat(s.otaReleaseMeta(latest.VersionCode)); os.IsNotExist(err) {
		if err := writeOtaJSONAtomic(s.otaReleaseMeta(latest.VersionCode), latest); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) listOtaReleasesLocked() ([]OtaMeta, error) {
	if err := s.ensureOtaHistoryLocked(); err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(s.otaDir(), "releases", "*.json"))
	if err != nil {
		return nil, err
	}
	seen := make(map[int]bool)
	items := make([]OtaMeta, 0, len(paths)+1)
	for _, path := range paths {
		var m OtaMeta
		if readOtaJSON(path, &m) == nil && m.VersionCode > 0 && s.otaAPKPath(&m) != "" {
			m.DownloadURL = "/api/v1/ota/download"
			items = append(items, m)
			seen[m.VersionCode] = true
		}
	}
	if latest := s.loadOtaMeta(); latest != nil && !seen[latest.VersionCode] {
		items = append(items, *latest)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].VersionCode > items[j].VersionCode })
	return items, nil
}

func (s *Server) syncLatestOtaLocked(code int) error {
	m := s.loadOtaRelease(code)
	if m == nil {
		return fmt.Errorf("目标 OTA 版本不存在")
	}
	if err := copyOtaFileAtomic(s.otaAPKPath(m), filepath.Join(s.otaDir(), "latest.apk")); err != nil {
		return err
	}
	m.Channel = "stable"
	m.DownloadURL = "/api/v1/ota/download"
	return writeOtaJSONAtomic(filepath.Join(s.otaDir(), "meta.json"), m)
}

func (s *Server) promoteOtaLocked(channel string, code int) (*OtaMeta, error) {
	channel = normalizeOtaChannel(channel)
	m := s.loadOtaRelease(code)
	if m == nil {
		return nil, fmt.Errorf("目标 OTA 版本不存在")
	}
	channels := s.loadOtaChannels()
	if channel == "test" {
		channels.Test = code
	} else {
		channels.Stable = code
		if err := s.syncLatestOtaLocked(code); err != nil {
			return nil, err
		}
	}
	if err := writeOtaJSONAtomic(filepath.Join(s.otaDir(), "channels.json"), channels); err != nil {
		return nil, err
	}
	m.Channel = channel
	m.DownloadURL = "/api/v1/ota/download"
	return m, nil
}

func (s *Server) handleOtaReleaseUpload(w http.ResponseWriter, r *http.Request) {
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(3 * time.Minute)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	r.Body = http.MaxBytesReader(w, r.Body, maxOtaAPKBytes+(1<<20))
	if err := r.ParseMultipartForm(256 << 10); err != nil {
		writeError(w, 400, "APK 上传超限或格式错误")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "缺少 file 字段")
		return
	}
	defer file.Close()
	code, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("version_code")))
	if code <= 0 {
		writeError(w, 400, "更新序号必须大于 0")
		return
	}
	name := strings.TrimSpace(r.FormValue("version_name"))
	if name == "" || len(name) > 40 {
		writeError(w, 400, "显示版本号不能为空且最多 40 个字符")
		return
	}
	channel := normalizeOtaChannel(r.FormValue("channel"))
	notes := strings.TrimSpace(r.FormValue("notes"))
	if len(notes) > 500 {
		writeError(w, 400, "更新说明最多 500 个字符")
		return
	}

	s.otaMu.Lock()
	defer s.otaMu.Unlock()
	if err := s.ensureOtaHistoryLocked(); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.otaReleaseAPK(code)), 0o755); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	tmp, err := os.CreateTemp(s.otaDir(), ".ota-upload-*")
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	hasher := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(file, maxOtaAPKBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || n <= 0 || n > maxOtaAPKBytes {
		writeError(w, 400, "APK 为空、超过 80 MiB 或写入失败")
		return
	}
	sha := hex.EncodeToString(hasher.Sum(nil))
	if previous := s.loadOtaRelease(code); previous != nil && previous.SHA256 != "" && previous.SHA256 != sha {
		writeError(w, 409, "该更新序号已对应不同安装包，请使用新的更新序号")
		return
	}
	if err := os.Rename(tmpPath, s.otaReleaseAPK(code)); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	meta := OtaMeta{VersionCode: code, VersionName: name, Notes: notes, SHA256: sha, SizeBytes: n, UpdatedAt: time.Now().Format("2006-01-02 15:04"), DownloadURL: "/api/v1/ota/download", Channel: channel}
	if err := writeOtaJSONAtomic(s.otaReleaseMeta(code), meta); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	published, err := s.promoteOtaLocked(channel, code)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "ota_available", Data: *published})
	writeJSON(w, 201, published)
}

func (s *Server) handleAdminOtaReleases(w http.ResponseWriter, r *http.Request) {
	s.otaMu.Lock()
	items, err := s.listOtaReleasesLocked()
	channels := s.loadOtaChannels()
	s.otaMu.Unlock()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "channels": channels, "count": len(items)})
}

func (s *Server) handleAdminOtaPromote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Channel     string `json:"channel"`
		VersionCode int    `json:"version_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.VersionCode <= 0 {
		writeError(w, 400, "请选择有效的目标版本")
		return
	}
	channel := normalizeOtaChannel(req.Channel)
	s.otaMu.Lock()
	err := s.ensureOtaHistoryLocked()
	var published *OtaMeta
	if err == nil {
		published, err = s.promoteOtaLocked(channel, req.VersionCode)
	}
	s.otaMu.Unlock()
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "ota_available", Data: *published})
	writeJSON(w, 200, map[string]any{"ok": true, "release": *published, "channel": channel})
}

func (s *Server) handleAdminDeviceOTAChannel(w http.ResponseWriter, r *http.Request) {
	deviceID := strings.TrimSpace(r.PathValue("id"))
	if deviceID == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	var req struct {
		Channel string `json:"channel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	channel := strings.ToLower(strings.TrimSpace(req.Channel))
	if channel != "stable" && channel != "test" {
		writeError(w, 400, "更新通道只能是 stable 或 test")
		return
	}
	updated, err := s.store.SetDeviceOTAChannel(deviceID, channel)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "设备不存在")
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if meta := s.loadOtaMetaForChannel(channel); meta != nil {
		s.hub.SendToDevice(deviceID, DeviceEvent{Type: "ota_available", Data: *meta})
	}
	writeJSON(w, 200, updated)
}

func (s *Server) handleDeviceOTAStatus(w http.ResponseWriter, r *http.Request) {
	deviceID := s.recordDeviceFromRequest(r, false)
	if deviceID == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	var req struct {
		Status     string `json:"status"`
		Progress   int    `json:"progress"`
		TargetCode int    `json:"target_code"`
		Message    string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	switch status {
	case "downloading", "ready", "installing", "success", "error":
	default:
		writeError(w, 400, "无效的升级状态")
		return
	}
	if req.TargetCode <= 0 {
		writeError(w, 400, "缺少目标版本")
		return
	}
	if status == "ready" || status == "installing" || status == "success" {
		req.Progress = 100
	}
	if err := s.store.UpdateDeviceOTAStatus(deviceID, status, req.Progress, req.TargetCode, req.Message, time.Now()); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "device_id": deviceID, "status": status})
}
