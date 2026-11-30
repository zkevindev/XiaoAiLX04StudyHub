package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func llmBody(t *testing.T, p map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func llmFixture(t *testing.T, s *Server, base string) int64 {
	t.Helper()
	w := customRequest(s, "POST", "/api/v1/admin/llm/profiles", llmBody(t, map[string]any{"name": "测试兼容模型", "provider": "custom", "base_url": base, "model": "test-model", "api_key": "fixture-secret-new-account"}), "parent")
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatal("profile leaked credential")
	}
	var p struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.ID <= 0 {
		t.Fatalf("created id %s", w.Body.String())
	}
	return p.ID
}

func TestLLMAdminRoutesRequireParent(t *testing.T) {
	s, _ := customServer(t)
	for _, auth := range []string{"", "device"} {
		for _, route := range []struct{ m, p string }{{"GET", ""}, {"GET", "/usage"}, {"GET", "/logs"}, {"GET", "/availability"}, {"POST", "/profiles"}, {"PUT", "/profiles/0"}, {"DELETE", "/profiles/1"}, {"PUT", "/active"}, {"POST", "/profiles/0/test"}, {"POST", "/profiles/0/balance"}, {"POST", "/probe"}, {"POST", "/chat"}} {
			w := customRequest(s, route.m, "/api/v1/admin/llm"+route.p, `{}`, auth)
			if w.Code != 401 {
				t.Fatalf("%s %s %s =>%d", auth, route.m, route.p, w.Code)
			}
		}
	}
}

func TestLLMProfileCRUDAndLegacyPreserved(t *testing.T) {
	s, st := customServer(t)
	s.cfg.DeepSeekAPIKey = "env-legacy-secret"
	_ = st.SetSettings(map[string]string{"deepseek_model": "original-model", "deepseek_base_url": "https://api.deepseek.com/v1"})
	original := s.effectiveLLMOptions()
	if original.APIKey != "env-legacy-secret" || original.ProfileID != 0 {
		t.Fatal("legacy fallback changed")
	}
	id := llmFixture(t, s, "http://127.0.0.1:19999/v1")
	if got := s.effectiveLLMOptions(); got.Model != original.Model || got.APIKey != original.APIKey {
		t.Fatal("creating changed active")
	}
	path := fmt.Sprintf("/api/v1/admin/llm/profiles/%d", id)
	body := map[string]any{"name": "另一个名字", "provider": "custom", "base_url": "http://127.0.0.1:19999/v1", "model": "updated-model", "api_key": ""}
	w := customRequest(s, "PUT", path, llmBody(t, body), "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	p, _ := st.GetLLMProfile(id)
	if p.APIKey != "fixture-secret-new-account" || p.Model != "updated-model" {
		t.Fatal("blank did not preserve key")
	}
	body["base_url"] = "http://127.0.0.1:20000/v1"
	if w = customRequest(s, "PUT", path, llmBody(t, body), "parent"); w.Code != 400 {
		t.Fatal("endpoint changed while retained key")
	}
	if w = customRequest(s, "PUT", "/api/v1/admin/llm/active", fmt.Sprintf(`{"profile_id":%d}`, id), "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	got := s.effectiveLLMOptions()
	if got.ProfileID != id || got.Model != "updated-model" || got.APIKey != p.APIKey {
		t.Fatal("activation failed")
	}
	if w = customRequest(s, "DELETE", path, "", "parent"); w.Code != 409 {
		t.Fatal("active deletion allowed")
	}
	w = customRequest(s, "GET", "/api/v1/admin/llm", "", "parent")
	if w.Code != 200 || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("unsafe list %s", w.Body.String())
	}
	w = customRequest(s, "GET", "/api/v1/admin/settings", "", "parent")
	if w.Code != 200 || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("unsafe settings %s", w.Body.String())
	}
	var settings map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &settings)
	if settings["deepseek_model"] != "original-model" || settings["deepseek_api_key_set"] != "true" {
		t.Fatal("legacy settings mislabeled current model")
	}
	if w = customRequest(s, "PUT", "/api/v1/admin/llm/active", `{"profile_id":0}`, "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w = customRequest(s, "DELETE", path, "", "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w = customRequest(s, "DELETE", path, "", "parent"); w.Code != 404 {
		t.Fatal("missing profile not404")
	}
	if w = customRequest(s, "DELETE", "/api/v1/admin/llm/profiles/0", "", "parent"); w.Code != 400 {
		t.Fatal("legacy deleted")
	}
	if st.GetSetting("deepseek_model") != "original-model" {
		t.Fatal("legacy changed")
	}
}

func TestLLMValidationAndFailClosed(t *testing.T) {
	s, st := customServer(t)
	s.cfg.DeepSeekAPIKey = "legacy-would-be-unsafe-fallback"
	invalid := []string{`null`, `[]`, `{} {}`, `{"name":"x","extra":true}`, `{"name":"x","provider":"unknown","base_url":"https://example.com/v1","model":"x","api_key":"x"}`, `{"name":"x","provider":"custom","base_url":"https://account:password@example.com/v1","model":"x","api_key":"x"}`, `{"name":"x","provider":"custom","base_url":"https://example.com/v1?token=secret","model":"x","api_key":"x"}`, `{"name":"x","provider":"custom","base_url":"https://example.com/v1#fragment","model":"x","api_key":"x"}`}
	for _, body := range invalid {
		w := customRequest(s, "POST", "/api/v1/admin/llm/profiles", body, "parent")
		if w.Code != 400 {
			t.Fatalf("accepted %s: %d", body, w.Code)
		}
	}
	for _, body := range []string{`{}`, `{"profile_id":null}`, `{"profile_id":-1}`, `{"profile_id":0,"extra":1}`} {
		w := customRequest(s, "PUT", "/api/v1/admin/llm/active", body, "parent")
		if w.Code != 400 {
			t.Fatalf("active accepted %s", body)
		}
	}
	w := customRequest(s, "PUT", "/api/v1/admin/llm/active", `{"profile_id":8888}`, "parent")
	if w.Code != 404 {
		t.Fatalf("unknownactive%d", w.Code)
	}
	_ = st.SetSettings(map[string]string{"llm_active_profile_id": "8888"})
	if s.effectiveLLMOptions().APIKey != "" {
		t.Fatal("missingprofile fell back tolegacy")
	}
	w = customRequest(s, "GET", "/api/v1/admin/llm", "", "parent")
	if w.Code != 503 {
		t.Fatal("missingactive incorrectly readable")
	}
	_ = st.Close()
	if s.effectiveLLMOptions().APIKey != "" {
		t.Fatal("dbfailure fell back tolegacy")
	}
}

func TestLLMPlaygroundUsesActiveModelOnly(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	var seen string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := json.Marshal(body)
		seen = string(raw)
		if r.Header.Get("Authorization") != "Bearer fixture-secret-new-account" || body.Model != "test-model" {
			t.Errorf("wrong account or model %s", seen)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"试用成功"}}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}`)
	}))
	defer upstream.Close()
	id := llmFixture(t, s, upstream.URL+"/v1")
	if w := customRequest(s, "PUT", "/api/v1/admin/llm/active", fmt.Sprintf(`{"profile_id":%d}`, id), "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	s.memory.AppendForProfile("child", "child-private", "secret-answer")
	w := customRequest(s, "POST", "/api/v1/admin/llm/chat", `{"messages":[{"role":"user","content":"第一句"},{"role":"assistant","content":"上一句"},{"role":"user","content":"再试一次"}]}`, "parent")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "试用成功") {
		t.Fatalf("chat %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(seen, "child-private") || strings.Contains(seen, "专门陪伴孩子学习") || !strings.Contains(seen, "第一句") || !strings.Contains(seen, "再试一次") {
		t.Fatalf("playground payload %s", seen)
	}
	logs, _ := st.ListChatLogs(10)
	if len(logs) != 0 {
		t.Fatal("playground recorded as child chat")
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil || usage.Totals.Calls != 1 {
		t.Fatal(err, usage.Totals.Calls)
	}
	raw, _ := json.Marshal(usage)
	if !strings.Contains(string(raw), "admin_chat") || strings.Contains(string(raw), "第一句") {
		t.Fatalf("usage %s", raw)
	}
	if w = customRequest(s, "POST", "/api/v1/admin/llm/chat", `{"messages":[]}`, "parent"); w.Code != 400 {
		t.Fatal("empty chat accepted")
	}
}

func TestLLMPlaygroundSelectsProviderAndModel(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	var seenAuth, seenModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seenAuth, seenModel = r.Header.Get("Authorization"), body.Model
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"另一个模型"}}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
	}))
	defer upstream.Close()
	activeID := llmFixture(t, s, upstream.URL+"/v1")
	if w := customRequest(s, "PUT", "/api/v1/admin/llm/active", fmt.Sprintf(`{"profile_id":%d}`, activeID), "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	otherBody := llmBody(t, map[string]any{"name": "另一个服务", "provider": "custom", "base_url": upstream.URL + "/v1", "model": "saved-model", "api_key": "other-secret"})
	created := customRequest(s, "POST", "/api/v1/admin/llm/profiles", otherBody, "parent")
	if created.Code != 201 {
		t.Fatal(created.Body.String())
	}
	var other struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &other); err != nil || other.ID == activeID {
		t.Fatal(created.Body.String())
	}
	payload := fmt.Sprintf(`{"profile_id":%d,"model":"override-model","messages":[{"role":"user","content":"换一个模型"}]}`, other.ID)
	w := customRequest(s, "POST", "/api/v1/admin/llm/chat", payload, "parent")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "另一个模型") || !strings.Contains(w.Body.String(), "override-model") {
		t.Fatalf("chat %d %s", w.Code, w.Body.String())
	}
	if seenAuth != "Bearer other-secret" || seenModel != "override-model" {
		t.Fatalf("upstream auth=%s model=%s", seenAuth, seenModel)
	}
	index := customRequest(s, "GET", "/api/v1/admin/llm", "", "parent")
	if !strings.Contains(index.Body.String(), fmt.Sprintf(`"active_profile_id":%d`, activeID)) {
		t.Fatalf("chat changed active profile %s", index.Body.String())
	}
	saved, err := st.GetLLMProfile(other.ID)
	if err != nil || saved.Model != "saved-model" {
		t.Fatalf("chat persisted model override %+v %v", saved, err)
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil || usage.Totals.Calls != 1 || len(usage.ByModel) != 1 || usage.ByModel[0].Model != "override-model" || usage.ByModel[0].ProfileID != other.ID {
		t.Fatalf("usage %+v %v", usage, err)
	}
	if w = customRequest(s, "POST", "/api/v1/admin/llm/chat", fmt.Sprintf(`{"profile_id":%d,"model":"bad\nmodel","messages":[{"role":"user","content":"不行"}]}`, other.ID), "parent"); w.Code != 400 {
		t.Fatal("invalid model accepted")
	}
	if w = customRequest(s, "POST", "/api/v1/admin/llm/chat", `{"profile_id":99999,"messages":[{"role":"user","content":"没有这个服务"}]}`, "parent"); w.Code != 404 {
		t.Fatalf("missing profile %d %s", w.Code, w.Body.String())
	}
}

func TestLLMPlaygroundFlushesTextBeforeUpstreamFinishes(t *testing.T) {
	s, st := customServer(t)
	finish := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !payload.Stream || payload.Model != "requested-model" {
			t.Errorf("unexpected upstream request: %+v, %v", payload, err)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"hidden\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\" \"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"第一段\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-finish:
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"和第二段。 \"},\"finish_reason\":\"stop\"}]}\n\n"+
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":8,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()
	id := llmFixture(t, s, upstream.URL+"/v1")
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payload := fmt.Sprintf(`{"profile_id":%d,"model":"requested-model","messages":[{"role":"user","content":"你好"}],"stream":true}`, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v1/admin/llm/chat", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "studyhub_admin", Value: s.adminSessionToken()})
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("unexpected stream headers: %d %v", res.StatusCode, res.Header)
	}
	scanner := bufio.NewScanner(res.Body)
	type chatEvent struct {
		Text       string `json:"text"`
		AnswerText string `json:"answer_text"`
		Model      string `json:"model"`
	}
	readEvent := func(kind string) chatEvent {
		t.Helper()
		if !scanner.Scan() || scanner.Text() != "event: "+kind || !scanner.Scan() {
			t.Fatalf("expected %s event, got %q (%v)", kind, scanner.Text(), scanner.Err())
		}
		payload, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok || !scanner.Scan() || scanner.Text() != "" {
			t.Fatalf("bad %s frame: %q", kind, payload)
		}
		var data chatEvent
		if err := json.Unmarshal([]byte(payload), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	if delta := readEvent("delta").Text; delta != "第一段" {
		t.Fatalf("first visible delta %q", delta)
	}
	close(finish)
	if delta := readEvent("delta").Text; delta != "和第二段。 " {
		t.Fatalf("second delta %q", delta)
	}
	if done := readEvent("done"); done.AnswerText != "第一段和第二段。" || done.Model != "requested-model" {
		t.Fatalf("final reply %+v", done)
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil || usage.Totals.SuccessCalls != 1 || usage.Totals.TotalTokens != 10 {
		t.Fatalf("stream usage %+v: %v", usage.Totals, err)
	}
}

func TestLLMPlaygroundStreamingFallbackAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		status                  int
		want, absent            string
	}{
		{"provider returns JSON", "application/json", `{"choices":[{"message":{"content":"完整回复"}}]}`, 200, "event: done\ndata: {\"answer_text\":\"完整回复\"", "event: delta"},
		{"upstream error before text", "text/event-stream", "data: {\"error\":{\"message\":\"fixture-private\"}}\n\n", 502, "模型服务返回错误", "fixture-private"},
		{"upstream closes after text", "text/event-stream", "data: {\"choices\":[{\"delta\":{\"content\":\"收到一段\"}}]}\n\n", 200, "event: error\ndata: {\"error\":\"模型流式响应未完整结束\"}", "event: done"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := customServer(t)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				io.WriteString(w, tc.body)
			}))
			defer upstream.Close()
			id := llmFixture(t, s, upstream.URL+"/v1")
			payload := fmt.Sprintf(`{"profile_id":%d,"messages":[{"role":"user","content":"你好"}],"stream":true}`, id)
			w := customRequest(s, http.MethodPost, "/api/v1/admin/llm/chat", payload, "parent")
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.absent) {
				t.Fatalf("unexpected response %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestLLMProbeKeepsActiveModelAndAvailability(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seen = append(seen, r.Header.Get("Authorization")+" "+body.Model+" "+body.Messages[len(body.Messages)-1].Content)
		w.Header().Set("Content-Type", "application/json")
		if len(seen) == 1 {
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"thinking"},"finish_reason":"length"}],"usage":{"prompt_tokens":3,"completion_tokens":32,"total_tokens":35}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"连接成功"}}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
	}))
	defer upstream.Close()
	activeID := llmFixture(t, s, upstream.URL+"/v1")
	if w := customRequest(s, "PUT", "/api/v1/admin/llm/active", fmt.Sprintf(`{"profile_id":%d}`, activeID), "parent"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	otherBody := llmBody(t, map[string]any{"name": "测速服务", "provider": "custom", "base_url": upstream.URL + "/v1", "model": "saved-model", "api_key": "probe-secret"})
	created := customRequest(s, "POST", "/api/v1/admin/llm/profiles", otherBody, "parent")
	var other struct {
		ID int64 `json:"id"`
	}
	if created.Code != 201 || json.Unmarshal(created.Body.Bytes(), &other) != nil {
		t.Fatal(created.Body.String())
	}
	payload := fmt.Sprintf(`{"profile_id":%d,"model":"speed-model","runs":3}`, other.ID)
	w := customRequest(s, "POST", "/api/v1/admin/llm/probe", payload, "parent")
	if w.Code != 200 || strings.Count(w.Body.String(), `"ok":true`) != 3 || strings.Count(w.Body.String(), `"reply":`) != 2 || !strings.Contains(w.Body.String(), "speed-model") {
		t.Fatalf("probe %d %s", w.Code, w.Body.String())
	}
	if len(seen) != 3 || seen[0] != "Bearer probe-secret speed-model 请只回复：连接成功" {
		t.Fatalf("upstream %#v", seen)
	}
	saved, err := st.GetLLMProfile(other.ID)
	if err != nil || saved.Model != "saved-model" {
		t.Fatalf("probe persisted model %+v %v", saved, err)
	}
	index := customRequest(s, "GET", "/api/v1/admin/llm", "", "parent")
	if !strings.Contains(index.Body.String(), fmt.Sprintf(`"active_profile_id":%d`, activeID)) {
		t.Fatal(index.Body.String())
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil || usage.Totals.Calls != 3 || usage.Totals.TotalTokens != 43 {
		t.Fatal(err, usage.Totals)
	}
	report := customRequest(s, "GET", "/api/v1/admin/llm/availability?days=1", "", "parent")
	if report.Code != 200 || !strings.Contains(report.Body.String(), "speed-model") || !strings.Contains(report.Body.String(), "saved-model") || !strings.Contains(report.Body.String(), `"probe_calls":3`) {
		t.Fatalf("availability %d %s", report.Code, report.Body.String())
	}
	if w = customRequest(s, "POST", "/api/v1/admin/llm/probe", fmt.Sprintf(`{"profile_id":%d,"runs":4}`, other.ID), "parent"); w.Code != 400 || len(seen) != 3 {
		t.Fatal("too many runs accepted", w.Code, len(seen))
	}
	if w = customRequest(s, "POST", "/api/v1/admin/llm/probe", fmt.Sprintf(`{"profile_id":%d,"model":"bad\nname","runs":1}`, other.ID), "parent"); w.Code != 400 {
		t.Fatal("invalid probe model accepted")
	}
}

func TestLLMConnectionTestCountsAndSeparatesMemory(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-secret-new-account" {
			t.Error("incorrect selectedendpointoraccount")
		}
		var body struct {
			MaxTokens int    `json:"max_tokens"`
			Model     string `json:"model"`
			Messages  []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.MaxTokens > 64 || body.Model != "test-model" {
			t.Errorf("test too large/modelwrong %+v", body)
		}
		for _, m := range body.Messages {
			if strings.Contains(m.Content, "child-private") {
				t.Error("test included memory")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"连接成功"}}],"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16,"prompt_tokens_details":{"cached_tokens":2}}}`)
	}))
	defer upstream.Close()
	id := llmFixture(t, s, upstream.URL+"/v1")
	s.memory.SnapshotForProfile("old")
	s.memory.AppendForProfile("old", "child-private", "answer")
	w := customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/llm/profiles/%d/test", id), `{}`, "parent")
	if w.Code != 200 || calls != 1 {
		t.Fatalf("test%d %s", w.Code, w.Body.String())
	}
	logs, _ := st.ListChatLogs(10)
	if len(logs) != 0 {
		t.Fatal("test recorded as child chat")
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(usage)
	if usage.Totals.Calls != 1 || usage.Totals.TotalTokens != 16 || !strings.Contains(string(raw), "connection_test") || strings.Contains(string(raw), "child-private") || strings.Contains(string(raw), "secret") {
		t.Fatalf("wrong usage %s", raw)
	}
	for _, days := range []string{"1", "7", "30"} {
		w = customRequest(s, "GET", "/api/v1/admin/llm/usage?days="+days, "", "parent")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	if w = customRequest(s, "GET", "/api/v1/admin/llm/usage?days=2", "", "parent"); w.Code != 400 {
		t.Fatal("bad days accepted")
	}
	a := llmConversationKey("year1", s.profileLLMOptions(store.LLMProfile{ID: 1, Model: "x", APIKey: "one"}, "chat"))
	b := llmConversationKey("year1", s.profileLLMOptions(store.LLMProfile{ID: 1, Model: "x", APIKey: "two"}, "chat"))
	if a == b || strings.Contains(a, "one") {
		t.Fatal("memory did not isolate credential changes")
	}
}

type balanceRoundTrip func(*http.Request) (*http.Response, error)

func (f balanceRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLLMBalanceOfficialOnlyAndSanitized(t *testing.T) {
	profiles := []store.LLMProfile{{Provider: "deepseek", BaseURL: "https://api.deepseek.com/v1", APIKey: "balance-secret"}, {Provider: "kimi", BaseURL: "https://api.moonshot.cn/v1", APIKey: "balance-secret"}}
	fixtures := []string{`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"110.00","granted_balance":"10.00","topped_up_balance":"100.00"}]}`, `{"status":true,"code":0,"data":{"available_balance":46.5,"voucher_balance":46.5,"cash_balance":-3.5}}`}
	for i, p := range profiles {
		hits := 0
		client := &http.Client{Transport: balanceRoundTrip(func(r *http.Request) (*http.Response, error) {
			hits++
			if r.Header.Get("Authorization") != "Bearer balance-secret" {
				t.Fatal("balance auth missing")
			}
			if strings.Contains(r.URL.String(), "chat/completions") {
				t.Fatal("balance invokedmodel")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fixtures[i])), Header: make(http.Header)}, nil
		})}
		out, err := queryLLMBalance(context.Background(), client, p)
		if err != nil || !out.Supported || len(out.Balances) != 1 || hits != 1 {
			t.Fatalf("balance%+v %v", out, err)
		}
		if i == 1 && out.Balances[0].ToppedUp != "-3.5" {
			t.Fatal("negative cash rejected")
		}
		client.Transport = balanceRoundTrip(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(`{"error":"balance-secret child-private"}`)), Header: make(http.Header)}, nil
		})
		_, err = queryLLMBalance(context.Background(), client, p)
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "child-private") {
			t.Fatal("unsafe upstreamerror")
		}
	}
	unsafe := []store.LLMProfile{{Provider: "deepseek", BaseURL: "https://api.deepseek.com.evil.test/v1"}, {Provider: "deepseek", BaseURL: "http://api.deepseek.com/v1"}, {Provider: "deepseek", BaseURL: "https://api.deepseek.com:443/v1"}, {Provider: "custom", BaseURL: "https://api.deepseek.com/v1"}, {Provider: "siliconflow", BaseURL: "https://api.siliconflow.cn/v1"}}
	for _, p := range unsafe {
		out, err := queryLLMBalance(context.Background(), &http.Client{Transport: balanceRoundTrip(func(r *http.Request) (*http.Response, error) {
			t.Fatal("unsupportedbalance sent request")
			return nil, nil
		})}, p)
		if err != nil || out.Supported {
			t.Fatalf("unsafe capability %+v", p)
		}
	}
	for _, raw := range []string{`"NaN"`, `"Infinity"`, `null`, `"bad"`} {
		if _, err := parseBalanceNumber(json.RawMessage(raw)); err == nil {
			t.Fatalf("bad balance %s", raw)
		}
	}
}

func TestLLMSwitchDoesNotForwardPriorModelHistory(t *testing.T) {
	s, _ := customServer(t)
	s.llm = llm.NewClient()
	started, release := make(chan struct{}), make(chan struct{})
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Messages[len(req.Messages)-1].Content == "old in flight" {
			close(started)
			<-release
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"old model answer"}}]}`)
	}))
	defer old.Close()
	counts := make(chan int, 2)
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "old model") || strings.Contains(m.Content, "old in flight") {
				t.Error("prior provider history forwarded")
			}
		}
		counts <- len(req.Messages)
		io.WriteString(w, `{"choices":[{"message":{"content":"new model answer"}}]}`)
	}))
	defer next.Close()
	oldID := llmFixture(t, s, old.URL+"/v1")
	nextID := llmFixture(t, s, next.URL+"/v1")
	activate := func(id int64) {
		t.Helper()
		w := customRequest(s, "PUT", "/api/v1/admin/llm/active", fmt.Sprintf(`{"profile_id":%d}`, id), "parent")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	ask := func(text string) *httptest.ResponseRecorder {
		return customRequest(s, "POST", "/api/v1/chat/ask", llmBody(t, map[string]any{"text": text, "school_grade": 1, "semester": "first"}), "device")
	}
	activate(oldID)
	if w := ask("old model question"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	late := make(chan *httptest.ResponseRecorder, 1)
	go func() { late <- ask("old in flight") }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("old request not started")
	}
	activate(nextID)
	if w := ask("new question"); w.Code != 200 {
		close(release)
		t.Fatal(w.Body.String())
	}
	if n := <-counts; n != 2 {
		close(release)
		t.Fatalf("firstnewrequestmessages=%d", n)
	}
	close(release)
	if w := <-late; w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := ask("another new question"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if n := <-counts; n != 4 {
		t.Fatalf("late old response contaminated newmodelhistory messages=%d", n)
	}
}
