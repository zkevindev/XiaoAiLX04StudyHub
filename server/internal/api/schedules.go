package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/store"
)

var reHHMM = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListSchedules()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title     string `json:"title"`
		TimeOfDay string `json:"time_of_day"`
		Weekdays  string `json:"weekdays"`
		Message   string `json:"message"`
		Enabled   *bool  `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	title := strings.TrimSpace(req.Title)
	t := strings.TrimSpace(req.TimeOfDay)
	if title == "" {
		writeError(w, 400, "提醒标题不能为空")
		return
	}
	if !reHHMM.MatchString(t) {
		writeError(w, 400, "提醒时间请使用 HH:MM 格式（如 19:30）")
		return
	}
	en := true
	if req.Enabled != nil {
		en = *req.Enabled
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		msg = "时间到啦，该" + title + "咯！"
	}
	created, err := s.store.CreateSchedule(store.StudySchedule{
		Title:     title,
		TimeOfDay: t,
		Weekdays:  strings.TrimSpace(req.Weekdays),
		Message:   msg,
		Enabled:   en,
	})
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 201, created)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的 ID")
		return
	}
	var req store.StudySchedule
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	req.ID = id
	if strings.TrimSpace(req.Title) == "" || !reHHMM.MatchString(strings.TrimSpace(req.TimeOfDay)) {
		writeError(w, 400, "需要有效的标题与 HH:MM 时间")
		return
	}
	updated, err := s.store.UpdateSchedule(req)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "作息提醒不存在")
		return
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, updated)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteSchedule(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"ok": true})
}
