package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/voice"
)

type voiceProviderSettings struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Model           string `json:"model"`
	Voice           string `json:"voice"`
	HasKey          bool   `json:"has_key"`
	Configured      bool   `json:"configured"`
	TrialConfigured bool   `json:"trial_configured,omitempty"`
	key             string
}

type voiceSettings struct {
	Default   string                  `json:"default_provider"`
	Providers []voiceProviderSettings `json:"providers"`
}

func (s *Server) readVoiceSettings() (voiceSettings, error) {
	all, err := s.store.GetAllSettings()
	if err != nil {
		return voiceSettings{}, err
	}
	get := func(key, fallback string) string {
		if value, set := all[key]; set {
			return value
		}
		return fallback
	}
	cfg := s.cfg
	result := voiceSettings{Default: get("voice_default_provider", strings.TrimSpace(cfg.VoiceProvider))}
	if result.Default == "" {
		result.Default = "cascade"
	}
	asrOpts := s.asrOptionsForSettings(all)
	cascade := s.asr != nil && strings.TrimSpace(asrOpts.BaseURL) != ""
	nativeASR := s.asr != nil && asr.ValidRealtimeURL(asrOpts.RealtimeURL) && strings.TrimSpace(asrOpts.RealtimeAPIKey) != ""
	result.Providers = []voiceProviderSettings{{
		ID: "cascade", Name: "现有 ASR · 模型 · TTS", Configured: cascade, TrialConfigured: nativeASR,
	}}
	for _, p := range []voiceProviderSettings{
		{ID: "openai", Name: "OpenAI Realtime", Model: cfg.VoiceOpenAIModel, Voice: cfg.VoiceOpenAIVoice, key: cfg.VoiceOpenAIKey},
		{ID: "gemini", Name: "Gemini Live", Model: cfg.VoiceGeminiModel, Voice: cfg.VoiceGeminiVoice, key: cfg.VoiceGeminiKey},
		{ID: "moss", Name: "MOSS Live", Model: cfg.VoiceMOSSModel, Voice: cfg.VoiceMOSSVoice, key: cfg.VoiceMOSSKey},
	} {
		prefix := "voice_" + p.ID + "_"
		p.Model = get(prefix+"model", p.Model)
		p.Voice = get(prefix+"name", p.Voice)
		p.key = get(prefix+"api_key", p.key)
		p.HasKey = p.key != ""
		p.Configured = p.HasKey && p.Model != ""
		if p.ID == "openai" {
			p.Configured = p.Configured && p.Voice != ""
		}
		result.Providers = append(result.Providers, p)
	}
	return result, nil
}

func (v voiceSettings) find(id string) (voiceProviderSettings, bool) {
	for _, p := range v.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return voiceProviderSettings{}, false
}

func (s *Server) liveVoiceProvider(id string) (voice.LiveProvider, error) {
	return s.selectVoiceProvider(id, false)
}

func (s *Server) selectVoiceProvider(id string, cascadeStreaming bool) (voice.LiveProvider, error) {
	settings, err := s.readVoiceSettings()
	if err != nil {
		return nil, errors.New("无法读取实时语音配置")
	}
	if id == "" {
		id = settings.Default
	}
	p, ok := settings.find(id)
	if !ok {
		return nil, errors.New("请选择有效的实时语音厂商")
	}
	if !p.Configured && !(id == "cascade" && cascadeStreaming && p.TrialConfigured) {
		if id == "cascade" {
			return nil, errors.New("请在家长设置中配置语音识别")
		}
		return nil, errors.New("请在实时语音页面完成厂商配置")
	}
	switch id {
	case "openai":
		return voice.OpenAI{Key: p.key, Model: p.Model, Voice: p.Voice}, nil
	case "gemini":
		return voice.Gemini{Key: p.key, Model: p.Model, Voice: p.Voice}, nil
	case "moss":
		return voice.MOSS{Key: p.key, Model: p.Model, Voice: p.Voice}, nil
	default:
		return nil, nil // The configured cascade uses the existing ASR/LLM/TTS.
	}
}

func (s *Server) handleVoiceSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.readVoiceSettings()
	if err != nil {
		writeError(w, 500, "无法读取实时语音配置")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, settings)
}

func (s *Server) handleSaveVoiceProvider(w http.ResponseWriter, r *http.Request) {
	settings, err := s.readVoiceSettings()
	if err != nil {
		writeError(w, 500, "无法读取实时语音配置")
		return
	}
	p, ok := settings.find(r.PathValue("provider"))
	if !ok || p.ID == "cascade" {
		writeError(w, 400, "请选择可编辑的实时语音厂商")
		return
	}
	var body struct {
		Model  string `json:"model"`
		Voice  string `json:"voice"`
		APIKey string `json:"api_key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24*1024)).Decode(&body); err != nil {
		writeError(w, 400, "实时语音配置格式错误")
		return
	}
	model, name, key := strings.TrimSpace(body.Model), strings.TrimSpace(body.Voice), strings.TrimSpace(body.APIKey)
	if model == "" || len(model) > 500 || len(name) > 300 || len(key) > 4096 ||
		strings.ContainsAny(model+name+key, "\r\n\x00") || (p.ID == "openai" && name == "") {
		writeError(w, 400, "请检查模型、音色和 API Key")
		return
	}
	prefix := "voice_" + p.ID + "_"
	patch := map[string]string{
		prefix + "model": model,
		prefix + "name":  name,
	}
	if key != "" {
		patch[prefix+"api_key"] = key
	}
	if err := s.store.SetSettings(patch); err != nil {
		writeError(w, 500, "保存实时语音配置失败")
		return
	}
	s.handleVoiceSettings(w, r)
}

func (s *Server) handleSetVoiceDefault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider string `json:"provider"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil || body.Provider == "" {
		writeError(w, 400, "请选择实时语音厂商")
		return
	}
	if _, err := s.liveVoiceProvider(body.Provider); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if err := s.store.SetSettings(map[string]string{"voice_default_provider": body.Provider}); err != nil {
		writeError(w, 500, "设置默认语音厂商失败")
		return
	}
	s.handleVoiceSettings(w, r)
}
