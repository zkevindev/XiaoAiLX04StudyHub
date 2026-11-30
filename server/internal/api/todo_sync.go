package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func (s *Server) handleSyncTodoCompletion(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的任务 ID")
		return
	}
	var req struct {
		RequestID   string `json:"request_id"`
		CompletedAt string `json:"completed_at"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&req); err != nil {
		writeError(w, 400, "打卡记录格式不正确")
		return
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "打卡记录格式不正确")
		return
	}
	req.RequestID = strings.TrimSpace(req.RequestID)
	at, err := time.Parse(time.RFC3339, req.CompletedAt)
	if err != nil || len(req.RequestID) < 8 || len(req.RequestID) > 100 {
		writeError(w, 400, "打卡记录缺少有效的时间或编号")
		return
	}
	item, replayed, err := s.store.CompleteTodoSynced(id, req.RequestID, at, time.Now())
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, 404, "家长已移除这项任务，请核对本机记录")
		return
	case errors.Is(err, store.ErrCompletionTooOld):
		writeError(w, 410, "这条打卡记录已超过 15 天，请家长核对")
		return
	case errors.Is(err, store.ErrCompletionClock):
		writeError(w, 422, "音箱打卡时间有误，请检查系统日期和时间")
		return
	case errors.Is(err, store.ErrCompletionConflict):
		writeError(w, 409, "这条打卡记录编号冲突，请家长核对")
		return
	case err != nil:
		log.Printf("sync todo completion: %v", err)
		writeError(w, 500, "打卡暂未确认，请稍后重试")
		return
	}
	earned := 0
	if item.Status == "done" {
		earned = s.awardStarsForTodoCompletion(item)
	}
	summary, err := s.store.GetStarSummary()
	if err != nil {
		writeError(w, 500, "打卡已记录，星星状态稍后同步")
		return
	}
	if !replayed {
		s.hub.Broadcast(DeviceEvent{Type: "todo_updated", Data: item})
	}
	writeJSON(w, 200, map[string]any{"id": item.ID, "status": item.Status, "todo": item, "replayed": replayed,
		"completed_at": item.CompletedAt, "stars_earned": earned, "stars_total": summary.TotalStars, "streak_days": summary.StreakDays})
}
