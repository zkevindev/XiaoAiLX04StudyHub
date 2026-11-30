package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func (s *Server) resolveRequestChildProfileID(r *http.Request) int64 {
	if r == nil {
		return 1
	}
	for _, raw := range []string{r.Header.Get("X-Child-Profile"), r.URL.Query().Get("profile_id")} {
		raw = strings.TrimSpace(raw)
		if raw != "" {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
				if _, err := s.store.GetChildProfile(id); err == nil {
					return id
				}
			}
		}
	}
	devID := strings.TrimSpace(r.Header.Get("X-Device-Id"))
	if devID == "" {
		devID = strings.TrimSpace(r.URL.Query().Get("device_id"))
	}
	if devID != "" {
		return s.store.GetDeviceProfileID(devID)
	}
	return 1
}

func (s *Server) resolveChildProfile(r *http.Request) store.ChildProfile {
	pid := s.resolveRequestChildProfileID(r)
	cp, err := s.store.GetChildProfile(pid)
	if err != nil {
		cp, _ = s.store.GetChildProfile(1)
	}
	return cp
}

func (s *Server) resolveChildProfileByNameOrID(profileID int64, childName string) (store.ChildProfile, bool) {
	if profileID > 0 {
		if cp, err := s.store.GetChildProfile(profileID); err == nil {
			return cp, true
		}
	}
	name := strings.TrimSpace(childName)
	if name != "" {
		list, _ := s.store.ListChildProfiles()
		lower := strings.ToLower(name)
		for _, c := range list {
			if strings.EqualFold(c.Name, name) || strings.Contains(strings.ToLower(c.Name), lower) {
				return c, true
			}
		}
		return store.ChildProfile{}, false
	}
	cp, _ := s.store.GetChildProfile(1)
	return cp, true
}

// matchChildInText detects if a natural-language WeChat message explicitly mentions a child profile name.
func (s *Server) matchChildInText(text string) (store.ChildProfile, bool) {
	list, err := s.store.ListChildProfiles()
	if err != nil || len(list) <= 1 {
		cp, _ := s.store.GetChildProfile(1)
		return cp, false
	}
	for _, c := range list {
		if c.Name != "" && c.Name != "默认宝贝" && strings.Contains(text, c.Name) {
			return c, true
		}
	}
	cp, _ := s.store.GetChildProfile(1)
	return cp, false
}

func (s *Server) handleAdminListProfiles(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListChildProfiles()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAdminCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req store.ChildProfile
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	created, err := s.store.CreateChildProfile(req)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, created)
}

func (s *Server) handleAdminUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的档案 ID")
		return
	}
	var req store.ChildProfile
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	req.ID = id
	updated, err := s.store.UpdateChildProfile(req)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "孩子档案不存在")
		return
	}
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, updated)
}

func (s *Server) handleAdminDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的档案 ID")
		return
	}
	if err := s.store.DeleteChildProfile(id); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleAdminBindDeviceProfile(w http.ResponseWriter, r *http.Request) {
	devID := strings.TrimSpace(r.PathValue("id"))
	if devID == "" {
		writeError(w, 400, "缺少设备 ID")
		return
	}
	var req struct {
		ProfileID int64 `json:"profile_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	updated, err := s.store.SetDeviceProfile(devID, req.ProfileID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "设备不存在")
		return
	}
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.SendToDevice(devID, DeviceEvent{Type: "settings_updated", Message: "家长已切换该设备的孩子档案"})
	writeJSON(w, 200, updated)
}

func (s *Server) handleBotListProfiles(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListChildProfiles()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	var lines []string
	for _, c := range items {
		def := ""
		if c.IsDefault {
			def = "（默认）"
		}
		lines = append(lines, fmt.Sprintf("  #%d %s%s · %s", c.ID, c.Name, def, c.CurriculumProfile().Description()))
	}
	reply := fmt.Sprintf("当前共有 %d 个孩子档案：\n%s", len(items), strings.Join(lines, "\n"))
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "reply": reply})
}
