package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

func (s *Server) handleVoiceUsage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := 7
	if raw := q.Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 7 && n != 30) {
			writeError(w, 400, "请选择近 7 天或近 30 天")
			return
		}
		days = n
	}
	provider, source := q.Get("provider"), q.Get("source")
	switch provider {
	case "", "openai", "gemini", "moss":
	default:
		writeError(w, 400, "语音厂商筛选条件无效")
		return
	}
	if source != "" && source != "web" && source != "lx04" {
		writeError(w, 400, "来源筛选条件无效")
		return
	}
	page := 1
	if raw := q.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, 400, "页码无效")
			return
		}
		page = n
	}
	result, err := s.store.QueryVoiceUsage(r.Context(), store.VoiceUsageFilter{
		Since:    time.Now().Add(-time.Duration(days) * 24 * time.Hour),
		Provider: provider, Source: source, Page: page, Limit: 30,
	})
	if err != nil {
		writeError(w, 503, "暂时无法读取语音用量，请重试")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, result)
}
