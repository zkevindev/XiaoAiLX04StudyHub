package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
)

// --- OTA Metadata & Handlers ---

type OtaMeta struct {
	VersionCode int    `json:"version_code"`
	VersionName string `json:"version_name"`
	Notes       string `json:"notes"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	UpdatedAt   string `json:"updated_at"`
	DownloadURL string `json:"download_url"`
	Channel     string `json:"channel,omitempty"`
}

func (s *Server) otaDir() string {
	return filepath.Join(s.cfg.DataDir, "ota")
}

func (s *Server) loadOtaMeta() *OtaMeta {
	raw, err := os.ReadFile(filepath.Join(s.otaDir(), "meta.json"))
	if err != nil {
		return nil
	}
	var m OtaMeta
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(s.otaDir(), "latest.apk")); err != nil {
		return nil
	}
	m.DownloadURL = "/api/v1/ota/download"
	return &m
}

func (s *Server) handleOtaLatest(w http.ResponseWriter, r *http.Request) {
	m := s.otaMetaForRequest(r)
	if m == nil {
		writeJSON(w, 200, map[string]any{"available": false, "version_code": 0})
		return
	}
	writeJSON(w, 200, map[string]any{
		"available":    true,
		"version_code": m.VersionCode,
		"version_name": m.VersionName,
		"notes":        m.Notes,
		"sha256":       m.SHA256,
		"size_bytes":   m.SizeBytes,
		"updated_at":   m.UpdatedAt,
		"download_url": m.DownloadURL,
		"channel":      m.Channel,
	})
}

func (s *Server) handleOtaDownload(w http.ResponseWriter, r *http.Request) {
	m := s.otaMetaForRequest(r)
	apkPath := s.otaAPKPath(m)
	if m == nil || apkPath == "" {
		writeError(w, 404, "暂无可下载的 OTA 安装包")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="lx04-study-launcher.apk"`)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-OTA-SHA256", m.SHA256)
	http.ServeFile(w, r, apkPath)
}

func (s *Server) handleAdminOtaUpload(w http.ResponseWriter, r *http.Request) {
	s.handleOtaReleaseUpload(w, r)
}

// --- Stars & Rewards Handlers ---

func (s *Server) awardStarsForTodoCompletion(t store.Todo) int {
	if t.Status != "done" {
		return 0
	}
	pid := s.store.GetTodoProfileID(t.ID)
	awarded := 0
	if ok, _ := s.store.AwardStarsForChild(pid, 1, "完成作业："+t.Title, fmt.Sprintf("todo_%d", t.ID)); ok {
		awarded += 1
	}
	// Check if all todos for that date are now done
	todos, err := s.store.ListTodosForChild(pid, t.TaskDate)
	if err == nil && len(todos) > 0 {
		allDone := true
		for _, item := range todos {
			if item.Status != "done" {
				allDone = false
				break
			}
		}
		if allDone {
			if ok, _ := s.store.AwardStarsForChild(pid, 2, "今日作业全部大通关奖励", "all_done_"+t.TaskDate); ok {
				awarded += 2
				s.notifyRealtimeEvent("todos_all_done", "LX04 今日作业全部通关！", fmt.Sprintf("太棒啦！%s 的 %d 项作业已全部打卡完成，额外奖励 +2 颗星星！", t.TaskDate, len(todos)))
			}
		}
	}
	return awarded
}

func (s *Server) handleGetStars(w http.ResponseWriter, r *http.Request) {
	pid := s.resolveRequestChildProfileID(r)
	sum, err := s.store.GetStarSummaryForChild(pid)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, sum)
}

func (s *Server) handleAdminAdjustStars(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Delta == 0 {
		writeError(w, 400, "请输入有效的星星数量")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		if req.Delta > 0 {
			reason = "家长表扬奖励"
		} else {
			reason = "家长手动调整"
		}
	}
	pid := s.resolveRequestChildProfileID(r)
	if _, err := s.store.AwardStarsForChild(pid, req.Delta, reason, ""); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	sum, _ := s.store.GetStarSummaryForChild(pid)
	writeJSON(w, 200, sum)
}

func (s *Server) handleCreateReward(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string `json:"title"`
		StarCost int    `json:"star_cost"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeError(w, 400, "心愿名称不能为空")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	created, err := s.store.CreateRewardForChild(pid, strings.TrimSpace(req.Title), req.StarCost)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, created)
}

func (s *Server) handleDeleteReward(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteReward(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleRedeemReward(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	rw, err := s.store.RedeemRewardForChild(pid, id)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	sum, _ := s.store.GetStarSummaryForChild(pid)
	s.notifyRealtimeEvent("reward_redeemed", "LX04 心愿兑换通知", fmt.Sprintf("孩子刚刚兑换了心愿「%s」（消耗 %d ★，剩余 %d ★）", rw.Title, rw.StarCost, sum.TotalStars))
	writeJSON(w, 200, map[string]any{"reward": rw, "stars": sum})
}

// --- WeChat Homework AI One-Paste Parser ---

func (s *Server) handleAdminParseHomework(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text        string `json:"text"`
		GradeLevel  string `json:"grade_level"`
		SchoolGrade *int   `json:"school_grade"`
		Semester    string `json:"semester"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		writeError(w, 400, "请先粘贴老师发布的作业文字")
		return
	}
	year := ""
	if req.SchoolGrade != nil {
		year = strconv.Itoa(*req.SchoolGrade)
	}
	profile, err := s.requestProfile(req.GradeLevel, year, req.Semester)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	gradeLabel := profile.Description()
	parsed, err := s.llm.ParseHomework(r.Context(), s.llmOptionsForPurpose("homework_parse"), gradeLabel, req.Text)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, struct {
		llm.ParsedHomework
		Profile curriculum.Profile `json:"profile"`
	}{parsed, profile})
}

// handleAdminParseHomeworkImage extracts homework tasks and wordlists from an uploaded photo via multimodal LLM.
func (s *Server) handleAdminParseHomeworkImage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, 400, "图片过大（请控制在 8MB 以内）或表单格式错误")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, 400, "请选择要识别的作业或课本照片")
		return
	}
	defer file.Close()
	imgBytes, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil {
		writeError(w, 400, "读取图片失败")
		return
	}
	if len(imgBytes) == 0 {
		writeError(w, 400, "图片内容为空")
		return
	}
	if len(imgBytes) > 8<<20 {
		writeError(w, 400, "图片不能超过 8 MB")
		return
	}
	mimeType := http.DetectContentType(imgBytes)
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		ct := strings.ToLower(header.Header.Get("Content-Type"))
		if strings.HasPrefix(ct, "image/") {
			mimeType = ct
		} else {
			writeError(w, 400, "仅支持 JPG / PNG / WebP 格式图片")
			return
		}
	}
	profile, err := s.requestProfile(r.FormValue("grade_level"), r.FormValue("school_grade"), r.FormValue("semester"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	parsed, err := s.llm.ParseHomeworkFromImage(r.Context(), s.llmOptionsForPurpose("homework_photo_parse"), profile.Description(), mimeType, imgBytes, r.FormValue("note"))
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, struct {
		llm.ParsedHomework
		Profile curriculum.Profile `json:"profile"`
	}{parsed, profile})
}

// --- Multi-Turn Conversation Memory (3 min TTL, max 6 turns) ---

type chatMemory struct {
	profileKey string
	mu         sync.Mutex
	turns      []llm.ChatTurn
	updated    time.Time
}

func (m *chatMemory) Snapshot() []llm.ChatTurn {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.updated) > 3*time.Minute {
		m.turns = nil
		return nil
	}
	cp := make([]llm.ChatTurn, len(m.turns))
	copy(cp, m.turns)
	return cp
}

func (m *chatMemory) Append(userText, assistantText string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.updated) > 3*time.Minute {
		m.turns = nil
	}
	m.turns = append(m.turns,
		llm.ChatTurn{Role: "user", Content: userText},
		llm.ChatTurn{Role: "assistant", Content: assistantText},
	)
	if len(m.turns) > 6 {
		m.turns = m.turns[len(m.turns)-6:]
	}
	m.updated = time.Now()
}

// --- Voice Direct Command Router ---

type VoiceCommand struct {
	Action     string `json:"action"`               // open_todo | start_focus | open_math | open_chinese | open_english | play_music | stop_music | open_stars | open_poem | open_mistakes | enter_night | open_story
	Minutes    int    `json:"minutes,omitempty"`    // for start_focus
	Count      int    `json:"count,omitempty"`      // for open_math
	Difficulty string `json:"difficulty,omitempty"` // for open_math: easy | standard | hard
	AI         bool   `json:"ai,omitempty"`         // for open_math: AI generated quiz
	Playlist   string `json:"playlist,omitempty"`   // hint for play_music
	Topic      string `json:"topic,omitempty"`      // for open_story custom AI topic
}

var numRe = regexp.MustCompile(`\d+`)

func parseMinutesFromText(text string, fallback int) int {
	if m := numRe.FindString(text); m != "" {
		if v, err := strconv.Atoi(m); err == nil && v >= 1 && v <= 90 {
			return v
		}
	}
	cnNums := map[string]int{
		"五": 5, "十": 10, "十五": 15, "二十": 20, "二十五": 25, "三十": 30, "半小时": 30, "四十五": 45,
	}
	for _, k := range []string{"四十五", "二十五", "半小时", "十五", "二十", "三十", "十", "五"} {
		if strings.Contains(text, k) {
			return cnNums[k]
		}
	}
	return fallback
}

func isSpokenQuestion(text string) bool {
	if strings.ContainsAny(text, "？?") {
		return true
	}
	for _, word := range []string{"什么", "怎么", "如何", "为何", "多少", "哪里", "哪儿", "哪个", "哪些", "哪天", "哪首", "几点", "几道", "几项", "几颗", "还有", "还剩", "有没有", "是否", "是不是", "要不要", "能不能", "可不可以", "解释", "介绍", "翻译", "意思", "区别"} {
		if strings.Contains(text, word) {
			return true
		}
	}
	text = strings.TrimRight(text, " 。！!")
	return strings.HasSuffix(text, "吗") || strings.HasSuffix(text, "么") || strings.HasSuffix(text, "呢")
}

func (s *Server) pendingHomework() ([]string, error) {
	todos, err := s.store.ListTodos(time.Now().Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, td := range todos {
		if td.Status != "done" {
			pending = append(pending, td.Title)
		}
	}
	return pending, nil
}

func (s *Server) learningProgressFacts(text string) string {
	if !isSpokenQuestion(text) {
		return ""
	}
	switch {
	case strings.Contains(text, "作业") && (strings.Contains(text, "今天") || strings.Contains(text, "我的") || strings.Contains(text, "还有") || strings.Contains(text, "还剩")):
		pending, err := s.pendingHomework()
		if err != nil {
			return "暂时无法读取今天的作业清单。"
		}
		if len(pending) > 0 && (strings.Contains(text, "哪些") || strings.Contains(text, "什么")) {
			return fmt.Sprintf("今天还有 %d 项作业：%s。", len(pending), strings.Join(pending, "、"))
		}
		return fmt.Sprintf("今天还有 %d 项作业。", len(pending))
	case strings.Contains(text, "星星") && (strings.Contains(text, "几颗") || strings.Contains(text, "多少")):
		stars, err := s.store.GetStarSummary()
		if err != nil {
			return "暂时无法读取星星数量。"
		}
		return fmt.Sprintf("目前累计 %d 颗星星，今天获得 %d 颗。", stars.TotalStars, stars.TodayStars)
	case strings.Contains(text, "错题") && (strings.Contains(text, "几道") || strings.Contains(text, "多少")):
		return fmt.Sprintf("还有 %d 道错题待复习。", s.store.CountUnreviewedMistakes())
	}
	return ""
}

func (s *Server) detectVoiceCommand(text string) (*VoiceCommand, string) {
	t := strings.TrimSpace(text)
	// Strip wake word if user spoke "小屁同学，开始专注20分钟" in one breath
	t = strings.ReplaceAll(t, "小屁同学", "")
	t = strings.ReplaceAll(t, "小智老师", "")
	t = strings.TrimLeft(t, "，,。！？!?. ")
	if isSpokenQuestion(t) {
		return nil, ""
	}

	switch {
	case strings.Contains(t, "停止音乐") || strings.Contains(t, "暂停音乐") || strings.Contains(t, "关闭音乐") || strings.Contains(t, "别放了") || strings.Contains(t, "停掉音乐"):
		return &VoiceCommand{Action: "stop_music"}, "好的，音乐已经帮你暂停啦。"

	case strings.Contains(t, "讲") && strings.Contains(t, "故事") || strings.Contains(t, "听故事") || strings.Contains(t, "故事机") || strings.Contains(t, "成语故事") || strings.Contains(t, "睡前故事"):
		topic := ""
		cat := ""
		if strings.Contains(t, "成语") {
			cat = "idiom"
		} else if strings.Contains(t, "科普") || strings.Contains(t, "科学") {
			cat = "science"
		} else if strings.Contains(t, "睡前") || strings.Contains(t, "晚安") {
			cat = "bedtime"
		} else if len([]rune(t)) >= 6 {
			// e.g. "讲个恐龙探险的故事" -> generate custom AI story!
			topic = t
		}
		if topic != "" {
			return &VoiceCommand{Action: "open_story", Topic: topic}, "好呀！我正在为你现编这个有趣的故事，马上开讲！"
		}
		return &VoiceCommand{Action: "open_story", Playlist: cat}, "好的，打开故事电台，坐好听故事咯！"

	case (strings.Contains(t, "放") || strings.Contains(t, "听") || strings.Contains(t, "播放")) &&
		(strings.Contains(t, "音乐") || strings.Contains(t, "儿歌") || strings.Contains(t, "歌")):
		hint := ""
		if strings.Contains(t, "故事") {
			hint = "故事"
		} else if strings.Contains(t, "英语") || strings.Contains(t, "磨耳朵") {
			hint = "英语"
		} else if strings.Contains(t, "儿歌") {
			hint = "儿歌"
		}
		return &VoiceCommand{Action: "play_music", Playlist: hint}, "好的，这就为你打开音乐熏听。"

	case strings.Contains(t, "专注") || strings.Contains(t, "番茄钟") || strings.Contains(t, "倒计时"):
		mins := parseMinutesFromText(t, 20)
		return &VoiceCommand{Action: "start_focus", Minutes: mins}, fmt.Sprintf("好的，已为你开启 %d 分钟专注计时，专心加油哦！", mins)

	case strings.Contains(t, "作业") && (strings.Contains(t, "打开") || strings.Contains(t, "看看") || strings.Contains(t, "清单")):
		pending, _ := s.pendingHomework()
		if len(pending) == 0 {
			return &VoiceCommand{Action: "open_todo"}, "太棒啦，今天的作业已经全部完成咯！"
		}
		return &VoiceCommand{Action: "open_todo"}, fmt.Sprintf("今天还有 %d 项作业：%s。", len(pending), strings.Join(pending, "，"))

	case strings.Contains(t, "口算") || (strings.Contains(t, "数学") && (strings.Contains(t, "练") || strings.Contains(t, "做") || strings.Contains(t, "来") || strings.Contains(t, "打开") || strings.Contains(t, "出题") || strings.Contains(t, "出"))):
		cnt := parseMinutesFromText(t, 10)
		if cnt > 30 {
			cnt = 10
		}
		diff := ""
		diffName := ""
		if strings.Contains(t, "轻松") || strings.Contains(t, "简单") || strings.Contains(t, "容易") {
			diff = "easy"
			diffName = "轻松难度"
		} else if strings.Contains(t, "挑战") || strings.Contains(t, "困难") || strings.Contains(t, "难") {
			diff = "hard"
			diffName = "挑战难度"
		} else if strings.Contains(t, "标准") || strings.Contains(t, "普通") || strings.Contains(t, "中等") {
			diff = "standard"
			diffName = "标准难度"
		}
		lowerT := strings.ToLower(t)
		useAI := strings.Contains(lowerT, "ai") || strings.Contains(t, "人工智能") || strings.Contains(t, "智能出题") || strings.Contains(t, "帮我出")
		spoken := fmt.Sprintf("好的，我们马上开始 %d 道%s口算练习！", cnt, diffName)
		if useAI {
			spoken = fmt.Sprintf("好的，马上请 AI 为你出 %d 道%s口算题！", cnt, diffName)
		}
		return &VoiceCommand{Action: "open_math", Count: cnt, Difficulty: diff, AI: useAI}, spoken

	case strings.Contains(t, "听写") || (strings.Contains(t, "语文") && (strings.Contains(t, "生字") || strings.Contains(t, "打开") || strings.Contains(t, "练"))):
		return &VoiceCommand{Action: "open_chinese"}, "好的，已打开语文田字格听写，准备好纸和笔哦。"

	case strings.Contains(t, "英语") || strings.Contains(t, "词卡") || strings.Contains(t, "背单词") || strings.Contains(t, "读单词"):
		if len([]rune(t)) <= 12 {
			return &VoiceCommand{Action: "open_english"}, "好的，打开英语四线格词卡，跟我一起大声读吧！"
		}

	case strings.Contains(t, "星星") || strings.Contains(t, "勋章") || strings.Contains(t, "心愿"):
		sum, _ := s.store.GetStarSummary()
		return &VoiceCommand{Action: "open_stars"}, fmt.Sprintf("你现在已经攒了 %d 颗星星，连续打卡 %d 天啦，真棒！", sum.TotalStars, sum.StreakDays)

	case strings.Contains(t, "古诗") || strings.Contains(t, "背诗") || strings.Contains(t, "背诵"):
		return &VoiceCommand{Action: "open_poem"}, "好的，已打开古诗背诵抽查，选一首开始背吧！"

	case strings.Contains(t, "错题"):
		cnt := s.store.CountUnreviewedMistakes()
		if cnt == 0 {
			return &VoiceCommand{Action: "open_mistakes"}, "太棒啦，错题本已经被你全部消灭干净咯！"
		}
		return &VoiceCommand{Action: "open_mistakes"}, fmt.Sprintf("还有 %d 道错题等着我们去消灭，加油！", cnt)

	case strings.Contains(t, "晚安") || strings.Contains(t, "夜间模式") || strings.Contains(t, "护眼时钟"):
		return &VoiceCommand{Action: "enter_night"}, "晚安，好梦哦！屏幕已经调成夜间护眼时钟啦。"

	case strings.Contains(t, "宠物") || strings.Contains(t, "小橘") || strings.Contains(t, "豆包") || strings.Contains(t, "棉棉") || (strings.Contains(t, "小猫") && strings.Contains(t, "玩")) || (strings.Contains(t, "小狗") && strings.Contains(t, "玩")):
		return &VoiceCommand{Action: "open_pet"}, "好呀！桌面小伙伴马上出来陪你玩！"
	}
	return nil, ""
}

func (m *chatMemory) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turns = nil
	m.profileKey = ""
	m.updated = time.Time{}
}

// Conversation turns are scoped to the same exact year and semester as the
// prompt. A late response from a previous profile cannot enter a newer chat.
func (m *chatMemory) SnapshotForProfile(key string) []llm.ChatTurn {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profileKey != key || time.Since(m.updated) > 3*time.Minute {
		m.turns = nil
	}
	m.profileKey = key
	return append([]llm.ChatTurn(nil), m.turns...)
}
func (m *chatMemory) AppendForProfile(key, userText, assistantText string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profileKey != key {
		return
	}
	if time.Since(m.updated) > 3*time.Minute {
		m.turns = nil
	}
	m.turns = append(m.turns, llm.ChatTurn{Role: "user", Content: userText}, llm.ChatTurn{Role: "assistant", Content: assistantText})
	if len(m.turns) > 6 {
		m.turns = m.turns[len(m.turns)-6:]
	}
	m.updated = time.Now()
}
