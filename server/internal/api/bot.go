package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func (s *Server) configuredBotToken() string {
	token := strings.TrimSpace(s.store.GetSetting("bot_api_key"))
	if token == s.cfg.DeviceToken {
		return ""
	}
	return token
}

// isBotAuthed accepts the configured bot credential or a parent session.
func (s *Server) isBotAuthed(r *http.Request) bool {
	if s.isAdminAuthed(r) {
		return true
	}
	token := strings.TrimSpace(r.Header.Get("X-Bot-Token"))
	if token == "" {
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			token = strings.TrimSpace(auth[7:])
		}
	}
	configuredKey := s.configuredBotToken()
	return configuredKey != "" && subtle.ConstantTimeCompare([]byte(token), []byte(configuredKey)) == 1
}

func (s *Server) requireBotOrAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isBotAuthed(r) {
			writeError(w, http.StatusUnauthorized, "需要配置正确的机器人访问令牌（Authorization: Bearer <BOT_API_KEY> 或 X-Bot-Token）")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleBotSummary(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			writeError(w, 400, "日期格式请使用 YYYY-MM-DD")
			return
		}
	}
	pid := s.resolveRequestChildProfileID(r)
	if childName := strings.TrimSpace(r.URL.Query().Get("child")); childName != "" {
		cp, ok := s.resolveChildProfileByNameOrID(0, childName)
		if !ok {
			writeError(w, 404, "未找到匹配名称的孩子档案："+childName)
			return
		}
		pid = cp.ID
	}
	report := s.buildDailyReportForChild(pid, date)
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"profile_id": pid,
		"report":     report,
		"reply":      report.Title + "\n\n" + report.Text,
	})
}

func (s *Server) handleBotListTodos(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		writeError(w, 400, "日期格式请使用 YYYY-MM-DD")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	childTag := ""
	if childName := strings.TrimSpace(r.URL.Query().Get("child")); childName != "" {
		cp, ok := s.resolveChildProfileByNameOrID(0, childName)
		if !ok {
			writeError(w, 404, "未找到匹配名称的孩子档案："+childName)
			return
		}
		pid = cp.ID
		childTag = "（" + cp.Name + "）"
	}
	items, err := s.store.ListTodosForChild(pid, date)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	var lines []string
	done := 0
	for _, t := range items {
		mark := "⏳"
		if t.Status == "done" {
			mark = "✅"
			done++
		}
		lines = append(lines, fmt.Sprintf("%s %s（%d分钟）", mark, t.Title, t.EstimatedMin))
	}
	reply := fmt.Sprintf("%s%s 作业清单（已完成 %d/%d）：\n%s", date, childTag, done, len(items), strings.Join(lines, "\n"))
	if len(items) == 0 {
		reply = fmt.Sprintf("%s%s 还没有安排作业。", date, childTag)
	}
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"profile_id": pid,
		"task_date":  date,
		"items":      items,
		"done":       done,
		"total":      len(items),
		"reply":      reply,
	})
}

type botTodoItemInput struct {
	Title        string `json:"title"`
	Subject      string `json:"subject"`
	ActionType   string `json:"action_type"`
	EstimatedMin int    `json:"estimated_min"`
}

func (s *Server) createTodosFromBot(ctx context.Context, profileID int64, rawText string, structured []botTodoItemInput, taskDate string, announce bool) ([]store.Todo, int, string, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if taskDate == "" {
		taskDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", taskDate); err != nil {
		return nil, 0, "", fmt.Errorf("日期格式请使用 YYYY-MM-DD")
	}
	profile := s.currentProfile()
	childTag := ""
	if cp, err := s.store.GetChildProfile(profileID); err == nil && cp.ID > 1 {
		profile = cp.CurriculumProfile()
		childTag = "（" + cp.Name + "）"
	}

	var toCreate []store.Todo
	wordListsCreated := 0

	if len(structured) > 0 {
		for _, it := range structured {
			title := strings.TrimSpace(it.Title)
			if title == "" {
				continue
			}
			subj := normalizeBotSubject(it.Subject, title)
			act := normalizeBotAction(it.ActionType, subj, title)
			mins := it.EstimatedMin
			if mins <= 0 {
				mins = 15
			}
			toCreate = append(toCreate, store.Todo{
				TaskDate:      taskDate,
				Title:         title,
				Subject:       subj,
				ActionType:    act,
				ActionPayload: defaultActionPayload(act, mins),
				EstimatedMin:  mins,
				AnnounceTTS:   announce,
			})
		}
	} else {
		rawText = strings.TrimSpace(rawText)
		if rawText == "" {
			return nil, 0, "", fmt.Errorf("请提供作业内容 raw_text 或 items")
		}
		var parsed llm.ParsedHomework
		var parseErr error
		if s.effectiveLLMOptions().APIKey != "" {
			parsed, parseErr = s.llm.ParseHomework(ctx, s.llmOptionsForPurpose("homework_parse"), profile.Description(), rawText)
		} else {
			parseErr = fmt.Errorf("llm not configured")
		}

		var cnListID, enListID int64
		if parseErr == nil && len(parsed.ChineseWords) > 0 {
			rawItems, _ := json.Marshal(parsed.ChineseWords)
			if wl, err := s.store.CreateWordList(store.WordList{
				Subject:     "chinese",
				Title:       fmt.Sprintf("微信布置听写（%s）", taskDate),
				GradeLevel:  profile.LegacyLevel(),
				SchoolGrade: profile.SchoolGrade,
				Semester:    profile.Semester,
				Items:       rawItems,
				IsActive:    true,
			}); err == nil {
				cnListID = wl.ID
				wordListsCreated++
			}
		}
		if parseErr == nil && len(parsed.EnglishWords) > 0 {
			rawItems, _ := json.Marshal(parsed.EnglishWords)
			if wl, err := s.store.CreateWordList(store.WordList{
				Subject:     "english",
				Title:       fmt.Sprintf("微信布置英语（%s）", taskDate),
				GradeLevel:  profile.LegacyLevel(),
				SchoolGrade: profile.SchoolGrade,
				Semester:    profile.Semester,
				Items:       rawItems,
				IsActive:    true,
			}); err == nil {
				enListID = wl.ID
				wordListsCreated++
			}
		}

		if parseErr == nil && len(parsed.Todos) > 0 {
			for _, t := range parsed.Todos {
				title := strings.TrimSpace(t.Title)
				if title == "" {
					continue
				}
				subj := normalizeBotSubject(t.Subject, title)
				act := normalizeBotAction(t.ActionType, subj, title)
				mins := t.EstimatedMin
				if mins <= 0 {
					mins = 15
				}
				payload := defaultActionPayload(act, mins)
				if act == "chinese_dictation" && cnListID > 0 {
					payload = fmt.Sprintf(`{"list_id":%d}`, cnListID)
				} else if act == "english_words" && enListID > 0 {
					payload = fmt.Sprintf(`{"list_id":%d}`, enListID)
				}
				toCreate = append(toCreate, store.Todo{
					TaskDate:      taskDate,
					Title:         title,
					Subject:       subj,
					ActionType:    act,
					ActionPayload: payload,
					EstimatedMin:  mins,
					AnnounceTTS:   announce,
				})
			}
		} else {
			// Deterministic fallback when LLM is not configured or returns no items.
			for _, piece := range splitHomeworkPieces(rawText) {
				subj := normalizeBotSubject("", piece)
				act := normalizeBotAction("", subj, piece)
				mins := extractMinutes(piece, 15)
				toCreate = append(toCreate, store.Todo{
					TaskDate:      taskDate,
					Title:         piece,
					Subject:       subj,
					ActionType:    act,
					ActionPayload: defaultActionPayload(act, mins),
					EstimatedMin:  mins,
					AnnounceTTS:   announce,
				})
			}
		}
	}

	if len(toCreate) == 0 {
		return nil, 0, "", fmt.Errorf("未能识别出有效的作业项")
	}

	created := make([]store.Todo, 0, len(toCreate))
	for _, item := range toCreate {
		c, err := s.store.CreateTodoForChild(profileID, item)
		if err != nil {
			return created, wordListsCreated, "", err
		}
		created = append(created, c)
	}

	ev := DeviceEvent{Type: "todo_created", Data: created}
	if announce && taskDate == time.Now().Format("2006-01-02") && s.store.GetSetting("announce_new_todo") != "false" {
		if len(created) == 1 {
			ev.Message = "家长通过微信布置了新作业：" + created[0].Title
		} else {
			ev.Message = fmt.Sprintf("家长通过微信发来 %d 项新作业，快来看看今天的清单吧。", len(created))
		}
		ev.TTSURL = s.ttsURL(ev.Message, "zh")
	}
	s.hub.Broadcast(ev)

	var lines []string
	for i, c := range created {
		lines = append(lines, fmt.Sprintf("%d. %s（%d分钟）", i+1, c.Title, c.EstimatedMin))
	}
	reply := fmt.Sprintf("已为 %s%s 布置 %d 项作业并同步到 LX04：\n%s", taskDate, childTag, len(created), strings.Join(lines, "\n"))
	if wordListsCreated > 0 {
		reply += fmt.Sprintf("\n（同时自动生成了 %d 份配套词表）", wordListsCreated)
	}
	return created, wordListsCreated, reply, nil
}

func (s *Server) handleBotCreateTodos(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RawText     string             `json:"raw_text"`
		Text        string             `json:"text"`
		Items       []botTodoItemInput `json:"items"`
		TaskDate    string             `json:"task_date"`
		AnnounceTTS *bool              `json:"announce_tts"`
		ProfileID   int64              `json:"profile_id"`
		ChildName   string             `json:"child_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	cp, ok := s.resolveChildProfileByNameOrID(req.ProfileID, req.ChildName)
	if !ok {
		writeError(w, 404, "未找到匹配名称的孩子档案："+req.ChildName)
		return
	}
	raw := strings.TrimSpace(req.RawText)
	if raw == "" {
		raw = strings.TrimSpace(req.Text)
	}
	announce := true
	if req.AnnounceTTS != nil {
		announce = *req.AnnounceTTS
	}
	created, wlCount, reply, err := s.createTodosFromBot(r.Context(), cp.ID, raw, req.Items, req.TaskDate, announce)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{
		"ok":                 true,
		"items":              created,
		"count":              len(created),
		"word_lists_created": wlCount,
		"reply":              reply,
	})
}

func (s *Server) handleBotSendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sender     string `json:"sender"`
		Content    string `json:"content"`
		DeviceID   string `json:"device_id"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Content) == "" {
		writeError(w, 400, "留言内容不能为空")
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
	targetID := s.resolveDeviceTarget(req.DeviceID, req.DeviceName)
	spoken := sender + "给你发来一条留言：" + content
	ev := DeviceEvent{
		Type:    "parent_message",
		Message: content,
		TTSURL:  s.ttsURL(spoken, "zh"),
		Data:    msg,
	}
	delivered, targeted := s.sendDeviceEvent(targetID, ev)
	if targeted && !delivered {
		writeError(w, 409, "指定设备当前离线，无法推送留言")
		return
	}
	scope := fmt.Sprintf("当前在线 %d 台", s.hub.Count())
	if targeted {
		scope = "指定设备"
	}
	writeJSON(w, 201, map[string]any{
		"ok":      true,
		"message": msg,
		"reply":   fmt.Sprintf("已把留言发送到 LX04（%s）：「%s」", scope, content),
	})
}

func (s *Server) handleBotAdjustStars(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Delta     int    `json:"delta"`
		Reason    string `json:"reason"`
		ProfileID int64  `json:"profile_id"`
		ChildName string `json:"child_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Delta == 0 {
		writeError(w, 400, "请提供非零的 delta 星星数")
		return
	}
	cp, ok := s.resolveChildProfileByNameOrID(req.ProfileID, req.ChildName)
	if !ok {
		writeError(w, 404, "未找到匹配名称的孩子档案："+req.ChildName)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		if req.Delta > 0 {
			reason = "家长微信表扬奖励"
		} else {
			reason = "家长微信调整"
		}
	}
	if _, err := s.store.AwardStarsForChild(cp.ID, req.Delta, reason, ""); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	sum, _ := s.store.GetStarSummaryForChild(cp.ID)
	sign := "+"
	if req.Delta < 0 {
		sign = ""
	}
	childTag := ""
	if cp.ID > 1 {
		childTag = "（" + cp.Name + "）"
	}
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"profile_id": cp.ID,
		"stars":      sum,
		"reply":      fmt.Sprintf("星星已更新%s（%s%d ★，原因：%s），当前共有 %d 颗星星！", childTag, sign, req.Delta, reason, sum.TotalStars),
	})
}

func (s *Server) handleBotPlayStory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StoryID    int64  `json:"story_id"`
		Topic      string `json:"topic"`
		Category   string `json:"category"`
		DeviceID   string `json:"device_id"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	var st store.Story
	var err error
	if req.StoryID > 0 {
		st, err = s.store.GetStory(req.StoryID)
		if err != nil {
			writeError(w, 404, "故事不存在")
			return
		}
	} else {
		topic := strings.TrimSpace(req.Topic)
		if topic == "" {
			list, lerr := s.store.ListStories(strings.TrimSpace(req.Category))
			if lerr != nil || len(list) == 0 {
				writeError(w, 404, "故事库为空，请提供故事主题 topic")
				return
			}
			st = list[0]
		} else {
			cat := strings.TrimSpace(req.Category)
			if cat == "" {
				cat = "bedtime"
			}
			gen, gerr := s.llm.GenerateStoryForProfile(r.Context(), s.llmOptionsForPurpose("story_generate"), s.currentProfile(), topic, cat)
			if gerr != nil {
				writeError(w, 502, "AI 生成故事失败: "+gerr.Error())
				return
			}
			st, err = s.store.CreateStory(store.Story{
				Category: cat,
				Title:    gen.Title,
				Content:  gen.Content,
				Moral:    gen.Moral,
				IsAI:     true,
			})
			if err != nil {
				writeError(w, 500, err.Error())
				return
			}
		}
	}
	dto := s.toStoryDTO(st)
	targetID := s.resolveDeviceTarget(req.DeviceID, req.DeviceName)
	delivered, targeted := s.sendDeviceEvent(targetID, DeviceEvent{
		Type:    "play_story",
		Message: "家长为你点播了故事：《" + st.Title + "》",
		Data:    dto,
	})
	if targeted && !delivered {
		writeError(w, 409, "指定设备当前离线，无法推送故事")
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":    true,
		"story": dto,
		"reply": fmt.Sprintf("已在 LX04 播放注音故事《%s》（共 %d 段）。", st.Title, len(dto.Paragraphs)),
	})
}

var (
	reStarDelta = regexp.MustCompile(`([加奖扣减])\s*(\d+)\s*颗?星`)
	reMinutes   = regexp.MustCompile(`(\d+)\s*分钟`)
	reMathCount = regexp.MustCompile(`(\d+)\s*道`)
	reVolumePct = regexp.MustCompile(`(?:音量|声音).*?(\d{1,3})\s*%?`)
)

// handleBotCommand provides a single natural-language endpoint for WeChat/Octop bots.
func (s *Server) handleBotCommand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text     string `json:"text"`
		Sender   string `json:"sender"`
		TaskDate string `json:"task_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeError(w, 400, "请输入指令内容 text")
		return
	}
	text := strings.TrimSpace(req.Text)
	matchedChild, childExplicit := s.matchChildInText(text)
	targetPID := matchedChild.ID
	if targetPID <= 0 {
		targetPID = 1
	}

	if containsAny(text, "孩子档案", "几个孩子", "档案列表", "宝宝列表") {
		s.handleBotListProfiles(w, r)
		return
	}

	// 1. Star adjustment
	if m := reStarDelta.FindStringSubmatch(text); len(m) == 3 {
		n, _ := strconv.Atoi(m[2])
		if n > 0 {
			if m[1] == "扣" || m[1] == "减" {
				n = -n
			}
			_, _ = s.store.AwardStarsForChild(targetPID, n, "微信指令："+text, "")
			s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
			sum, _ := s.store.GetStarSummaryForChild(targetPID)
			tag := ""
			if childExplicit {
				tag = "（" + matchedChild.Name + "）"
			}
			writeJSON(w, 200, map[string]any{
				"ok":         true,
				"action":     "adjust_stars",
				"profile_id": targetPID,
				"stars":      sum,
				"reply":      fmt.Sprintf("已调整%s %+d 颗星，当前共 %d 颗星星！", tag, n, sum.TotalStars),
			})
			return
		}
	}

	// 2. Parent message to LX04
	for _, prefix := range []string{"传话：", "传话:", "留言：", "留言:", "告诉孩子：", "告诉孩子:", "跟孩子说：", "跟孩子说:", "发消息：", "发消息:"} {
		if strings.HasPrefix(text, prefix) {
			content := strings.TrimSpace(strings.TrimPrefix(text, prefix))
			if content == "" {
				writeError(w, 400, "留言内容不能为空")
				return
			}
			sender := strings.TrimSpace(req.Sender)
			if sender == "" {
				sender = "爸爸妈妈"
			}
			msg, err := s.store.CreateParentMessage(sender, content)
			if err != nil {
				writeError(w, 500, err.Error())
				return
			}
			s.hub.Broadcast(DeviceEvent{
				Type:    "parent_message",
				Message: content,
				TTSURL:  s.ttsURL(sender+"给你发来一条留言："+content, "zh"),
				Data:    msg,
			})
			writeJSON(w, 200, map[string]any{
				"ok":      true,
				"action":  "send_message",
				"message": msg,
				"reply":   fmt.Sprintf("已传话到 LX04：「%s」", content),
			})
			return
		}
	}

	// 2.5 Remote device control (volume / night mode / stop audio)
	if m := reVolumePct.FindStringSubmatch(text); len(m) == 2 {
		v, _ := strconv.Atoi(m[1])
		if v >= 0 && v <= 100 {
			summary, code, err := s.executeDeviceControl("", deviceControlRequest{Action: "volume", Volume: &v})
			if err != nil {
				writeError(w, code, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "action": "device_control", "reply": summary})
			return
		}
	}
	if containsAny(text, "进入夜间", "开启夜间", "打开夜间", "息屏护眼") {
		en := true
		summary, code, err := s.executeDeviceControl("", deviceControlRequest{Action: "night_mode", Enabled: &en})
		if err != nil {
			writeError(w, code, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "action": "device_control", "reply": summary})
		return
	}
	if containsAny(text, "退出夜间", "关闭夜间", "亮屏") {
		en := false
		summary, code, err := s.executeDeviceControl("", deviceControlRequest{Action: "night_mode", Enabled: &en})
		if err != nil {
			writeError(w, code, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "action": "device_control", "reply": summary})
		return
	}
	if containsAny(text, "停止播放", "暂停播放", "静音停播") {
		summary, code, err := s.executeDeviceControl("", deviceControlRequest{Action: "stop_audio"})
		if err != nil {
			writeError(w, code, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "action": "device_control", "reply": summary})
		return
	}

	// 3. Query devices or daily progress / mistakes / stars
	if containsAny(text, "设备列表", "哪台在线", "几台音箱", "几台设备", "音箱在线", "设备状态") {
		items := s.listDeviceStatuses()
		online := 0
		var lines []string
		for _, d := range items {
			state := "⚪ 离线"
			if d.Online {
				state = "🟢 在线"
				online++
			}
			ip := d.LocalIP
			if ip == "" {
				ip = d.RemoteIP
			}
			ver := ""
			if d.AppVersionName != "" {
				ver = " v" + d.AppVersionName
			}
			lines = append(lines, fmt.Sprintf("  %s %s%s（%s）", state, d.DisplayName, ver, ip))
		}
		reply := fmt.Sprintf("学习设备共 %d 台（在线 %d 台）：\n%s", len(items), online, strings.Join(lines, "\n"))
		if len(items) == 0 {
			reply = "暂无已连接过的学习设备。"
		}
		writeJSON(w, 200, map[string]any{"ok": true, "action": "list_devices", "items": items, "reply": reply})
		return
	}
	isQuery := containsAny(text, "查一下", "查询", "看看", "进度", "日报", "完成情况", "写完了吗", "做了吗", "错题", "几颗星", "多少星")
	isAssign := containsAny(text, "布置", "安排作业", "下发", "添加作业", "加个作业", "今日作业：", "作业：")
	if isQuery && !isAssign {
		report := s.buildDailyReportForChild(targetPID, req.TaskDate)
		writeJSON(w, 200, map[string]any{
			"ok":         true,
			"action":     "query_summary",
			"profile_id": targetPID,
			"report":     report,
			"reply":      report.Title + "\n\n" + report.Text,
		})
		return
	}

	// 4. Default / homework assignment
	cleanText := text
	for _, p := range []string{"布置作业：", "布置作业:", "布置今天作业：", "布置今天作业:", "布置", "安排作业：", "安排作业:"} {
		cleanText = strings.TrimPrefix(cleanText, p)
	}
	cleanText = strings.TrimSpace(cleanText)
	created, wlCount, reply, err := s.createTodosFromBot(r.Context(), targetPID, cleanText, nil, req.TaskDate, true)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{
		"ok":                 true,
		"action":             "assign_homework",
		"items":              created,
		"count":              len(created),
		"word_lists_created": wlCount,
		"reply":              reply,
	})
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func normalizeBotSubject(subj, title string) string {
	switch strings.ToLower(strings.TrimSpace(subj)) {
	case "chinese", "english", "math", "focus", "music", "general":
		return strings.ToLower(strings.TrimSpace(subj))
	}
	switch {
	case containsAny(title, "语文", "听写", "生字", "古诗", "拼音", "朗读", "背诵"):
		return "chinese"
	case containsAny(title, "英语", "单词", "跟读", "English", "english"):
		return "english"
	case containsAny(title, "数学", "口算", "算术", "计算"):
		return "math"
	case containsAny(title, "专注", "番茄", "阅读", "看书", "练字"):
		return "focus"
	default:
		return "general"
	}
}

func normalizeBotAction(act, subj, title string) string {
	switch strings.ToLower(strings.TrimSpace(act)) {
	case "chinese_dictation", "english_words", "math_quiz", "focus_timer", "music", "plain":
		return strings.ToLower(strings.TrimSpace(act))
	}
	switch {
	case containsAny(title, "听写"):
		return "chinese_dictation"
	case subj == "english" && containsAny(title, "单词", "词卡", "跟读"):
		return "english_words"
	case containsAny(title, "口算", "计算题"):
		return "math_quiz"
	case containsAny(title, "专注", "阅读", "看书", "番茄", "分钟"):
		return "focus_timer"
	default:
		return "plain"
	}
}

func defaultActionPayload(act string, mins int) string {
	switch act {
	case "focus_timer":
		return fmt.Sprintf(`{"minutes":%d}`, mins)
	case "math_quiz":
		return `{"count":10}`
	default:
		return "{}"
	}
}

func extractMinutes(s string, fallback int) int {
	if m := reMinutes.FindStringSubmatch(s); len(m) == 2 {
		if v, err := strconv.Atoi(m[1]); err == nil && v >= 1 && v <= 120 {
			return v
		}
	}
	return fallback
}

func splitHomeworkPieces(raw string) []string {
	r := strings.NewReplacer("\r\n", "\n", "；", "\n", ";", "\n", "，", "\n", "、", "\n")
	lines := strings.Split(r.Replace(raw), "\n")
	out := make([]string, 0, len(lines))
	numPrefix := regexp.MustCompile(`^\s*\d+[.、)）]\s*`)
	for _, l := range lines {
		l = strings.TrimSpace(numPrefix.ReplaceAllString(l, ""))
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
