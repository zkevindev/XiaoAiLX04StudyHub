package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/release"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/tts"
	"github.com/xiaoailx04/studyhub/internal/weather"
)

type Server struct {
	cfg             config.Config
	store           *store.Store
	llm             *llm.Client
	tts             *tts.Engine
	asr             *asr.Client
	music           *music.Library
	weather         weatherResponder
	hub             *Hub
	voiceSessions   chan struct{}
	memory          chatMemory
	mathGenerating  atomic.Bool
	mux             *http.ServeMux
	llmMu           sync.RWMutex
	otaMu           sync.Mutex
	webDAVMu        sync.Mutex
	webDAVRunning   bool
	llmInitErr      error
	adminAuthJobs   chan struct{}
	adminMailMu     sync.RWMutex
	adminMailConfig adminMailConfigRecord
	adminMail       *adminRecoveryMailer
	serverReleases  *release.Manager
	releaseProxyKey string
}

func NewServer(cfg config.Config, st *store.Store, llmClient *llm.Client, ttsEngine *tts.Engine, asrClient *asr.Client, lib *music.Library) *Server {
	s := &Server{
		cfg:           cfg,
		store:         st,
		llm:           llmClient,
		tts:           ttsEngine,
		asr:           asrClient,
		music:         lib,
		weather:       weather.NewClient(),
		hub:           NewHub(),
		voiceSessions: make(chan struct{}, 8),
		mux:           http.NewServeMux(),
		adminAuthJobs: make(chan struct{}, 2),
	}
	s.initializeAdminMail()
	if cfg.ReleaseWorker && cfg.ReleasePublicKey != "" {
		if manager, err := release.Open(cfg.DataDir, cfg.ReleasePublicKey); err != nil {
			log.Printf("Enable server releases: %v", err)
		} else {
			s.serverReleases = manager
		}
	}
	if cfg.ReleaseProxyKey != "" {
		if key, err := os.ReadFile(cfg.ReleaseProxyKey); err == nil && len(strings.TrimSpace(string(key))) >= 32 {
			s.releaseProxyKey = strings.TrimSpace(string(key))
		} else {
			log.Print("Release proxy verification key is unreadable or too short")
		}
	}
	s.llmInitErr = st.InitializeLLMSchema()
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Device-Token")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	s.registerTextbookRoutes()
	s.registerWebDAVRoutes()
	s.registerLLMRoutes()
	// Health
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "devices_online": s.hub.Count()})
	})

	s.registerAdminAuthRoutes()
	s.registerServerReleaseRoutes()

	// Device / shared endpoints (protected by DEVICE_TOKEN if configured, or Admin cookie)
	s.mux.HandleFunc("GET /api/v1/bootstrap", s.requireDeviceOrAdmin(s.handleBootstrap))
	s.mux.HandleFunc("PUT /api/v1/device/pet", s.requireDeviceOrAdmin(s.handleDevicePet))
	s.mux.HandleFunc("GET /api/v1/ws/device", s.requireDeviceOrAdmin(s.handleDeviceWS))
	s.mux.HandleFunc("GET /api/v1/ws/voice", s.handleVoiceSession)
	s.mux.HandleFunc("GET /api/v1/todos", s.requireDeviceOrAdmin(s.handleListTodos))
	s.mux.HandleFunc("POST /api/v1/todos", s.requireAdmin(s.handleCreateTodo))
	s.mux.HandleFunc("POST /api/v1/todos/batch", s.requireAdmin(s.handleCreateTodoBatch))
	s.mux.HandleFunc("GET /api/v1/admin/todo-completions", s.requireAdmin(s.handleTodoCompletions))
	s.mux.HandleFunc("PATCH /api/v1/todos/{id}", s.requireDeviceOrAdmin(s.handleUpdateTodo))
	s.mux.HandleFunc("POST /api/v1/todos/{id}/complete", s.requireDeviceOrAdmin(s.handleSyncTodoCompletion))
	s.mux.HandleFunc("DELETE /api/v1/todos/{id}", s.requireAdmin(s.handleDeleteTodo))
	s.mux.HandleFunc("POST /api/v1/todos/apply-template", s.requireAdmin(s.handleApplyTemplate))

	s.mux.HandleFunc("POST /api/v1/chat/ask", s.requireDeviceOrAdmin(s.handleChatAsk))
	s.mux.HandleFunc("POST /api/v1/voice/ask", s.requireDeviceOrAdmin(s.handleVoiceAsk))
	s.mux.HandleFunc("GET /api/v1/tts", s.requireDeviceOrAdmin(s.handleTTS))
	s.mux.HandleFunc("GET /api/v1/tts/voices", s.requireDeviceOrAdmin(s.handleTTSVoices))

	s.mux.HandleFunc("GET /api/v1/english/words", s.requireDeviceOrAdmin(s.handleEnglishWords))
	s.mux.HandleFunc("POST /api/v1/english/shadowing", s.requireDeviceOrAdmin(s.handleEnglishShadowing))
	s.mux.HandleFunc("GET /api/v1/curriculum/chinese", s.requireDeviceOrAdmin(s.handleChineseCurriculum))
	s.mux.HandleFunc("GET /api/v1/chinese/dictation", s.requireDeviceOrAdmin(s.handleChineseDictation))
	s.mux.HandleFunc("GET /api/v1/math/quiz", s.requireDeviceOrAdmin(s.handleMathQuiz))
	s.mux.HandleFunc("POST /api/v1/math/generate", s.requireDeviceOrAdmin(s.handleGenerateMathQuiz))
	s.mux.HandleFunc("POST /api/v1/math/mistake", s.requireDeviceOrAdmin(s.handleAddMistake))

	s.mux.HandleFunc("GET /api/v1/music/playlists", s.requireDeviceOrAdmin(s.handleListPlaylists))
	s.mux.HandleFunc("GET /api/v1/music/stream/{playlist}/{filename}", s.requireDeviceOrAdmin(s.handleStreamMusic))

	// OTA wireless update & Star Jar / Rewards
	s.mux.HandleFunc("GET /api/v1/ota/latest", s.requireDeviceOrAdmin(s.handleOtaLatest))
	s.mux.HandleFunc("GET /api/v1/ota/download", s.requireDeviceOrAdmin(s.handleOtaDownload))
	s.mux.HandleFunc("POST /api/v1/ota/status", s.requireDeviceOrAdmin(s.handleDeviceOTAStatus))
	s.mux.HandleFunc("POST /api/v1/admin/ota/upload", s.requireAdmin(s.handleAdminOtaUpload))
	s.mux.HandleFunc("GET /api/v1/admin/ota/releases", s.requireAdmin(s.handleAdminOtaReleases))
	s.mux.HandleFunc("POST /api/v1/admin/ota/promote", s.requireAdmin(s.handleAdminOtaPromote))

	s.mux.HandleFunc("GET /api/v1/stars", s.requireDeviceOrAdmin(s.handleGetStars))
	s.mux.HandleFunc("POST /api/v1/admin/stars/adjust", s.requireAdmin(s.handleAdminAdjustStars))
	s.mux.HandleFunc("POST /api/v1/admin/rewards", s.requireAdmin(s.handleCreateReward))
	s.mux.HandleFunc("DELETE /api/v1/admin/rewards/{id}", s.requireAdmin(s.handleDeleteReward))
	s.mux.HandleFunc("POST /api/v1/admin/rewards/{id}/redeem", s.requireAdmin(s.handleRedeemReward))
	s.mux.HandleFunc("POST /api/v1/admin/ai/parse-homework", s.requireAdmin(s.handleAdminParseHomework))

	// v1.3: Poems recitation, Mistakes review, Parent real-time messages
	s.mux.HandleFunc("GET /api/v1/poems", s.requireDeviceOrAdmin(s.handleListPoems))
	s.mux.HandleFunc("POST /api/v1/poems/check", s.requireDeviceOrAdmin(s.handleCheckPoem))
	s.mux.HandleFunc("POST /api/v1/admin/poems", s.requireAdmin(s.handleCreatePoem))
	s.mux.HandleFunc("DELETE /api/v1/admin/poems/{id}", s.requireAdmin(s.handleDeletePoem))

	s.mux.HandleFunc("GET /api/v1/mistakes", s.requireDeviceOrAdmin(s.handleListUnreviewedMistakes))
	s.mux.HandleFunc("GET /api/v1/review/task/{id}", s.requireDeviceOrAdmin(s.handleReviewTask))
	s.mux.HandleFunc("GET /api/v1/admin/review/plans", s.requireAdmin(s.handleAdminListReviewPlans))
	s.mux.HandleFunc("PATCH /api/v1/admin/review/plans/{id}", s.requireAdmin(s.handleAdminUpdateReviewPlan))
	s.mux.HandleFunc("POST /api/v1/mistakes/{id}/resolve", s.requireDeviceOrAdmin(s.handleResolveMistake))
	s.mux.HandleFunc("POST /api/v1/mistakes/{id}/review", s.requireDeviceOrAdmin(s.handleReviewMistake))
	s.mux.HandleFunc("POST /api/v1/english/check-read", s.requireDeviceOrAdmin(s.handleCheckEnglishRead))
	s.mux.HandleFunc("GET /api/v1/schedules", s.requireDeviceOrAdmin(s.handleListSchedules))
	s.mux.HandleFunc("POST /api/v1/admin/schedules", s.requireAdmin(s.handleCreateSchedule))
	s.mux.HandleFunc("PUT /api/v1/admin/schedules/{id}", s.requireAdmin(s.handleUpdateSchedule))
	s.mux.HandleFunc("DELETE /api/v1/admin/schedules/{id}", s.requireAdmin(s.handleDeleteSchedule))

	s.mux.HandleFunc("GET /api/v1/admin/messages", s.requireAdmin(s.handleListParentMessages))
	s.mux.HandleFunc("POST /api/v1/admin/messages", s.requireAdmin(s.handleAdminSendMessage))
	s.mux.HandleFunc("POST /api/v1/messages/reply", s.requireDeviceOrAdmin(s.handleDeviceReplyMessage))

	// v1.4: Storytelling & AI Story Generator
	s.mux.HandleFunc("GET /api/v1/stories", s.requireDeviceOrAdmin(s.handleListStories))
	s.mux.HandleFunc("POST /api/v1/stories/generate", s.requireDeviceOrAdmin(s.handleGenerateStory))
	s.mux.HandleFunc("POST /api/v1/admin/stories", s.requireAdmin(s.handleCreateStory))
	s.mux.HandleFunc("DELETE /api/v1/admin/stories/{id}", s.requireAdmin(s.handleDeleteStory))
	s.mux.HandleFunc("POST /api/v1/admin/stories/{id}/play", s.requireAdmin(s.handleAdminPlayStoryOnDevice))

	// Admin management endpoints
	s.mux.HandleFunc("GET /api/v1/admin/overview", s.requireAdmin(s.handleAdminOverview))
	s.mux.HandleFunc("GET /api/v1/admin/devices", s.requireAdmin(s.handleAdminListDevices))
	s.mux.HandleFunc("PATCH /api/v1/admin/devices/{id}", s.requireAdmin(s.handleAdminRenameDevice))
	s.mux.HandleFunc("DELETE /api/v1/admin/devices/{id}", s.requireAdmin(s.handleAdminDeleteDevice))
	s.mux.HandleFunc("POST /api/v1/admin/devices/{id}/ping", s.requireAdmin(s.handleAdminPingDevice))
	s.mux.HandleFunc("POST /api/v1/admin/devices/{id}/control", s.requireAdmin(s.handleAdminControlDevice))
	s.mux.HandleFunc("PATCH /api/v1/admin/devices/{id}/profile", s.requireAdmin(s.handleAdminBindDeviceProfile))
	s.mux.HandleFunc("PATCH /api/v1/admin/devices/{id}/ota-channel", s.requireAdmin(s.handleAdminDeviceOTAChannel))
	s.mux.HandleFunc("GET /api/v1/admin/devices/{id}/diagnostics", s.requireAdmin(s.handleAdminDeviceDiagnostics))
	s.mux.HandleFunc("GET /api/v1/admin/profiles", s.requireAdmin(s.handleAdminListProfiles))
	s.mux.HandleFunc("POST /api/v1/admin/profiles", s.requireAdmin(s.handleAdminCreateProfile))
	s.mux.HandleFunc("PUT /api/v1/admin/profiles/{id}", s.requireAdmin(s.handleAdminUpdateProfile))
	s.mux.HandleFunc("DELETE /api/v1/admin/profiles/{id}", s.requireAdmin(s.handleAdminDeleteProfile))
	s.mux.HandleFunc("POST /api/v1/device/diagnostics", s.requireDeviceOrAdmin(s.handleDeviceUploadDiagnostics))
	s.mux.HandleFunc("GET /api/v1/admin/report/daily", s.requireAdmin(s.handleAdminDailyReport))
	s.mux.HandleFunc("GET /api/v1/admin/report/weekly", s.requireAdmin(s.handleAdminWeeklyReport))
	s.mux.HandleFunc("POST /api/v1/admin/report/test", s.requireAdmin(s.handleAdminTestReportWebhook))
	s.mux.HandleFunc("POST /api/v1/admin/ai/parse-homework-image", s.requireAdmin(s.handleAdminParseHomeworkImage))
	s.mux.HandleFunc("GET /api/v1/admin/settings", s.requireAdmin(s.handleGetSettings))
	s.mux.HandleFunc("PUT /api/v1/admin/settings", s.requireAdmin(s.handlePutSettings))
	s.mux.HandleFunc("GET /api/v1/admin/certificate", s.requireAdmin(s.handleAdminCertificate))
	s.mux.HandleFunc("POST /api/v1/admin/certificate/renew", s.requireAdmin(s.handleAdminCertificateRenew))
	s.mux.HandleFunc("GET /api/v1/admin/voice", s.requireAdmin(s.handleVoiceSettings))
	s.mux.HandleFunc("GET /api/v1/admin/voice/usage", s.requireAdmin(s.handleVoiceUsage))
	s.mux.HandleFunc("PUT /api/v1/admin/voice/default", s.requireAdmin(s.handleSetVoiceDefault))
	s.mux.HandleFunc("PUT /api/v1/admin/voice/providers/{provider}", s.requireAdmin(s.handleSaveVoiceProvider))
	s.mux.HandleFunc("GET /api/v1/admin/ws/voice", s.requireAdmin(s.handleBrowserVoiceSession))

	// Bot / Octop / WeChat integration endpoints (Bearer BOT_API_KEY or X-Bot-Token)
	s.mux.HandleFunc("GET /api/v1/bot/manifest", s.requireBotOrAdmin(s.handleBotManifest))
	s.mux.HandleFunc("GET /api/v1/bot/install.sh", s.requireBotOrAdmin(s.handleBotInstallScript))
	s.mux.HandleFunc("GET /api/v1/bot/devices", s.requireBotOrAdmin(s.handleBotListDevices))
	s.mux.HandleFunc("GET /api/v1/bot/profiles", s.requireBotOrAdmin(s.handleBotListProfiles))
	s.mux.HandleFunc("POST /api/v1/bot/device-control", s.requireBotOrAdmin(s.handleBotControlDevice))
	s.mux.HandleFunc("GET /api/v1/bot/summary", s.requireBotOrAdmin(s.handleBotSummary))
	s.mux.HandleFunc("GET /api/v1/bot/todos", s.requireBotOrAdmin(s.handleBotListTodos))
	s.mux.HandleFunc("POST /api/v1/bot/todos", s.requireBotOrAdmin(s.handleBotCreateTodos))
	s.mux.HandleFunc("POST /api/v1/bot/message", s.requireBotOrAdmin(s.handleBotSendMessage))
	s.mux.HandleFunc("POST /api/v1/bot/stars", s.requireBotOrAdmin(s.handleBotAdjustStars))
	s.mux.HandleFunc("POST /api/v1/bot/story", s.requireBotOrAdmin(s.handleBotPlayStory))
	s.mux.HandleFunc("POST /api/v1/bot/command", s.requireBotOrAdmin(s.handleBotCommand))
	s.mux.HandleFunc("GET /api/v1/admin/wordlists", s.requireAdmin(s.handleListWordLists))
	s.mux.HandleFunc("POST /api/v1/admin/wordlists", s.requireAdmin(s.handleCreateWordList))
	s.mux.HandleFunc("PUT /api/v1/admin/wordlists/{id}", s.requireAdmin(s.handleUpdateWordList))
	s.mux.HandleFunc("DELETE /api/v1/admin/wordlists/{id}", s.requireAdmin(s.handleDeleteWordList))
	s.mux.HandleFunc("GET /api/v1/admin/templates", s.requireAdmin(s.handleListTemplates))
	s.mux.HandleFunc("POST /api/v1/admin/templates", s.requireAdmin(s.handleCreateTemplate))
	s.mux.HandleFunc("PUT /api/v1/admin/templates/{id}", s.requireAdmin(s.handleUpdateTemplate))
	s.mux.HandleFunc("DELETE /api/v1/admin/templates/{id}", s.requireAdmin(s.handleDeleteTemplate))
	s.mux.HandleFunc("POST /api/v1/admin/music/upload", s.requireAdmin(s.handleUploadMusic))
	s.mux.HandleFunc("DELETE /api/v1/admin/music/{playlist}/{filename}", s.requireAdmin(s.handleDeleteMusic))

	// The parent console is published independently of the backend binary.
	if s.cfg.WebDir != "" {
		files := http.StripPrefix("/admin/", http.FileServerFS(os.DirFS(s.cfg.WebDir)))
		s.mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		})
	}
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/admin/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
	s.mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
}

// --- Auth Helpers ---

func (s *Server) isDeviceAuthed(r *http.Request) bool {
	if s.cfg.DeviceToken == "" {
		return false
	}
	tok := r.Header.Get("X-Device-Token")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	return tok == s.cfg.DeviceToken
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAdminAuthed(r) {
			writeError(w, http.StatusUnauthorized, "需要家长密码登录")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireDeviceOrAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.isAdminAuthed(r) || s.isDeviceAuthed(r) {
			next(w, r)
			return
		}
		writeError(w, http.StatusUnauthorized, "未授权设备访问")
	}
}

// --- Settings Resolution (DB overrides env fallback) ---

func (s *Server) effectiveLLMOptions() llm.Options {
	return s.llmOptionsForPurpose("chat")
}

func (s *Server) llmOptionsForPurpose(purpose string) llm.Options {
	s.llmMu.RLock()
	defer s.llmMu.RUnlock()
	p, err := s.activeLLMProfile()
	if err != nil {
		// Never route an unavailable selected profile to another provider.
		return llm.Options{Purpose: purpose}
	}
	return s.profileLLMOptions(p, purpose)
}

func (s *Server) effectiveASROptions() asr.Options {
	settings, _ := s.store.GetAllSettings()
	return s.asrOptionsForSettings(settings)
}

func (s *Server) asrOptionsForSettings(settings map[string]string) asr.Options {
	get := func(key, fallback string) string {
		if value := settings[key]; value != "" {
			return value
		}
		return fallback
	}
	realtimeURL, saved := settings["asr_realtime_url"]
	if !saved {
		realtimeURL = s.cfg.ASRRealtimeURL
	}
	return asr.Options{
		BaseURL:        get("asr_base_url", s.cfg.ASRBaseURL),
		APIKey:         get("asr_api_key", s.cfg.ASRAPIKey),
		Model:          get("asr_model", s.cfg.ASRModel),
		RealtimeURL:    strings.TrimSpace(realtimeURL),
		RealtimeAPIKey: get("asr_realtime_api_key", s.cfg.ASRRealtimeKey),
	}
}

func (s *Server) ttsURL(text, lang string) string {
	return fmt.Sprintf("/api/v1/tts?lang=%s&text=%s", url.QueryEscape(lang), url.QueryEscape(text))
}

// --- Handlers ---

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	deviceID := s.recordDeviceFromRequest(r, false)
	settings, _ := s.store.GetAllSettings()
	today := time.Now().Format("2006-01-02")
	cp := s.resolveChildProfile(r)
	p := s.currentProfile()
	petKind := settings["pet_kind"]
	if cp.ID > 1 {
		p = cp.CurriculumProfile()
		if cp.PetKind != "" {
			petKind = cp.PetKind
		}
	}
	if err := s.ensureReviewTask(cp.ID, p, today); err != nil {
		writeError(w, 500, "生成今日复习任务失败")
		return
	}
	todos, _ := s.store.ListTodosForChild(cp.ID, today)
	grade := p.LegacyLevel()
	playlists, _ := s.music.ListPlaylists()

	doneCount := 0
	for _, t := range todos {
		if t.Status == "done" {
			doneCount++
		}
	}

	stars, _ := s.store.GetStarSummaryForChild(cp.ID)
	otaCode := 0
	otaName := ""
	if om := s.otaMetaForDevice(deviceID); om != nil {
		otaCode = om.VersionCode
		otaName = om.VersionName
	}

	writeJSON(w, 200, map[string]any{
		"date":                today,
		"server_time":         time.Now().Format("15:04"),
		"server_time_iso":     time.Now().Format(time.RFC3339),
		"profile_id":          cp.ID,
		"profile_name":        cp.Name,
		"grade_level":         grade,
		"grade_label":         p.Label(),
		"school_grade":        p.SchoolGrade,
		"semester":            p.Semester,
		"wake_word":           settings["wake_word"],
		"wake_word_pinyin":    settings["wake_word_pinyin"],
		"wake_word_enabled":   settings["wake_word_enabled"] == "true",
		"music_require_todos": settings["music_require_todos"] == "true",
		"deepseek_ready":      s.effectiveLLMOptions().APIKey != "",
		"llm_ready":           s.effectiveLLMOptions().APIKey != "",
		"llm_model":           s.effectiveLLMOptions().Model,
		"llm_name":            s.activeLLMName(),
		"asr_ready":           s.effectiveASROptions().BaseURL != "",
		"todos":               todos,
		"todo_total":          len(todos),
		"todo_done":           doneCount,
		"music_playlists":     len(playlists),
		"stars_total":         stars.TotalStars,
		"streak_days":         stars.StreakDays,
		"ota_version_code":    otaCode,
		"ota_version_name":    otaName,
		"unreviewed_mistakes": s.store.CountUnreviewedMistakesForChild(cp.ID, p),
		"night_mode_enabled":  settings["night_mode_enabled"] != "false",
		"night_mode_start":    settings["night_mode_start"],
		"night_mode_end":      settings["night_mode_end"],
		"eye_care_minutes":    settings["eye_care_minutes"],
		"pet_idle_seconds":    settings["pet_idle_seconds"],
		"pet_kind":            petKind,
		"schedules":           func() []store.StudySchedule { sc, _ := s.store.ListSchedules(); return sc }(),
	})
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func (s *Server) handleDeviceWS(w http.ResponseWriter, r *http.Request) {
	deviceID := s.recordDeviceFromRequest(r, true)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.hub.AddDevice(conn, deviceID)
	defer s.hub.Remove(conn)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) handleListTodos(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	pid := s.resolveRequestChildProfileID(r)
	cp := s.resolveChildProfile(r)
	p := s.currentProfile()
	if cp.ID > 1 {
		p = cp.CurriculumProfile()
	}
	if err := s.ensureReviewTask(pid, p, date); err != nil {
		writeError(w, 500, "生成今日复习任务失败")
		return
	}
	todos, err := s.store.ListTodosForChild(pid, date)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"date": date, "profile_id": pid, "items": todos})
}

func (s *Server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var t store.Todo
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		writeError(w, 400, "作业标题不能为空")
		return
	}
	if err := s.validateTextbookTodo(t); err != nil {
		writeError(w, 400, "教材听写任务应绑定当前已发布课程及对应词表")
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	created, err := s.store.CreateTodoForChild(pid, t)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	ev := DeviceEvent{Type: "todo_created", Data: created}
	if created.AnnounceTTS && s.store.GetSetting("announce_new_todo") != "false" {
		msg := "家长发来一项新作业：" + created.Title
		ev.Message = msg
		ev.TTSURL = s.ttsURL(msg, "zh")
	}
	s.hub.Broadcast(ev)
	writeJSON(w, 201, created)
}

func (s *Server) handleUpdateTodo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	var patch map[string]any
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	updated, err := s.store.UpdateTodo(id, patch)
	if err != nil {
		writeError(w, 404, err.Error())
		return
	}
	starsEarned := 0
	if updated.Status == "done" {
		starsEarned = s.awardStarsForTodoCompletion(updated)
	}
	s.hub.Broadcast(DeviceEvent{Type: "todo_updated", Data: updated})
	writeJSON(w, 200, map[string]any{
		"id":           updated.ID,
		"status":       updated.Status,
		"completed_at": updated.CompletedAt,
		"stars_earned": starsEarned,
		"todo":         updated,
	})
}

func (s *Server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteTodo(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "todo_deleted", Data: map[string]int64{"id": id}})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleApplyTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TemplateID int64  `json:"template_id"`
		Date       string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if req.Date == "" {
		req.Date = time.Now().Format("2006-01-02")
	}
	template, err := s.store.GetTemplate(req.TemplateID)
	if err != nil {
		writeError(w, 404, "模板不存在，请刷新列表")
		return
	}
	if err = s.validateTemplateTextbookBindings(template.Items); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	pid := s.resolveRequestChildProfileID(r)
	items, err := s.store.ApplyTemplateForChild(pid, req.TemplateID, req.Date)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "todo_created", Message: "今日学习任务清单已更新", Data: items})
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleChatAsk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text        string `json:"text"`
		Subject     string `json:"subject"`
		GradeLevel  string `json:"grade_level"`
		SchoolGrade *int   `json:"school_grade"`
		Semester    string `json:"semester"`
		Lang        string `json:"lang"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" {
		writeError(w, 400, "问题不能为空")
		return
	}
	year := ""
	if req.SchoolGrade != nil {
		year = strconv.Itoa(*req.SchoolGrade)
	}
	p, err := s.requestProfile(req.GradeLevel, year, req.Semester)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	req.GradeLevel = p.LegacyLevel()
	if req.Subject == "" {
		req.Subject = "general"
	}
	if req.Lang == "" {
		req.Lang = "zh"
	}

	opts := s.llmOptionsForPurpose("chat")
	memoryKey := llmConversationKey(p.Key(), opts)
	ans, dataSource, err := s.answerLearningChat(r.Context(), opts, p, req.Subject, s.memory.SnapshotForProfile(memoryKey), req.Text)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	if llmConversationKey(p.Key(), s.effectiveLLMOptions()) == memoryKey {
		s.memory.AppendForProfile(memoryKey, req.Text, ans)
	}
	_ = s.store.AddChatLog(store.ChatLog{
		GradeLevel:    req.GradeLevel,
		Subject:       req.Subject,
		UserText:      req.Text,
		AssistantText: ans,
	})
	response := map[string]any{
		"answer_text": ans,
		"audio_url":   s.ttsURL(ans, req.Lang),
		"follow_up":   true,
		"source":      "model",
	}
	if dataSource != "" {
		response["data_source"] = dataSource
	}
	writeJSON(w, 200, response)
}

func (s *Server) handleVoiceAsk(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, 400, "音频表单解析失败")
		return
	}
	p, err := s.requestProfile(r.FormValue("grade_level"), r.FormValue("school_grade"), r.FormValue("semester"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		writeError(w, 400, "缺少 audio 字段")
		return
	}
	defer file.Close()
	audioBytes, err := io.ReadAll(io.LimitReader(file, 10<<20))
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}

	transcript, err := s.asr.Transcribe(r.Context(), s.effectiveASROptions(), header.Filename, audioBytes)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	if transcript == "" {
		writeError(w, 400, "没有听清楚，请再说一遍")
		return
	}

	grade := p.LegacyLevel()
	subject := r.FormValue("subject")
	if subject == "" {
		subject = "general"
	}

	// 1. Check direct voice commands before calling the selected model
	if cmd, spoken := s.detectVoiceCommand(transcript); cmd != nil {
		_ = s.store.AddChatLog(store.ChatLog{
			GradeLevel:    grade,
			Subject:       "command:" + cmd.Action,
			UserText:      transcript,
			AssistantText: spoken,
		})
		writeJSON(w, 200, map[string]any{
			"transcript":  transcript,
			"answer_text": spoken,
			"audio_url":   s.ttsURL(spoken, "zh"),
			"command":     cmd,
			"follow_up":   false,
		})
		return
	}

	// 2. Normal multi-turn Q&A with the selected model
	opts := s.llmOptionsForPurpose("voice_chat")
	memoryKey := llmConversationKey(p.Key(), opts)
	ans, dataSource, err := s.answerLearningChat(r.Context(), opts, p, subject, s.memory.SnapshotForProfile(memoryKey), transcript)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	if llmConversationKey(p.Key(), s.effectiveLLMOptions()) == memoryKey {
		s.memory.AppendForProfile(memoryKey, transcript, ans)
	}
	_ = s.store.AddChatLog(store.ChatLog{
		GradeLevel:    grade,
		Subject:       subject,
		UserText:      transcript,
		AssistantText: ans,
	})
	response := map[string]any{
		"transcript":  transcript,
		"answer_text": ans,
		"audio_url":   s.ttsURL(ans, "zh"),
		"follow_up":   true,
		"source":      "model",
	}
	if dataSource != "" {
		response["data_source"] = dataSource
	}
	writeJSON(w, 200, response)
}

func (s *Server) handleTTSVoices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"zh": tts.ZhVoices(),
		"en": tts.EnVoices(),
	})
}

func (s *Server) handleTTS(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" {
		writeError(w, 400, "missing text")
		return
	}
	lang := r.URL.Query().Get("lang")
	scene := strings.TrimSpace(r.URL.Query().Get("scene"))
	voice := s.store.GetSetting("tts_voice_zh")
	if lang == "en" {
		voice = s.store.GetSetting("tts_voice_en")
	} else if scene == "story" {
		if storyVoice := strings.TrimSpace(s.store.GetSetting("tts_voice_story")); storyVoice != "" && tts.IsValidVoiceID(storyVoice) {
			voice = storyVoice
		}
	}
	if customVoice := strings.TrimSpace(r.URL.Query().Get("voice")); customVoice != "" {
		if !tts.IsValidVoiceID(customVoice) {
			writeError(w, 400, "请选择有效的朗读音色")
			return
		}
		voice = customVoice
	}
	if pet := r.URL.Query().Get("pet"); pet != "" {
		petVoice, ok := s.configuredPetTTSVoice(pet)
		if !ok {
			writeError(w, 400, "请选择有效的学习伙伴")
			return
		}
		// English lessons retain their configured English voice.
		if lang != "en" {
			voice = petVoice
		}
	}
	rate := strings.TrimSpace(r.URL.Query().Get("rate"))
	if rate != "" && !tts.IsValidRate(rate) {
		writeError(w, 400, "请选择有效的朗读语速")
		return
	}
	if rate == "" {
		rate = strings.TrimSpace(s.store.GetSetting("tts_rate"))
		if scene == "story" && (rate == "" || rate == "+0%") {
			rate = "-6%"
		}
	}
	if s.tts == nil {
		writeError(w, 503, "朗读服务暂不可用")
		return
	}
	synthesize, contentType := s.tts.Synthesize, "audio/mpeg"
	if r.URL.Query().Get("format") == "wav" {
		synthesize, contentType = s.tts.SynthesizeWAV, "audio/wav"
	}
	audioPath, err := synthesize(r.Context(), text, voice, rate)
	if err != nil {
		writeError(w, 502, "TTS 合成失败: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	// The same URL can select a different configured voice/rate later. Revalidate
	// the representation while retaining the synthesis disk cache and HTTP 304s.
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", `"`+filepath.Base(audioPath)+`"`)
	http.ServeFile(w, r, audioPath)
}

func (s *Server) configuredPetTTSVoice(pet string) (string, bool) {
	voice, ok := petTTSVoice(pet)
	if ok {
		if override := strings.TrimSpace(s.store.GetSetting("tts_voice_pet_" + pet)); tts.IsValidVoiceID(override) {
			voice = override
		}
	}
	return voice, ok
}

func (s *Server) handleEnglishWords(w http.ResponseWriter, r *http.Request) {
	s.serveSubjectWordList(w, r, "english")
}

func (s *Server) handleChineseDictation(w http.ResponseWriter, r *http.Request) {
	s.serveSubjectWordList(w, r, "chinese")
}

func (s *Server) handleEnglishShadowing(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, 400, "表单解析失败")
		return
	}
	p, err := s.requestProfile(r.FormValue("grade_level"), r.FormValue("school_grade"), r.FormValue("semester"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	target := strings.TrimSpace(r.FormValue("target"))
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
	prompt := fmt.Sprintf("小朋友正在跟读英语「%s」，语音识别结果是「%s」。请用温和鼓励的中文给出简短评价和一句发音小贴士（不超过50字）。", target, spoken)
	feedback, err := s.llm.AskForProfile(r.Context(), s.llmOptionsForPurpose("english_shadowing"), p, "english", prompt)
	if err != nil {
		feedback = fmt.Sprintf("我听到你读的是：%s，继续加油再读一遍吧！", spoken)
	}
	writeJSON(w, 200, map[string]any{
		"spoken":    spoken,
		"feedback":  feedback,
		"audio_url": s.ttsURL(feedback, "zh"),
	})
}

func (s *Server) handleAddMistake(w http.ResponseWriter, r *http.Request) {
	var req struct {
		store.Mistake
		SchoolGrade *int `json:"school_grade"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	m := req.Mistake
	year := ""
	if req.SchoolGrade != nil {
		year = strconv.Itoa(*req.SchoolGrade)
	}
	p, err := s.requestProfile(m.GradeLevel, year, m.Semester)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	m.GradeLevel = p.LegacyLevel()
	m.SchoolGrade = p.SchoolGrade
	m.Semester = p.Semester
	if m.Subject == "" {
		m.Subject = "math"
	}
	if m.GradeLevel == "" {
		m.GradeLevel = s.store.GetSetting("grade_level")
	}
	pid := s.resolveRequestChildProfileID(r)
	created, err := s.store.AddMistakeForChild(pid, m)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, created)
}

// --- Music ---

func (s *Server) handleListPlaylists(w http.ResponseWriter, r *http.Request) {
	playlists, err := s.music.ListPlaylists()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"playlists": playlists})
}

func (s *Server) handleStreamMusic(w http.ResponseWriter, r *http.Request) {
	playlist := r.PathValue("playlist")
	filename := r.PathValue("filename")
	full, err := s.music.ResolveTrackPath(playlist, filename)
	if err != nil {
		writeError(w, 404, "音频不存在")
		return
	}
	http.ServeFile(w, r, full)
}

func (s *Server) handleUploadMusic(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeError(w, 400, "上传大小超限或格式错误")
		return
	}
	playlist := r.FormValue("playlist")
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "请选择音频文件")
		return
	}
	defer file.Close()
	track, err := s.music.SaveTrack(playlist, header.Filename, file)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "music_updated", Data: track})
	writeJSON(w, 201, track)
}

func (s *Server) handleDeleteMusic(w http.ResponseWriter, r *http.Request) {
	playlist := r.PathValue("playlist")
	filename := r.PathValue("filename")
	if err := s.music.DeleteTrack(playlist, filename); err != nil {
		writeError(w, 404, err.Error())
		return
	}
	s.hub.Broadcast(DeviceEvent{Type: "music_updated"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

// --- Admin ---

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	today := time.Now().Format("2006-01-02")
	cp := s.resolveChildProfile(r)
	p := s.currentProfile()
	if cp.ID > 1 {
		p = cp.CurriculumProfile()
	}
	todos, _ := s.store.ListTodosForChild(cp.ID, today)
	mistakes, _ := s.store.ListUnreviewedMistakesForChild(cp.ID, p, 30)
	chats, _ := s.store.ListChatLogs(20)
	playlists, _ := s.music.ListPlaylists()
	trackCount := 0
	for _, p := range playlists {
		trackCount += len(p.Tracks)
	}
	done := 0
	for _, t := range todos {
		if t.Status == "done" {
			done++
		}
	}
	devices := s.listDeviceStatuses()
	writeJSON(w, 200, map[string]any{
		"date":           today,
		"devices_online": s.hub.Count(),
		"devices":        devices,
		"todo_total":     len(todos),
		"todo_done":      done,
		"track_count":    trackCount,
		"deepseek_ready": s.effectiveLLMOptions().APIKey != "",
		"llm_ready":      s.effectiveLLMOptions().APIKey != "",
		"llm_model":      s.effectiveLLMOptions().Model,
		"llm_name":       s.activeLLMName(),
		"mistakes":       mistakes,
		"chat_logs":      chats,
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.GetAllSettings()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	// Mask key presence while letting parent update it cleanly
	effLLM := s.legacyLLMProfile()
	all["deepseek_api_key_set"] = strconv.FormatBool(effLLM.APIKey != "")
	if effLLM.APIKey != "" {
		all["deepseek_api_key_masked"] = "已配置"
	}
	all["deepseek_api_key"] = ""
	asrOpts := s.asrOptionsForSettings(all)
	all["asr_api_key_set"] = strconv.FormatBool(asrOpts.APIKey != "")
	all["asr_api_key"] = ""
	all["asr_realtime_url"] = asrOpts.RealtimeURL
	all["asr_realtime_api_key_set"] = strconv.FormatBool(asrOpts.RealtimeAPIKey != "")
	delete(all, "asr_realtime_api_key")
	botKey := s.configuredBotToken()
	all["bot_api_key_set"] = strconv.FormatBool(botKey != "")
	if botKey != "" {
		all["bot_api_key_masked"] = "已配置"
	}
	all["bot_api_key"] = ""
	for key := range all {
		if strings.HasPrefix(key, "voice_") {
			delete(all, key)
		}
	}
	writeJSON(w, 200, all)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	allowed := map[string]bool{
		"grade_level": true, "grade_label": true, "school_grade": true, "semester": true,
		"wake_word": true, "wake_word_pinyin": true, "wake_word_enabled": true,
		"deepseek_api_key": true, "deepseek_base_url": true, "deepseek_model": true,
		"tts_voice_zh": true, "tts_voice_en": true, "tts_voice_story": true,
		"tts_voice_pet_cat": true, "tts_voice_pet_dog": true, "tts_voice_pet_bunny": true,
		"tts_rate":     true,
		"asr_base_url": true, "asr_api_key": true, "asr_model": true,
		"asr_realtime_url": true, "asr_realtime_api_key": true,
		"announce_new_todo": true, "music_require_todos": true,
		"night_mode_enabled": true, "night_mode_start": true, "night_mode_end": true, "eye_care_minutes": true,
		"pet_idle_seconds": true, "pet_kind": true,
		"report_webhook_url": true, "report_push_enabled": true, "report_push_time": true, "report_realtime_events": true,
		"bot_api_key": true,
	}
	toSave := make(map[string]string)
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		if (k == "deepseek_api_key" || k == "asr_api_key" || k == "asr_realtime_api_key" || k == "bot_api_key") && strings.TrimSpace(v) == "" {
			continue // keep existing secret when left blank
		}
		toSave[k] = strings.TrimSpace(v)
	}
	if key, ok := toSave["bot_api_key"]; ok && key == s.cfg.DeviceToken {
		writeError(w, 400, "请为微信机器人设置与设备令牌不同的独立令牌")
		return
	}
	if realtimeURL, ok := toSave["asr_realtime_url"]; ok && realtimeURL != "" {
		if !asr.ValidRealtimeURL(realtimeURL) {
			writeError(w, 400, "请输入有效的实时语音识别 WSS 地址，密钥请填在单独的输入框")
			return
		}
		old := s.effectiveASROptions()
		next, _ := url.Parse(realtimeURL)
		prior, _ := url.Parse(old.RealtimeURL)
		sameOrigin := prior != nil && strings.EqualFold(prior.Scheme, next.Scheme) && strings.EqualFold(prior.Host, next.Host)
		if toSave["asr_realtime_api_key"] == "" && (!sameOrigin || old.RealtimeAPIKey == "") {
			writeError(w, 400, "请填写实时语音识别接口的 API Key")
			return
		}
	}
	if changedURL, ok := toSave["deepseek_base_url"]; ok {
		old := s.legacyLLMProfile()
		if strings.TrimRight(changedURL, "/") != strings.TrimRight(old.BaseURL, "/") && toSave["deepseek_api_key"] == "" {
			writeError(w, 400, "更换模型服务地址后，请重新填写该平台的 API Key")
			return
		}
	}
	if err := s.canonicalSettings(toSave); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	for _, key := range []string{"tts_voice_zh", "tts_voice_en", "tts_voice_story", "tts_voice_pet_cat", "tts_voice_pet_dog", "tts_voice_pet_bunny"} {
		if v, ok := toSave[key]; ok && v != "" && !tts.IsValidVoiceID(v) {
			writeError(w, 400, "请选择有效的朗读音色")
			return
		}
	}
	if v, ok := toSave["tts_rate"]; ok && v != "" && !tts.IsValidRate(v) {
		writeError(w, 400, "请选择有效的朗读语速")
		return
	}
	if err := s.store.SetSettings(toSave); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	s.store.SyncDefaultChildProfileFromSettings()
	if _, changed := toSave["school_grade"]; changed {
		s.memory.Clear()
	}
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleListWordLists(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	phase := q.Get("grade")
	if phase == "" {
		phase = q.Get("grade_level")
	}
	if phase != "" && !validLegacyLevel(phase) {
		writeError(w, 400, "请选择有效年级")
		return
	}
	var lists []store.WordList
	var err error
	if q.Has("school_grade") || q.Has("semester") {
		p, e := s.queryProfile(r)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		all, e := s.store.ListWordLists(q.Get("subject"), p.LegacyLevel())
		err = e
		lists = make([]store.WordList, 0)
		for _, item := range all {
			if item.SchoolGrade == p.SchoolGrade && (item.Semester == "all" || p.Semester == "all" || item.Semester == p.Semester) {
				lists = append(lists, item)
			}
		}
	} else {
		lists, err = s.store.ListWordLists(q.Get("subject"), phase)
	}
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": lists})
}

func (s *Server) handleCreateWordList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		store.WordList
		SchoolGrade *int  `json:"school_grade"`
		IsActive    *bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	wl := req.WordList
	wl.IsActive = true
	if req.IsActive != nil {
		wl.IsActive = *req.IsActive
	}
	if wl.Title == "" || (wl.Subject != "english" && wl.Subject != "chinese") {
		writeError(w, 400, "需要有效的学科 (english/chinese) 和词表名称")
		return
	}
	phase, year, term, err := resourceProfile(wl.GradeLevel, req.SchoolGrade, wl.Semester, s.currentProfile().LegacyLevel())
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	wl.GradeLevel = phase
	wl.SchoolGrade = year
	wl.Semester = term
	created, err := s.store.CreateWordList(wl)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, created)
}

func (s *Server) handleUpdateWordList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "无效的词表 ID")
		return
	}
	var req struct {
		store.WordList
		SchoolGrade *int  `json:"school_grade"`
		IsActive    *bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	wl := req.WordList
	wl.ID = id
	wl.IsActive = true
	if req.IsActive != nil {
		wl.IsActive = *req.IsActive
	}
	if strings.TrimSpace(wl.Title) == "" || (wl.Subject != "english" && wl.Subject != "chinese") {
		writeError(w, 400, "需要有效的学科 (english/chinese) 和词表名称")
		return
	}
	phase, year, term, err := resourceProfile(wl.GradeLevel, req.SchoolGrade, wl.Semester, s.currentProfile().LegacyLevel())
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	wl.GradeLevel = phase
	wl.SchoolGrade = year
	wl.Semester = term
	updated, err := s.store.UpdateWordList(wl)
	if err != nil {
		writeError(w, 404, "词表不存在或更新失败: "+err.Error())
		return
	}
	writeJSON(w, 200, updated)
}

func (s *Server) handleDeleteWordList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteWordList(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListTemplates()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": list})
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	req, raw, ok := s.readValidatedTemplate(w, r)
	if !ok {
		return
	}
	created, err := s.store.CreateTemplate(req.Name, raw)
	if err != nil {
		writeError(w, 500, "模板暂未保存，请稍后重试")
		return
	}
	writeJSON(w, 201, created)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "无效的 ID")
		return
	}
	if err := s.store.DeleteTemplate(id); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
