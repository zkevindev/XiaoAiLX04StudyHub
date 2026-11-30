package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
)

type llmPreset struct {
	Provider         string `json:"provider"`
	Name             string `json:"name"`
	BaseURL          string `json:"base_url"`
	Model            string `json:"model"`
	ConsoleURL       string `json:"console_url"`
	BalanceSupported bool   `json:"balance_supported"`
	BalanceNote      string `json:"balance_note"`
}

var llmPresets = []llmPreset{
	{"deepseek", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-flash", "https://platform.deepseek.com/usage", true, "支持查询当前账户余额及赠送余额"},
	{"qwen", "通义千问 · 阿里云百炼", "https://dashscope.aliyuncs.com/compatible-mode/v1", "qwen-plus", "https://bailian.console.aliyun.com/", false, "账户余额和免费额度请前往百炼控制台查看"},
	{"kimi", "Kimi", "https://api.moonshot.cn/v1", "kimi-k2.6", "https://platform.kimi.com/console/account", true, "支持查询国内站账户可用余额、代金券和现金余额"},
	{"zhipu", "智谱 GLM", "https://open.bigmodel.cn/api/paas/v4", "", "https://bigmodel.cn/usercenter/financialoverview", false, "账户余额及套餐额度请前往智谱控制台查看"},
	{"doubao", "豆包 · 火山方舟", "https://ark.cn-beijing.volces.com/api/v3", "doubao-seed-2-1-pro-260915", "https://console.volcengine.com/ark", false, "账户余额及套餐额度请前往火山方舟控制台查看；可填写已开通模型或推理接入点 ID"},
	{"siliconflow", "硅基流动", "https://api.siliconflow.cn/v1", "", "https://cloud.siliconflow.cn/", false, "旧账户查询接口已停用，余额及额度请前往硅基流动控制台查看"},
	{"openai", "OpenAI", "https://api.openai.com/v1", "", "https://platform.openai.com/usage", false, "账户余额与项目额度请前往 OpenAI 控制台查看"},
	{"custom", "自定义兼容接口", "", "", "", false, "按实际服务平台查询账户额度；本系统可记录返回的 Token 用量"},
}

func llmPresetFor(provider string) (llmPreset, bool) {
	for _, p := range llmPresets {
		if p.Provider == provider {
			return p, true
		}
	}
	return llmPreset{}, false
}

func (s *Server) registerLLMRoutes() {
	routes := []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{"GET /api/v1/admin/llm", s.handleLLMIndex},
		{"POST /api/v1/admin/llm/models", s.handleLLMModels},
		{"POST /api/v1/admin/llm/profiles", s.handleLLMCreate},
		{"PUT /api/v1/admin/llm/profiles/{id}", s.handleLLMUpdate},
		{"DELETE /api/v1/admin/llm/profiles/{id}", s.handleLLMDelete},
		{"PUT /api/v1/admin/llm/active", s.handleLLMActive},
		{"PUT /api/v1/admin/llm/profiles/{id}/model", s.handleLLMSelectModel},
		{"POST /api/v1/admin/llm/profiles/{id}/test", s.handleLLMTest},
		{"POST /api/v1/admin/llm/probe", s.handleLLMProbe},
		{"POST /api/v1/admin/llm/profiles/{id}/balance", s.handleLLMBalance},
		{"GET /api/v1/admin/llm/usage", s.handleLLMUsage},
		{"GET /api/v1/admin/llm/logs", s.handleLLMLogs},
		{"GET /api/v1/admin/llm/availability", s.handleLLMAvailability},
		{"POST /api/v1/admin/llm/chat", s.handleLLMChat},
	}
	for _, route := range routes {
		s.mux.HandleFunc(route.pattern, s.requireAdmin(func(w http.ResponseWriter, r *http.Request) {
			if s.llmInitErr != nil {
				writeError(w, 503, "模型配置暂时无法读取，请稍后重试")
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			route.handler(w, r)
		}))
	}
}

func (s *Server) legacyLLMProfile() store.LLMProfile {
	key := s.store.GetSetting("deepseek_api_key")
	if key == "" {
		key = s.cfg.DeepSeekAPIKey
	}
	base := s.store.GetSetting("deepseek_base_url")
	if base == "" {
		base = s.cfg.DeepSeekBaseURL
	}
	if base == "" {
		base = "https://api.deepseek.com/v1"
	}
	model := s.store.GetSetting("deepseek_model")
	if model == "" {
		model = s.cfg.DeepSeekModel
	}
	if model == "" {
		model = "deepseek-chat"
	}
	name := s.store.GetSetting("llm_legacy_profile_name")
	if name == "" {
		name = "原有 DeepSeek 配置"
	}
	return store.LLMProfile{ID: 0, Name: name, Provider: "deepseek", BaseURL: base, Model: model, APIKey: key}
}

func (s *Server) activeLLMProfile() (store.LLMProfile, error) {
	if s.llmInitErr != nil {
		return store.LLMProfile{}, s.llmInitErr
	}
	settings, err := s.store.GetAllSettings()
	if err != nil {
		return store.LLMProfile{}, err
	}
	raw := settings["llm_active_profile_id"]
	if raw == "" || raw == "0" {
		return s.legacyLLMProfile(), nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return store.LLMProfile{}, errors.New("invalid active profile")
	}
	return s.store.GetLLMProfile(id)
}

func (s *Server) activeLLMName() string {
	s.llmMu.RLock()
	defer s.llmMu.RUnlock()
	p, err := s.activeLLMProfile()
	if err != nil {
		return "模型配置暂不可用"
	}
	return p.Name
}

func (s *Server) profileLLMOptions(p store.LLMProfile, purpose string) llm.Options {
	return llm.Options{APIKey: p.APIKey, BaseURL: p.BaseURL, Model: p.Model, ProfileID: p.ID, Provider: p.Provider, Purpose: purpose, OnUsage: func(u llm.Usage) {
		if err := s.store.RecordLLMUsage(u); err != nil {
			log.Printf("LLM usage persistence failed (profile=%d)", p.ID)
		}
	}}
}

func (s *Server) llmProfile(id int64) (store.LLMProfile, error) {
	if id == 0 {
		if _, err := s.store.GetAllSettings(); err != nil {
			return store.LLMProfile{}, err
		}
		return s.legacyLLMProfile(), nil
	}
	return s.store.GetLLMProfile(id)
}

func balanceCapability(p store.LLMProfile) (bool, string, string) {
	preset, _ := llmPresetFor(p.Provider)
	if p.Provider == "custom" && p.BalanceURL != "" {
		return true, "自定义额度接口；按所配字段与单位原样展示，请核对接口语义", ""
	}
	if _, ok := balanceURL(p); ok {
		return true, preset.BalanceNote, preset.ConsoleURL
	}
	note := preset.BalanceNote
	if preset.BalanceSupported {
		note = "此接入地址未提供已验证的余额查询接口，请到实际服务平台控制台查看"
	}
	return false, note, preset.ConsoleURL
}

func safeLLMProfile(p store.LLMProfile) map[string]any {
	supported, note, console := balanceCapability(p)
	masked := ""
	if p.APIKey != "" {
		masked = "已配置"
	}
	return map[string]any{"id": p.ID, "name": p.Name, "provider": p.Provider, "base_url": p.BaseURL, "model": p.Model, "api_key_set": p.APIKey != "", "api_key_masked": masked, "balance_url": p.BalanceURL, "balance_total_path": p.BalanceTotalPath, "balance_used_path": p.BalanceUsedPath, "balance_remaining_path": p.BalanceRemainingPath, "balance_unit": p.BalanceUnit, "created_at": p.CreatedAt, "updated_at": p.UpdatedAt, "balance_supported": supported, "balance_note": note, "console_url": console}
}

func (s *Server) handleLLMIndex(w http.ResponseWriter, r *http.Request) {
	s.llmMu.RLock()
	defer s.llmMu.RUnlock()
	profiles, err := s.store.ListLLMProfiles()
	if err != nil {
		writeError(w, 503, "模型配置读取失败，请稍后重试")
		return
	}
	active, err := s.activeLLMProfile()
	if err != nil {
		writeError(w, 503, "当前模型配置不可用，请恢复配置后重试")
		return
	}
	out := []map[string]any{safeLLMProfile(s.legacyLLMProfile())}
	for _, p := range profiles {
		out = append(out, safeLLMProfile(p))
	}
	writeJSON(w, 200, map[string]any{"profiles": out, "active_profile_id": active.ID, "presets": llmPresets})
}

type llmProfileRequest struct {
	Name                 string `json:"name"`
	Provider             string `json:"provider"`
	BaseURL              string `json:"base_url"`
	Model                string `json:"model"`
	APIKey               string `json:"api_key"`
	BalanceURL           string `json:"balance_url"`
	BalanceTotalPath     string `json:"balance_total_path"`
	BalanceUsedPath      string `json:"balance_used_path"`
	BalanceRemainingPath string `json:"balance_remaining_path"`
	BalanceUnit          string `json:"balance_unit"`
}

type llmModelsRequest struct {
	ProfileID *int64 `json:"profile_id"`
	Provider  string `json:"provider"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
}

func (s *Server) handleLLMModels(w http.ResponseWriter, r *http.Request) {
	var req llmModelsRequest
	if !decodeLLMJSON(w, r, &req) {
		return
	}
	profileReq := llmProfileRequest{Name: "自动获取模型", Provider: req.Provider, BaseURL: req.BaseURL, Model: "pending", APIKey: req.APIKey}
	var old *store.LLMProfile
	if req.ProfileID != nil {
		p, err := s.llmProfile(*req.ProfileID)
		if err != nil {
			llmProfileError(w, err)
			return
		}
		old = &p
		if profileReq.Provider == "" {
			profileReq.Provider = p.Provider
		}
		if profileReq.BaseURL == "" {
			profileReq.BaseURL = p.BaseURL
		}
	}
	p, err := validateLLMProfile(profileReq, old)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	catalog, err := llm.NewClient().ListModelCatalog(r.Context(), llm.Options{BaseURL: p.BaseURL, APIKey: p.APIKey})
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	items := make([]string, 0, len(catalog))
	for _, item := range catalog {
		items = append(items, item.ID)
	}
	writeJSON(w, 200, map[string]any{"items": items, "models": catalog, "count": len(items), "base_url": p.BaseURL})
}

func decodeLLMJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 24<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, 400, "请求格式无效，请检查填写内容")
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeError(w, 400, "请求格式无效，请只提交一份配置")
		return false
	}
	return true
}

func validateBalanceFieldPath(value string, required bool) error {
	if value == "" {
		if required {
			return errors.New("请填写剩余额度字段路径")
		}
		return nil
	}
	if len(value) > 200 || strings.ContainsAny(value, "\r\n\x00") {
		return errors.New("额度字段路径格式无效")
	}
	for _, part := range strings.Split(value, ".") {
		if part == "" {
			return errors.New("额度字段路径应类似 data.remaining，不能包含空层级")
		}
	}
	return nil
}

func validateCustomBalanceConfig(p *store.LLMProfile, base *url.URL) error {
	configured := p.BalanceURL != "" || p.BalanceTotalPath != "" || p.BalanceUsedPath != "" || p.BalanceRemainingPath != "" || p.BalanceUnit != ""
	if !configured {
		return nil
	}
	if p.Provider != "custom" {
		return errors.New("自定义额度查询仅用于自定义兼容接口")
	}
	if p.BalanceURL == "" {
		return errors.New("填写额度字段前，请先填写额度查询地址")
	}
	target := p.BalanceURL
	if strings.HasPrefix(target, "/") {
		ref, err := url.Parse(target)
		if err != nil {
			return errors.New("额度查询地址无效")
		}
		target = base.ResolveReference(ref).String()
	}
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || len(target) > 1000 || strings.ContainsAny(target, "\r\n\x00") {
		return errors.New("额度查询地址不能包含账号、查询参数或片段")
	}
	if (u.Scheme != "https" && u.Scheme != "http") || !strings.EqualFold(u.Scheme, base.Scheme) || !strings.EqualFold(u.Host, base.Host) {
		return errors.New("额度查询地址必须与模型服务使用相同协议和域名")
	}
	p.BalanceURL = strings.TrimRight(target, "/")
	for _, path := range []string{p.BalanceRemainingPath, p.BalanceTotalPath, p.BalanceUsedPath} {
		if err := validateBalanceFieldPath(path, path == p.BalanceRemainingPath); err != nil {
			return err
		}
	}
	if p.BalanceUnit == "" {
		p.BalanceUnit = "额度"
	}
	if utf8.RuneCountInString(p.BalanceUnit) > 16 || strings.ContainsAny(p.BalanceUnit, "\r\n\x00") {
		return errors.New("额度单位最多 16 个字")
	}
	return nil
}

func validateLLMProfile(body llmProfileRequest, old *store.LLMProfile) (store.LLMProfile, error) {
	p := store.LLMProfile{Name: strings.TrimSpace(body.Name), Provider: strings.TrimSpace(body.Provider), BaseURL: strings.TrimRight(strings.TrimSpace(body.BaseURL), "/"), Model: strings.TrimSpace(body.Model), APIKey: strings.TrimSpace(body.APIKey), BalanceURL: strings.TrimSpace(body.BalanceURL), BalanceTotalPath: strings.TrimSpace(body.BalanceTotalPath), BalanceUsedPath: strings.TrimSpace(body.BalanceUsedPath), BalanceRemainingPath: strings.TrimSpace(body.BalanceRemainingPath), BalanceUnit: strings.TrimSpace(body.BalanceUnit)}
	if utf8.RuneCountInString(p.Name) < 1 || utf8.RuneCountInString(p.Name) > 80 {
		return p, errors.New("配置名称需为 1～80 个字")
	}
	if _, ok := llmPresetFor(p.Provider); !ok {
		return p, errors.New("请选择支持的模型平台")
	}
	if len(p.Model) < 1 || len(p.Model) > 200 || strings.ContainsAny(p.Model, "\r\n\x00") {
		return p, errors.New("请填写有效的模型名称或推理接入点 ID")
	}
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || len(p.BaseURL) > 1000 || strings.ContainsAny(p.BaseURL, "\r\n\x00") {
		return p, errors.New("请填写不含账号、查询参数或片段的服务地址")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return p, errors.New("服务地址须以 https:// 或 http:// 开头")
	}
	// Local/self-hosted compatible servers can explicitly use HTTP; public presets require HTTPS.
	if u.Scheme == "http" && p.Provider != "custom" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return p, errors.New("此模型平台请使用 HTTPS 服务地址")
	}
	if err := validateCustomBalanceConfig(&p, u); err != nil {
		return p, err
	}
	if len(p.APIKey) > 4096 || strings.ContainsAny(p.APIKey, "\r\n\x00") {
		return p, errors.New("API Key 格式无效")
	}
	if old != nil {
		p.ID = old.ID
		p.CreatedAt = old.CreatedAt
		if p.APIKey == "" {
			if p.Provider != old.Provider || p.BaseURL != strings.TrimRight(old.BaseURL, "/") {
				return p, errors.New("更换平台或服务地址后，请重新填写该平台的 API Key")
			}
			p.APIKey = old.APIKey
		}
	}
	if p.APIKey == "" {
		return p, errors.New("请填写 API Key")
	}
	return p, nil
}

func (s *Server) handleLLMCreate(w http.ResponseWriter, r *http.Request) {
	var body llmProfileRequest
	if !decodeLLMJSON(w, r, &body) {
		return
	}
	p, err := validateLLMProfile(body, nil)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	profiles, err := s.store.ListLLMProfiles()
	if err != nil {
		writeError(w, 503, "模型配置暂时无法读取")
		return
	}
	if len(profiles) >= 30 {
		writeError(w, 400, "最多保存 30 套模型配置，请先删除不再使用的配置")
		return
	}
	p, err = s.store.CreateLLMProfile(p)
	if err != nil {
		writeError(w, 500, "模型配置保存失败，请稍后重试")
		return
	}
	writeJSON(w, 201, safeLLMProfile(p))
}

func llmPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 0 {
		writeError(w, 400, "模型配置编号无效")
		return 0, false
	}
	return id, true
}
func llmProfileError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "模型配置不存在，请刷新列表")
	} else {
		writeError(w, 503, "模型配置暂时无法读取，请稍后重试")
	}
}

func (s *Server) handleLLMUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := llmPathID(w, r)
	if !ok {
		return
	}
	var body llmProfileRequest
	if !decodeLLMJSON(w, r, &body) {
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	old, err := s.llmProfile(id)
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if id == 0 && body.Provider != "deepseek" {
		writeError(w, 400, "原有配置的平台保持 DeepSeek；其他平台请新增配置")
		return
	}
	p, err := validateLLMProfile(body, &old)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if id == 0 {
		err = s.store.SetSettings(map[string]string{"deepseek_api_key": p.APIKey, "deepseek_base_url": p.BaseURL, "deepseek_model": p.Model, "llm_legacy_profile_name": p.Name})
	} else {
		p, err = s.store.UpdateLLMProfile(p)
	}
	if err != nil {
		writeError(w, 500, "模型配置保存失败，请稍后重试")
		return
	}
	s.memory.Clear()
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, safeLLMProfile(p))
}

func (s *Server) handleLLMDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := llmPathID(w, r)
	if !ok {
		return
	}
	if id == 0 {
		writeError(w, 400, "原有配置保留用于兼容，不能删除")
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	active, err := s.activeLLMProfile()
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if active.ID == id {
		writeError(w, 409, "请先切换到其他模型，再删除当前配置")
		return
	}
	if err := s.store.DeleteLLMProfile(id); err != nil {
		llmProfileError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleLLMActive(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID *int64 `json:"profile_id"`
	}
	if !decodeLLMJSON(w, r, &body) {
		return
	}
	if body.ProfileID == nil || *body.ProfileID < 0 {
		writeError(w, 400, "请选择模型配置")
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	p, err := s.llmProfile(*body.ProfileID)
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if p.APIKey == "" {
		writeError(w, 400, "请先为此配置填写 API Key")
		return
	}
	if err := s.store.SetSettings(map[string]string{"llm_active_profile_id": strconv.FormatInt(p.ID, 10)}); err != nil {
		writeError(w, 500, "切换模型失败，请稍后重试")
		return
	}
	s.memory.Clear()
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"ok": true, "active_profile_id": p.ID})
}

func (s *Server) handleLLMSelectModel(w http.ResponseWriter, r *http.Request) {
	id, ok := llmPathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Model    string `json:"model"`
		Activate bool   `json:"activate"`
	}
	if !decodeLLMJSON(w, r, &body) {
		return
	}
	body.Model = strings.TrimSpace(body.Model)
	if body.Model == "" || len(body.Model) > 200 || strings.ContainsAny(body.Model, "\r\n\x00") {
		writeError(w, 400, "模型名称无效")
		return
	}
	s.llmMu.Lock()
	defer s.llmMu.Unlock()
	p, err := s.llmProfile(id)
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if p.APIKey == "" {
		writeError(w, 400, "请先为此 Provider 配置 API Key")
		return
	}
	p.Model = body.Model
	if id == 0 {
		err = s.store.SetSettings(map[string]string{"deepseek_model": body.Model})
	} else {
		p, err = s.store.UpdateLLMProfile(p)
	}
	if err == nil && body.Activate {
		err = s.store.SetSettings(map[string]string{"llm_active_profile_id": strconv.FormatInt(p.ID, 10)})
	}
	if err != nil {
		writeError(w, 500, "切换模型失败，请稍后重试")
		return
	}
	s.memory.Clear()
	s.hub.Broadcast(DeviceEvent{Type: "settings_updated"})
	writeJSON(w, 200, map[string]any{"ok": true, "profile": safeLLMProfile(p), "activated": body.Activate})
}

func (s *Server) handleLLMTest(w http.ResponseWriter, r *http.Request) {
	id, ok := llmPathID(w, r)
	if !ok {
		return
	}
	s.llmMu.RLock()
	p, err := s.llmProfile(id)
	s.llmMu.RUnlock()
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if p.APIKey == "" {
		writeError(w, 400, "请先填写 API Key")
		return
	}
	client := s.llm
	if client == nil {
		client = llm.NewClient()
	}
	answer, err := client.TestConnection(r.Context(), s.profileLLMOptions(p, "connection_test"))
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "model": p.Model, "answer_text": answer})
}

func (s *Server) handleLLMProbe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID *int64 `json:"profile_id"`
		Model     string `json:"model"`
		Runs      int    `json:"runs"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if body.ProfileID == nil {
		writeError(w, 400, "请选择要测速的服务")
		return
	}
	runs := body.Runs
	if runs == 0 {
		runs = 3
	}
	if runs < 1 || runs > 3 {
		writeError(w, 400, "测速次数请选择 1 到 3 次")
		return
	}
	model := strings.TrimSpace(body.Model)
	if model != "" && (len(model) > 200 || strings.ContainsAny(model, "\r\n\x00")) {
		writeError(w, 400, "模型名称无效")
		return
	}
	s.llmMu.RLock()
	profile, err := s.llmProfile(*body.ProfileID)
	s.llmMu.RUnlock()
	if err != nil {
		llmProfileError(w, err)
		return
	}
	if model != "" {
		profile.Model = model
	}
	if profile.APIKey == "" {
		writeError(w, 400, "请先为所选服务配置 API Key")
		return
	}
	client := s.llm
	if client == nil {
		client = llm.NewClient()
	}
	samples := make([]map[string]any, 0, runs)
	for i := 0; i < runs; i++ {
		if err := r.Context().Err(); err != nil {
			break
		}
		var recorded llm.Usage
		opts := s.profileLLMOptions(profile, "connection_test")
		record := opts.OnUsage
		opts.OnUsage = func(u llm.Usage) {
			recorded = u
			if record != nil {
				record(u)
			}
		}
		answer, callErr := client.TestConnection(r.Context(), opts)
		sample := map[string]any{"ok": callErr == nil, "duration_ms": recorded.DurationMS}
		if recorded.HTTPStatus != 0 {
			sample["http_status"] = recorded.HTTPStatus
		}
		if callErr != nil {
			sample["error"] = callErr.Error()
		} else if reply := probeReply(answer, profile.APIKey); reply != "" {
			sample["reply"] = reply
		}
		samples = append(samples, sample)
	}
	writeJSON(w, 200, map[string]any{"profile_id": profile.ID, "profile_name": profile.Name, "model": profile.Model, "samples": samples})
}

func probeReply(answer, key string) string {
	answer = strings.TrimSpace(answer)
	if answer == "" || (key != "" && strings.Contains(answer, key)) {
		return ""
	}
	runes := []rune(answer)
	if len(runes) > 80 {
		answer = string(runes[:80])
	}
	return answer
}

func (s *Server) handleLLMChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID *int64         `json:"profile_id"`
		Model     string         `json:"model"`
		Messages  []llm.ChatTurn `json:"messages"`
		Stream    bool           `json:"stream"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if len(body.Messages) == 0 || len(body.Messages) > 20 {
		writeError(w, 400, "请发送 1 到 20 条对话")
		return
	}
	total := 0
	for i, msg := range body.Messages {
		msg.Role = strings.TrimSpace(msg.Role)
		msg.Content = strings.TrimSpace(msg.Content)
		if (msg.Role != "user" && msg.Role != "assistant") || msg.Content == "" || utf8.RuneCountInString(msg.Content) > 2000 {
			writeError(w, 400, "对话内容无效")
			return
		}
		body.Messages[i] = msg
		total += utf8.RuneCountInString(msg.Content)
	}
	if body.Messages[len(body.Messages)-1].Role != "user" {
		writeError(w, 400, "请先输入要发送的内容")
		return
	}
	if total > 8000 {
		writeError(w, 400, "对话过长，请清空后再试")
		return
	}
	s.llmMu.RLock()
	var profile store.LLMProfile
	var err error
	if body.ProfileID == nil {
		profile, err = s.activeLLMProfile()
	} else {
		profile, err = s.llmProfile(*body.ProfileID)
	}
	s.llmMu.RUnlock()
	if err != nil {
		if body.ProfileID == nil {
			writeError(w, 503, "模型配置暂时无法读取，请稍后重试")
		} else {
			llmProfileError(w, err)
		}
		return
	}
	model := strings.TrimSpace(body.Model)
	if model != "" {
		if len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") {
			writeError(w, 400, "模型名称无效")
			return
		}
		profile.Model = model
	}
	last := body.Messages[len(body.Messages)-1].Content
	history := body.Messages[:len(body.Messages)-1]
	if profile.APIKey == "" {
		writeError(w, 400, "请先为所选服务配置 API Key")
		return
	}
	opts := s.profileLLMOptions(profile, "admin_chat")
	sentBytes := 0
	if body.Stream {
		opts.StreamCompatible = true
		opts.OnText = func(answer string) error {
			answer = strings.TrimLeftFunc(answer, unicode.IsSpace)
			if len(answer) <= sentBytes {
				return nil
			}
			delta := answer[sentBytes:]
			sentBytes = len(answer)
			return writeLLMChatEvent(w, "delta", map[string]string{"text": delta})
		}
	}
	answer, dataSource, handled, err := s.answerWeather(r.Context(), opts, last, history)
	if !handled {
		client := s.llm
		if client == nil {
			client = llm.NewClient()
		}
		answer, err = client.Playground(r.Context(), opts, history, last)
	}
	if err != nil {
		if r.Context().Err() == nil {
			if sentBytes > 0 {
				_ = writeLLMChatEvent(w, "error", map[string]string{"error": err.Error()})
			} else {
				writeError(w, 502, err.Error())
			}
		}
		return
	}
	response := map[string]any{"answer_text": answer, "source": "model", "model": profile.Model, "profile_id": profile.ID, "profile_name": profile.Name}
	if dataSource != "" {
		response["data_source"] = dataSource
	}
	if body.Stream {
		_ = writeLLMChatEvent(w, "done", response)
		return
	}
	writeJSON(w, 200, response)
}

func writeLLMChatEvent(w http.ResponseWriter, event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

func (s *Server) handleLLMUsage(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || (n != 1 && n != 7 && n != 30) {
			writeError(w, 400, "请选择今天、近 7 天或近 30 天")
			return
		}
		days = n
	}
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") {
		writeError(w, 400, "模型名称筛选条件无效")
		return
	}
	summary, err := s.store.SummarizeLLMUsageByModel(days, time.Now(), model)
	if err != nil {
		writeError(w, 503, "用量读取失败，请稍后重试")
		return
	}
	writeJSON(w, 200, summary)
}

func (s *Server) handleLLMLogs(w http.ResponseWriter, r *http.Request) {
	days := 7
	query := r.URL.Query()
	if raw := query.Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 1 && n != 7 && n != 30) {
			writeError(w, 400, "请选择今天、近 7 天或近 30 天")
			return
		}
		days = n
	}
	model := strings.TrimSpace(query.Get("model"))
	purpose := strings.TrimSpace(query.Get("purpose"))
	status := strings.TrimSpace(query.Get("status"))
	if len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") || len(purpose) > 80 || strings.ContainsAny(purpose, "\r\n\x00") {
		writeError(w, 400, "日志筛选条件无效")
		return
	}
	if status != "" && status != "success" && status != "error" && status != "cancelled" {
		writeError(w, 400, "请选择成功、失败或取消")
		return
	}
	page := 1
	if raw := query.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			writeError(w, 400, "页码无效")
			return
		}
		page = n
	}
	pageSize := 20
	if raw := query.Get("page_size"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			writeError(w, 400, "每页条数无效")
			return
		}
		pageSize = n
	}
	logs, err := s.store.ListLLMUsage(store.LLMUsageLogQuery{Days: days, Now: time.Now(), Model: model, Purpose: purpose, Status: status, Page: page, PageSize: pageSize})
	if err != nil {
		writeError(w, 503, "使用日志读取失败，请稍后重试")
		return
	}
	writeJSON(w, 200, logs)
}

func (s *Server) handleLLMAvailability(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 1 && n != 7 && n != 30) {
			writeError(w, 400, "请选择今天、近 7 天或近 30 天")
			return
		}
		days = n
	}
	report, err := s.store.ListLLMAvailability(days, time.Now())
	if err != nil {
		writeError(w, 503, "可用性读取失败，请稍后重试")
		return
	}
	s.llmMu.RLock()
	profiles, listErr := s.store.ListLLMProfiles()
	legacy := s.legacyLLMProfile()
	s.llmMu.RUnlock()
	if listErr != nil {
		writeError(w, 503, "可用性读取失败，请稍后重试")
		return
	}
	report.Items = mergeAvailability(report.Items, append([]store.LLMProfile{legacy}, profiles...))
	writeJSON(w, 200, report)
}

func mergeAvailability(items []store.LLMAvailabilityRow, profiles []store.LLMProfile) []store.LLMAvailabilityRow {
	type key struct {
		id    int64
		model string
	}
	byKey := map[key]store.LLMAvailabilityRow{}
	for _, item := range items {
		byKey[key{item.ProfileID, item.Model}] = item
	}
	out := make([]store.LLMAvailabilityRow, 0, len(items)+len(profiles))
	seen := map[key]bool{}
	add := func(row store.LLMAvailabilityRow) {
		k := key{row.ProfileID, row.Model}
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, row)
	}
	for _, profile := range profiles {
		if row, ok := byKey[key{profile.ID, profile.Model}]; ok {
			add(row)
			continue
		}
		add(store.LLMAvailabilityRow{ProfileID: profile.ID, Provider: profile.Provider, Model: profile.Model})
	}
	for _, item := range items {
		add(item)
	}
	return out
}

// Balance endpoints are fixed to verified official origins, never guessed on a compatible proxy.
func balanceURL(p store.LLMProfile) (string, bool) {
	u, err := url.Parse(p.BaseURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" {
		return "", false
	}
	path := strings.TrimRight(u.Path, "/")
	switch p.Provider {
	case "deepseek":
		if u.Host == "api.deepseek.com" && (path == "" || path == "/v1") {
			return "https://api.deepseek.com/user/balance", true
		}
	case "kimi":
		if u.Host == "api.moonshot.cn" && path == "/v1" {
			return "https://api.moonshot.cn/v1/users/me/balance", true
		}
	}
	return "", false
}

type llmBalance struct {
	Currency string `json:"currency"`
	Total    string `json:"total_balance"`
	Granted  string `json:"granted_balance"`
	ToppedUp string `json:"topped_up_balance"`
	Limit    string `json:"limit_balance,omitempty"`
	Used     string `json:"used_balance,omitempty"`
}
type llmBalanceResponse struct {
	Supported  bool         `json:"supported"`
	Available  *bool        `json:"available,omitempty"`
	Balances   []llmBalance `json:"balances"`
	QueriedAt  string       `json:"queried_at"`
	Note       string       `json:"note"`
	ConsoleURL string       `json:"console_url"`
}

func parseBalanceNumber(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", errors.New("missing balance")
	}
	var str string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &str); err != nil {
			return "", err
		}
	} else {
		str = string(raw)
	}
	if str == "" || len(str) > 80 {
		return "", errors.New("invalid balance")
	}
	if _, err := strconv.ParseFloat(str, 64); err != nil || strings.ContainsAny(strings.ToLower(str), "ani") {
		return "", errors.New("invalid balance")
	}
	return str, nil
}

func customBalanceValue(root any, path string) (string, error) {
	current := root
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return "", errors.New("额度字段路径不存在")
		}
		value, ok := object[part]
		if !ok {
			return "", errors.New("额度字段路径不存在")
		}
		current = value
	}
	switch value := current.(type) {
	case json.Number:
		return parseBalanceNumber(json.RawMessage(value.String()))
	case string:
		raw, _ := json.Marshal(value)
		return parseBalanceNumber(raw)
	default:
		return "", errors.New("额度字段不是数字或数字字符串")
	}
}

func queryCustomLLMBalance(ctx context.Context, client *http.Client, p store.LLMProfile, out llmBalanceResponse) (llmBalanceResponse, error) {
	base, err := url.Parse(p.BaseURL)
	if err != nil {
		return out, errors.New("模型服务地址无效")
	}
	if err := validateCustomBalanceConfig(&p, base); err != nil {
		return out, err
	}
	if p.APIKey == "" {
		return out, errors.New("请先填写 API Key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BalanceURL, nil)
	if err != nil {
		return out, errors.New("额度查询请求无效")
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	secure := *client
	secure.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := secure.Do(req)
	if err != nil {
		return out, errors.New("额度查询暂时无法连接，请稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("额度查询失败（HTTP %d），请检查地址、Key 和账户权限", resp.StatusCode)
	}
	var root any
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64<<10))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil {
		return out, errors.New("额度查询响应不是有效 JSON")
	}
	remaining, err := customBalanceValue(root, p.BalanceRemainingPath)
	if err != nil {
		return out, err
	}
	balance := llmBalance{Currency: p.BalanceUnit, Total: remaining}
	if p.BalanceTotalPath != "" {
		if balance.Limit, err = customBalanceValue(root, p.BalanceTotalPath); err != nil {
			return out, err
		}
	}
	if p.BalanceUsedPath != "" {
		if balance.Used, err = customBalanceValue(root, p.BalanceUsedPath); err != nil {
			return out, err
		}
	}
	if value, err := strconv.ParseFloat(remaining, 64); err == nil {
		available := value > 0
		out.Available = &available
	}
	out.Supported = true
	out.Balances = []llmBalance{balance}
	out.QueriedAt = time.Now().UTC().Format(time.RFC3339)
	out.Note = "自定义额度接口实时返回；单位与字段含义由服务方定义，与本系统 Token 统计范围不同"
	return out, nil
}

func queryLLMBalance(ctx context.Context, client *http.Client, p store.LLMProfile) (llmBalanceResponse, error) {
	supported, note, console := balanceCapability(p)
	out := llmBalanceResponse{Supported: supported, Balances: []llmBalance{}, Note: note, ConsoleURL: console}
	if p.Provider == "custom" && p.BalanceURL != "" {
		return queryCustomLLMBalance(ctx, client, p, out)
	}
	target, ok := balanceURL(p)
	if !ok {
		return out, nil
	}
	if p.APIKey == "" {
		return out, errors.New("请先填写 API Key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return out, errors.New("余额查询请求无效")
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	// Clone to enforce no redirect even with a test/client-supplied transport.
	secure := *client
	secure.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := secure.Do(req)
	if err != nil {
		return out, errors.New("余额查询暂时无法连接，请稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, fmt.Errorf("余额查询失败（HTTP %d），请检查平台、Key 和账户权限", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return out, errors.New("余额查询响应读取失败")
	}
	if p.Provider == "deepseek" {
		var data struct {
			Available *bool `json:"is_available"`
			Balances  []struct {
				Currency string          `json:"currency"`
				Total    json.RawMessage `json:"total_balance"`
				Granted  json.RawMessage `json:"granted_balance"`
				ToppedUp json.RawMessage `json:"topped_up_balance"`
			} `json:"balance_infos"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Available == nil || len(data.Balances) < 1 || len(data.Balances) > 10 {
			return out, errors.New("余额查询响应格式不符合平台文档")
		}
		out.Available = data.Available
		for _, b := range data.Balances {
			total, e1 := parseBalanceNumber(b.Total)
			granted, e2 := parseBalanceNumber(b.Granted)
			top, e3 := parseBalanceNumber(b.ToppedUp)
			if e1 != nil || e2 != nil || e3 != nil || (b.Currency != "CNY" && b.Currency != "USD") {
				return out, errors.New("余额查询响应格式不符合平台文档")
			}
			out.Balances = append(out.Balances, llmBalance{Currency: b.Currency, Total: total, Granted: granted, ToppedUp: top})
		}
	} else {
		var data struct {
			Status *bool `json:"status"`
			Code   *int  `json:"code"`
			Data   struct {
				Available json.RawMessage `json:"available_balance"`
				Voucher   json.RawMessage `json:"voucher_balance"`
				Cash      json.RawMessage `json:"cash_balance"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Status == nil || !*data.Status || data.Code == nil || *data.Code != 0 {
			return out, errors.New("余额查询响应格式不符合平台文档")
		}
		total, e1 := parseBalanceNumber(data.Data.Available)
		granted, e2 := parseBalanceNumber(data.Data.Voucher)
		top, e3 := parseBalanceNumber(data.Data.Cash)
		if e1 != nil || e2 != nil || e3 != nil {
			return out, errors.New("余额查询响应格式不符合平台文档")
		}
		available, _ := strconv.ParseFloat(total, 64)
		flag := available > 0
		out.Available = &flag
		out.Balances = append(out.Balances, llmBalance{Currency: "CNY", Total: total, Granted: granted, ToppedUp: top})
	}
	out.QueriedAt = time.Now().UTC().Format(time.RFC3339)
	out.Note = "平台账户实时余额；与本系统 Token 统计的范围不同"
	return out, nil
}

func (s *Server) handleLLMBalance(w http.ResponseWriter, r *http.Request) {
	id, ok := llmPathID(w, r)
	if !ok {
		return
	}
	s.llmMu.RLock()
	p, err := s.llmProfile(id)
	s.llmMu.RUnlock()
	if err != nil {
		llmProfileError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	out, err := queryLLMBalance(ctx, &http.Client{Timeout: 12 * time.Second}, p)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, out)
}

// Scope conversational memory to both curriculum and the exact selected account/model.
// The credential participates only in a one-way digest and is never returned or logged.
func llmConversationKey(curriculumKey string, opts llm.Options) string {
	raw, _ := json.Marshal([]any{opts.ProfileID, opts.Provider, opts.BaseURL, opts.Model, opts.APIKey})
	digest := sha256.Sum256(raw)
	return fmt.Sprintf("%s:llm:%x", curriculumKey, digest)
}
