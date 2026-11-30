package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/store"
)

type DeviceStatusDTO struct {
	store.Device
	Online          bool   `json:"online"`
	DisplayName     string `json:"display_name"`
	UpdateAvailable bool   `json:"update_available"`
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func sanitizeMeta(v string, maxLen int) string {
	v = strings.TrimSpace(v)
	if len(v) > maxLen {
		v = v[:maxLen]
	}
	return v
}

func (s *Server) recordDeviceFromRequest(r *http.Request, allowFallback bool) string {
	q := r.URL.Query()
	first := func(header, query string, maxLen int) string {
		if v := sanitizeMeta(r.Header.Get(header), maxLen); v != "" {
			return v
		}
		return sanitizeMeta(q.Get(query), maxLen)
	}

	remoteIP := sanitizeMeta(extractClientIP(r), 64)
	deviceID := first("X-Device-Id", "device_id", 64)
	if deviceID == "" {
		if !allowFallback {
			return ""
		}
		if remoteIP != "" {
			deviceID = "legacy-" + strings.NewReplacer(":", "_", ".", "-").Replace(remoteIP)
		} else {
			deviceID = "legacy-device"
		}
	}

	model := first("X-Device-Model", "model", 64)
	if model == "" && strings.HasPrefix(deviceID, "legacy-") {
		model = "XiaoAI LX04 (旧版客户端)"
	}
	appCode, _ := strconv.Atoi(first("X-Device-App-Code", "app_code", 16))
	volPct := -1
	if volStr := first("X-Device-Volume", "volume", 8); volStr != "" {
		if v, err := strconv.Atoi(volStr); err == nil && v >= 0 && v <= 100 {
			volPct = v
		}
	}
	nightStr := strings.ToLower(first("X-Device-Night", "night", 8))
	page := first("X-Device-Page", "page", 32)
	inNight := nightStr == "1" || nightStr == "true" || page == "night"
	d := store.Device{
		DeviceID:       deviceID,
		Model:          model,
		AndroidVersion: first("X-Device-Android", "android_ver", 32),
		AppVersionName: first("X-Device-App-Version", "app_ver", 32),
		AppVersionCode: appCode,
		LocalIP:        first("X-Device-Local-Ip", "local_ip", 64),
		RemoteIP:       remoteIP,
		CurrentPage:    page,
		PetKind:        first("X-Device-Pet", "pet", 24),
		ScreenRes:      first("X-Device-Screen", "screen", 32),
		VolumePct:      volPct,
		InNightMode:    inNight,
	}
	_, _ = s.store.UpsertDevice(d)
	return deviceID
}

// resolveDeviceTarget matches an explicit device_id or a human device name (fuzzy match).
func (s *Server) resolveDeviceTarget(deviceID, deviceName string) string {
	id := strings.TrimSpace(deviceID)
	if id != "" {
		return id
	}
	name := strings.TrimSpace(deviceName)
	if name == "" {
		return ""
	}
	lower := strings.ToLower(name)
	for _, d := range s.listDeviceStatuses() {
		if strings.EqualFold(d.DisplayName, name) || strings.EqualFold(d.Name, name) || strings.EqualFold(d.DeviceID, name) {
			return d.DeviceID
		}
		if strings.Contains(strings.ToLower(d.DisplayName), lower) {
			return d.DeviceID
		}
	}
	return ""
}

// sendDeviceEvent sends ev to one device when targetDeviceID is non-empty, else broadcasts to all.
func (s *Server) sendDeviceEvent(targetDeviceID string, ev DeviceEvent) (bool, bool) {
	id := strings.TrimSpace(targetDeviceID)
	if id == "" {
		s.hub.Broadcast(ev)
		return s.hub.Count() > 0, false
	}
	return s.hub.SendToDevice(id, ev), true
}

func (s *Server) listDeviceStatuses() []DeviceStatusDTO {
	devices, err := s.store.ListDevices()
	if err != nil {
		return []DeviceStatusDTO{}
	}
	onlineSet := s.hub.OnlineDeviceIDs()
	out := make([]DeviceStatusDTO, 0, len(devices))
	for _, d := range devices {
		name := strings.TrimSpace(d.Name)
		if name == "" {
			if d.Model != "" {
				name = d.Model
			} else {
				name = d.DeviceID
			}
		}
		otaCode := 0
		if om := s.otaMetaForDevice(d.DeviceID); om != nil {
			otaCode = om.VersionCode
		}
		updateAvail := otaCode > 0 && d.AppVersionCode > 0 && d.AppVersionCode < otaCode
		out = append(out, DeviceStatusDTO{
			Device:          d,
			Online:          onlineSet[d.DeviceID],
			DisplayName:     name,
			UpdateAvailable: updateAvail,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].LastSeenAt > out[j].LastSeenAt
	})
	return out
}

func (s *Server) handleAdminListDevices(w http.ResponseWriter, r *http.Request) {
	items := s.listDeviceStatuses()
	online := 0
	for _, d := range items {
		if d.Online {
			online++
		}
	}
	writeJSON(w, 200, map[string]any{
		"items":        items,
		"online_count": online,
		"ws_count":     s.hub.Count(),
		"total_count":  len(items),
	})
}

func (s *Server) handleAdminRenameDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	name := sanitizeMeta(req.Name, 40)
	updated, err := s.store.RenameDevice(id, name)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "设备不存在")
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, updated)
}

func (s *Server) handleAdminDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	if s.hub.OnlineDeviceIDs()[id] {
		writeError(w, 409, "该设备当前在线，请先断开后再移除记录")
		return
	}
	if err := s.store.DeleteDevice(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminPingDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	d, err := s.store.GetDevice(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "设备不存在")
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	label := strings.TrimSpace(d.Name)
	if label == "" {
		label = d.Model
	}
	if label == "" {
		label = "学习桌"
	}
	spoken := fmt.Sprintf("你好，我是%s，当前在线连接正常！", label)
	ok := s.hub.SendToDevice(id, DeviceEvent{
		Type:    "parent_message",
		Message: spoken,
		TTSURL:  s.ttsURL(spoken, "zh"),
		Data:    map[string]any{"sender": "设备识别", "content": spoken, "id": 0},
	})
	if !ok {
		writeError(w, 409, "该设备当前离线，无法语音点名")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": spoken})
}

type deviceControlRequest struct {
	Action     string `json:"action"` // volume | brightness | night_mode | navigate | stop_audio | speak
	Volume     *int   `json:"volume,omitempty"`
	Brightness *int   `json:"brightness,omitempty"`
	Enabled    *bool  `json:"enabled,omitempty"`
	Page       string `json:"page,omitempty"`
	Text       string `json:"text,omitempty"`
}

func (s *Server) executeDeviceControl(targetID string, req deviceControlRequest) (string, int, error) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	data := map[string]any{"action": action}
	var summary string
	var ttsURL string

	switch action {
	case "volume":
		if req.Volume == nil || *req.Volume < 0 || *req.Volume > 100 {
			return "", 400, fmt.Errorf("音量请填写 0～100 之间的整数")
		}
		v := *req.Volume
		data["volume"] = v
		summary = fmt.Sprintf("音量已远程调整为 %d%%", v)
		if targetID != "" {
			_ = s.store.UpdateDeviceState(targetID, v, nil)
		}
	case "brightness":
		if req.Brightness == nil || (*req.Brightness != -1 && (*req.Brightness < 5 || *req.Brightness > 100)) {
			return "", 400, fmt.Errorf("亮度请填写 5～100（或 -1 恢复系统自动亮度）")
		}
		b := *req.Brightness
		data["brightness"] = b
		if b < 0 {
			summary = "屏幕亮度已远程恢复为跟随系统"
		} else {
			summary = fmt.Sprintf("屏幕亮度已远程调整为 %d%%", b)
		}
	case "night_mode":
		en := true
		if req.Enabled != nil {
			en = *req.Enabled
		}
		data["enabled"] = en
		if en {
			summary = "已远程切入夜间护眼模式"
		} else {
			summary = "已远程退出夜间模式"
		}
		if targetID != "" {
			_ = s.store.UpdateDeviceState(targetID, -1, &en)
		}
	case "navigate":
		page := strings.TrimSpace(req.Page)
		switch page {
		case "home", "todo", "pet_standby", "night", "mistakes", "story", "music", "stars":
		default:
			return "", 400, fmt.Errorf("不支持的目标页面: %s", page)
		}
		data["page"] = page
		summary = "已远程切换音箱页面"
	case "stop_audio":
		summary = "已远程停止音箱当前播放"
	case "speak":
		txt := strings.TrimSpace(req.Text)
		if txt == "" {
			return "", 400, fmt.Errorf("播报内容不能为空")
		}
		data["text"] = txt
		ttsURL = s.ttsURL(txt, "zh")
		summary = "已向设备发送语音播报"
	default:
		return "", 400, fmt.Errorf("不支持的远程控制指令: %s", action)
	}

	ev := DeviceEvent{
		Type:    "device_control",
		Message: summary,
		TTSURL:  ttsURL,
		Data:    data,
	}
	if targetID == "" {
		if s.hub.Count() == 0 {
			return "", 409, fmt.Errorf("当前没有在线设备")
		}
		s.hub.Broadcast(ev)
		return summary, 200, nil
	}
	if !s.hub.SendToDevice(targetID, ev) {
		return "", 409, fmt.Errorf("该设备当前离线，无法执行远程控制")
	}
	return summary, 200, nil
}

func (s *Server) handleAdminControlDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	var req deviceControlRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	summary, code, err := s.executeDeviceControl(id, req)
	if err != nil {
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": summary})
}

func (s *Server) handleBotControlDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID   string `json:"device_id"`
		DeviceName string `json:"device_name"`
		deviceControlRequest
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	targetID := s.resolveDeviceTarget(req.DeviceID, req.DeviceName)
	if (strings.TrimSpace(req.DeviceID) != "" || strings.TrimSpace(req.DeviceName) != "") && targetID == "" {
		writeError(w, 404, "未找到匹配名称的设备")
		return
	}
	summary, code, err := s.executeDeviceControl(targetID, req.deviceControlRequest)
	if err != nil {
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "reply": summary})
}

func (s *Server) handleDeviceUploadDiagnostics(w http.ResponseWriter, r *http.Request) {
	devID := s.recordDeviceFromRequest(r, true)
	var req struct {
		DeviceID string `json:"device_id"`
		Report   string `json:"report"`
		Logs     string `json:"logs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if strings.TrimSpace(req.DeviceID) != "" {
		devID = sanitizeMeta(req.DeviceID, 64)
	}
	if devID == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	body := strings.TrimSpace(req.Report)
	if body == "" {
		body = strings.TrimSpace(req.Logs)
	}
	if body == "" {
		writeError(w, 400, "诊断日志内容为空")
		return
	}
	if err := s.store.SaveDeviceDiagnostics(devID, body); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "device_id": devID})
}

func (s *Server) handleAdminDeviceDiagnostics(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	d, err := s.store.GetDevice(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "设备不存在")
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"device_id":    d.DeviceID,
		"name":         d.Name,
		"last_diag_at": d.LastDiagAt,
		"report":       d.LastDiagText,
	})
}

func (s *Server) handleBotListDevices(w http.ResponseWriter, r *http.Request) {
	items := s.listDeviceStatuses()
	online := 0
	var lines []string
	for _, d := range items {
		state := "⚪ 离线"
		if d.Online {
			state = "🟢 在线"
			online++
		}
		meta := []string{}
		if d.AppVersionName != "" {
			meta = append(meta, "v"+d.AppVersionName)
		}
		if d.LocalIP != "" {
			meta = append(meta, d.LocalIP)
		} else if d.RemoteIP != "" {
			meta = append(meta, d.RemoteIP)
		}
		suffix := ""
		if len(meta) > 0 {
			suffix = "（" + strings.Join(meta, " · ") + "）"
		}
		lines = append(lines, fmt.Sprintf("  %s %s%s", state, d.DisplayName, suffix))
	}
	reply := fmt.Sprintf("学习设备共 %d 台（在线 %d 台）：\n%s", len(items), online, strings.Join(lines, "\n"))
	if len(items) == 0 {
		reply = "暂无已连接过的学习设备。"
	}
	writeJSON(w, 200, map[string]any{
		"ok":           true,
		"items":        items,
		"online_count": online,
		"total_count":  len(items),
		"reply":        reply,
	})
}
