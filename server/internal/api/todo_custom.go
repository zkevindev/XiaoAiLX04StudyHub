package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xiaoailx04/studyhub/internal/store"
)

type todoBatchRequest struct {
	RequestID    string   `json:"request_id"`
	TaskDate     string   `json:"task_date"`
	Titles       []string `json:"titles"`
	Subject      string   `json:"subject"`
	EstimatedMin int      `json:"estimated_min"`
	AnnounceTTS  bool     `json:"announce_tts"`
}

func (s *Server) handleCreateTodoBatch(w http.ResponseWriter, r *http.Request) {
	var req todoBatchRequest
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, 400, "清单格式不正确或内容过长")
		return
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "清单格式不正确")
		return
	}
	req.RequestID = strings.TrimSpace(req.RequestID)
	if len(req.RequestID) < 8 || len(req.RequestID) > 100 {
		writeError(w, 400, "请刷新页面后重新下发清单")
		return
	}
	if req.TaskDate == "" {
		req.TaskDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", req.TaskDate); err != nil {
		writeError(w, 400, "请选择有效的作业日期")
		return
	}
	if len(req.Titles) == 0 || len(req.Titles) > 50 {
		writeError(w, 400, "每次请下发 1～50 项作业")
		return
	}
	if req.Subject == "" {
		req.Subject = "general"
	}
	switch req.Subject {
	case "general", "chinese", "english", "math", "focus", "music":
	default:
		writeError(w, 400, "请选择有效的学科")
		return
	}
	if req.EstimatedMin == 0 {
		req.EstimatedMin = 15
	}
	if req.EstimatedMin < 1 || req.EstimatedMin > 120 {
		writeError(w, 400, "预计时长请填写 1～120 分钟")
		return
	}
	items := make([]store.Todo, 0, len(req.Titles))
	for i, title := range req.Titles {
		title = strings.TrimSpace(title)
		if title == "" || utf8.RuneCountInString(title) > 200 {
			writeError(w, 400, fmt.Sprintf("第 %d 项作业请填写 1～200 个字", i+1))
			return
		}
		req.Titles[i] = title
		items = append(items, store.Todo{TaskDate: req.TaskDate, Title: title, Subject: req.Subject, ActionType: "plain", ActionPayload: "{}", EstimatedMin: req.EstimatedMin, AnnounceTTS: req.AnnounceTTS})
	}
	pid := s.resolveRequestChildProfileID(r)
	canonical, _ := json.Marshal(req)
	sum := sha256.Sum256(canonical)
	created, replayed, err := s.store.CreateTodoBatchForChild(pid, items, req.RequestID, hex.EncodeToString(sum[:]))
	if errors.Is(err, store.ErrBatchConflict) {
		writeError(w, 409, "这次下发内容已改变，请重新下发")
		return
	}
	if err != nil {
		writeError(w, 500, "清单暂未保存，请稍后重试")
		return
	}
	if !replayed {
		event := DeviceEvent{Type: "todo_created", Data: created}
		if req.AnnounceTTS && req.TaskDate == time.Now().Format("2006-01-02") && s.store.GetSetting("announce_new_todo") != "false" {
			event.Message = fmt.Sprintf("家长发来 %d 项新作业，记得看看今天的清单。", len(created))
			event.TTSURL = s.ttsURL(event.Message, "zh")
		}
		s.hub.Broadcast(event)
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"items": created, "count": len(created), "replayed": replayed, "task_date": req.TaskDate})
}

func (s *Server) handleTodoCompletions(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	pid := s.resolveRequestChildProfileID(r)
	items, err := s.store.ListTodoCompletionsForChild(pid, now)
	if err != nil {
		writeError(w, 500, "完成记录暂时无法读取，请稍后重试")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "retention_days": store.CompletionHistoryDays,
		"from_date": store.CompletionCutoff(now).Format("2006-01-02"), "through_date": now.Format("2006-01-02")})
}
