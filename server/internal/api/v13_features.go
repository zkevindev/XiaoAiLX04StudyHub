package api

import (
	"encoding/json"
	"fmt"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"hash/fnv"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xiaoailx04/studyhub/internal/store"
)

// --- Poems & Recitation Check ---

func (s *Server) handleListPoems(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if r.URL.Query().Get("scope") == "all" {
		if !s.isAdminAuthed(r) {
			writeError(w, 403, "仅家长可查看全部资源")
			return
		}
		poems, err := s.store.ListPoems("")
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"items": poems, "scope": "all_parent_resources", "not_curriculum": true})
		return
	}
	poems, err := s.store.ListPoemsForProfile(p)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	source := "parent"
	if len(poems) == 0 {
		poems = builtinPoems(p)
		source = "builtin"
	}
	out := profileFields(p)
	out["items"] = poems
	out["source"] = source
	out["coverage"] = "foundation"
	out["not_textbook_aligned"] = true
	writeJSON(w, 200, out)
}

func (s *Server) handleCreatePoem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		store.Poem
		SchoolGrade *int `json:"school_grade"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	p := req.Poem
	phase, year, term, err := resourceProfile(p.GradeLevel, req.SchoolGrade, p.Semester, s.currentProfile().LegacyLevel())
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	p.GradeLevel = phase
	p.SchoolGrade = year
	p.Semester = term
	p.Title = strings.TrimSpace(p.Title)
	p.Content = strings.TrimSpace(p.Content)
	if p.Title == "" || p.Content == "" {
		writeError(w, 400, "古诗标题和内容不能为空")
		return
	}
	created, err := s.store.CreatePoem(p)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, created)
}

func (s *Server) handleDeletePoem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeletePoem(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func onlyHan(s string) []rune {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			out = append(out, r)
		}
	}
	return out
}

func calcHanRecall(expected, spoken string) int {
	exp := onlyHan(expected)
	sp := onlyHan(spoken)
	if len(exp) == 0 {
		return 100
	}
	// Count LCS length so order & homophone tolerance work gracefully
	n, m := len(exp), len(sp)
	dp := make([]int, m+1)
	for i := 1; i <= n; i++ {
		prev := 0
		for j := 1; j <= m; j++ {
			tmp := dp[j]
			if exp[i-1] == sp[j-1] {
				dp[j] = prev + 1
			} else if dp[j-1] > dp[j] {
				dp[j] = dp[j-1]
			}
			prev = tmp
		}
	}
	score := dp[m] * 100 / n
	if score > 100 {
		score = 100
	}
	return score
}

func (s *Server) handleCheckPoem(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, 400, "表单解析失败")
		return
	}
	poemID, _ := strconv.ParseInt(r.FormValue("poem_id"), 10, 64)
	profile, err := s.requestProfile(r.FormValue("grade_level"), r.FormValue("school_grade"), r.FormValue("semester"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	poem, err := s.store.GetPoem(poemID)
	if poemID < 0 {
		for _, item := range builtinPoems(profile) {
			if item.ID == poemID {
				poem = item
				err = nil
				break
			}
		}
	}
	if err != nil {
		writeError(w, 404, "未找到该古诗")
		return
	}
	if poem.SchoolGrade >= 0 && (poem.SchoolGrade != profile.SchoolGrade || (poem.Semester != "all" && profile.Semester != "all" && poem.Semester != profile.Semester)) {
		writeError(w, 409, "古诗不属于当前年级或学期")
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		writeError(w, 400, "缺少录音文件")
		return
	}
	defer file.Close()
	audioBytes, _ := io.ReadAll(io.LimitReader(file, 10<<20))

	spoken, err := s.asr.Transcribe(r.Context(), s.effectiveASROptions(), header.Filename, audioBytes)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	score := calcHanRecall(poem.Content, spoken)
	passed := score >= 70
	starsEarned := 0
	if passed {
		if ok, _ := s.store.AwardStars(1, "背诵古诗通关：《"+poem.Title+"》", fmt.Sprintf("poem_%d", poem.ID)); ok {
			starsEarned = 1
		}
	}

	prompt := fmt.Sprintf(
		"小朋友正在背诵古诗《%s》，原文是：\n%s\n语音识别出来孩子背的是：「%s」。字面匹配率约 %d%%（注意语音识别可能有同音字误差）。请用温暖鼓励的语气点评：如果背得很好就大力夸奖；如果有漏句或卡壳，温和提示漏掉的那一句（不超过65字，纯文本）。",
		poem.Title, poem.Content, spoken, score,
	)
	feedback, err := s.llm.AskForProfile(r.Context(), s.llmOptionsForPurpose("poem_check"), profile, "chinese", prompt)
	if err != nil {
		if passed {
			feedback = fmt.Sprintf("哇，背得太流利啦！《%s》完全过关，给你点个大大的赞！", poem.Title)
		} else {
			feedback = fmt.Sprintf("很棒的尝试！刚才听到了「%s」，再看一眼原文试着背一遍吧！", spoken)
		}
	}

	writeJSON(w, 200, map[string]any{
		"spoken":       spoken,
		"score":        score,
		"passed":       passed,
		"stars_earned": starsEarned,
		"feedback":     feedback,
		"audio_url":    s.ttsURL(feedback, "zh"),
	})
}

// --- Mistakes Review ---

func (s *Server) handleListUnreviewedMistakes(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	items, err := s.store.ListUnreviewedMistakesForChild(pid, p, 30)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "count": s.store.CountUnreviewedMistakesForChild(pid, p), "profile": p, "profile_id": pid})
}

func (s *Server) handleResolveMistake(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	if ok, err := s.store.ResolveMistakeForChild(id, pid, p); err != nil {
		writeError(w, 500, err.Error())
		return
	} else if !ok {
		writeError(w, 404, "未找到当前年级的未复习错题")
		return
	}
	starsEarned := 0
	if ok, _ := s.store.AwardStars(1, "消灭一道错题", fmt.Sprintf("mistake_%d", id)); ok {
		starsEarned = 1
	}
	writeJSON(w, 200, map[string]any{
		"ok":           true,
		"stars_earned": starsEarned,
		"remaining":    s.store.CountUnreviewedMistakesForChild(pid, p),
	})
}

// handleReviewMistake advances the 1/3/7-day schedule; three remembered reviews resolve a mistake.
func (s *Server) handleReviewMistake(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的 ID")
		return
	}
	var req struct {
		Remembered bool `json:"remembered"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	count, resolved, nextAt, err := s.store.AdvanceMistakeReviewForChild(id, pid, p, req.Remembered, time.Now())
	if err != nil {
		writeError(w, 404, "未找到当前孩子与年级的未掌握错题")
		return
	}
	starsEarned := 0
	if resolved {
		if ok, _ := s.store.AwardStars(1, "间隔复习彻底攻克错题", fmt.Sprintf("mistake_%d", id)); ok {
			starsEarned = 1
		}
	}
	nextInterval := 0
	if !resolved {
		nextInterval = 1
		if req.Remembered && count == 1 {
			nextInterval = 3
		} else if req.Remembered && count == 2 {
			nextInterval = 7
		}
	}
	writeJSON(w, 200, map[string]any{
		"ok":                 true,
		"review_count":       count,
		"resolved":           resolved,
		"next_review_at":     nextAt,
		"next_interval_days": nextInterval,
		"stars_earned":       starsEarned,
		"remaining":          s.store.CountUnreviewedMistakesForChild(pid, p),
	})
}

// --- Parent Remote Messages (Real-time WebSocket Push + Voice Reply) ---

func (s *Server) handleListParentMessages(w http.ResponseWriter, r *http.Request) {
	msgs, err := s.store.ListParentMessages(20)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": msgs})
}

func (s *Server) handleAdminSendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sender   string `json:"sender"`
		Content  string `json:"content"`
		DeviceID string `json:"device_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		writeError(w, 400, "传话内容不能为空")
		return
	}
	sender := strings.TrimSpace(req.Sender)
	if sender == "" {
		sender = "爸爸妈妈"
	}
	content := strings.TrimSpace(req.Content)
	msg, err := s.store.CreateParentMessage(sender, content)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	spoken := sender + "给你发来一条留言：" + content
	ev := DeviceEvent{
		Type:    "parent_message",
		Message: content,
		TTSURL:  s.ttsURL(spoken, "zh"),
		Data:    msg,
	}
	delivered, targeted := s.sendDeviceEvent(req.DeviceID, ev)
	if targeted && !delivered {
		writeError(w, 409, "指定设备当前离线，留言已保存但未能实时推送")
		return
	}
	writeJSON(w, 201, msg)
}

func (s *Server) handleDeviceReplyMessage(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	var msgID int64
	var replyText string

	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			writeError(w, 400, "音频表单解析失败")
			return
		}
		msgID, _ = strconv.ParseInt(r.FormValue("message_id"), 10, 64)
		file, header, err := r.FormFile("audio")
		if err != nil {
			writeError(w, 400, "缺少音频文件")
			return
		}
		defer file.Close()
		audioBytes, _ := io.ReadAll(io.LimitReader(file, 10<<20))
		txt, err := s.asr.Transcribe(r.Context(), s.effectiveASROptions(), header.Filename, audioBytes)
		if err != nil {
			writeError(w, 502, err.Error())
			return
		}
		replyText = strings.TrimSpace(txt)
	} else {
		var req struct {
			MessageID int64  `json:"message_id"`
			Text      string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, 400, "JSON 格式错误")
			return
		}
		msgID = req.MessageID
		replyText = strings.TrimSpace(req.Text)
	}

	if replyText == "" {
		writeError(w, 400, "没有听清楚回复内容，请再说一遍")
		return
	}
	if msgID > 0 {
		_ = s.store.ReplyParentMessage(msgID, replyText)
	}
	s.notifyRealtimeEvent("child_reply", "LX04 孩子语音回复了你的传话", "孩子说：「"+replyText+"」")
	writeJSON(w, 200, map[string]any{"ok": true, "reply_text": replyText})
}

// Stable negative IDs keep embedded foundations separate from database resources.
func builtinPoems(p curriculum.Profile) []store.Poem {
	out := make([]store.Poem, 0)
	for _, item := range curriculum.DefaultPoems(p) {
		h := fnv.New32a()
		_, _ = h.Write([]byte(item.ID))
		id := -int64(h.Sum32()) - 1
		out = append(out, store.Poem{ID: id, Title: item.Title, Author: item.Author, GradeLevel: p.LegacyLevel(), SchoolGrade: p.SchoolGrade, Semester: item.Semester, Content: item.Content})
	}
	return out
}
