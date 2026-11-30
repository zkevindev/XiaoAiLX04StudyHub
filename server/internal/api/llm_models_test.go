package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLLMModelDiscoveryAndCustomBalance(t *testing.T) {
	var modelAuth, balanceAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			modelAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"data":[{"id":"z-model"},{"id":"a-model"}]}`))
		case "/billing":
			balanceAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"data":{"remaining":"8.5","limit":10,"used":1.5}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	s, st := customServer(t)
	base := upstream.URL + "/v1"
	body := llmBody(t, map[string]any{
		"name": "自有代理", "provider": "custom", "base_url": base, "model": "a-model", "api_key": "fixture-secret-new-account",
		"balance_url": "/billing", "balance_remaining_path": "data.remaining", "balance_total_path": "data.limit", "balance_used_path": "data.used", "balance_unit": "credits",
	})
	w := customRequest(s, "POST", "/api/v1/admin/llm/profiles", body, "parent")
	if w.Code != 201 || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatalf("create with custom balance: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	_ = jsonUnmarshalForLLMModelTest(w, &created)
	profile, err := st.GetLLMProfile(created.ID)
	if err != nil || profile.BalanceURL != upstream.URL+"/billing" || profile.BalanceRemainingPath != "data.remaining" || profile.BalanceUnit != "credits" {
		t.Fatalf("stored custom balance: %+v, %v", profile, err)
	}

	w = customRequest(s, "POST", "/api/v1/admin/llm/models", fmt.Sprintf(`{"profile_id":%d,"provider":"custom","base_url":%q,"api_key":""}`, created.ID, base), "parent")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "a-model") || strings.Contains(w.Body.String(), "fixture-secret") {
		t.Fatalf("model discovery: %d %s", w.Code, w.Body.String())
	}
	if modelAuth != "Bearer fixture-secret-new-account" {
		t.Fatalf("model discovery did not reuse saved credential: %q", modelAuth)
	}
	w = customRequest(s, "POST", "/api/v1/admin/llm/models", `{"profile_id":null,"provider":"custom","base_url":`+fmt.Sprintf("%q", base)+`,"api_key":"new-secret"}`, "parent")
	if w.Code != 200 {
		t.Fatalf("unsaved model discovery: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, "POST", "/api/v1/admin/llm/models", fmt.Sprintf(`{"profile_id":%d,"provider":"custom","base_url":"http://127.0.0.1:20000/v1","api_key":""}`, created.ID), "parent")
	if w.Code != 400 {
		t.Fatalf("changed endpoint reused saved key: %d %s", w.Code, w.Body.String())
	}

	w = customRequest(s, "POST", fmt.Sprintf("/api/v1/admin/llm/profiles/%d/balance", created.ID), "", "parent")
	if w.Code != 200 {
		t.Fatalf("custom balance: %d %s", w.Code, w.Body.String())
	}
	text := w.Body.String()
	for _, expected := range []string{`"currency":"credits"`, `"total_balance":"8.5"`, `"limit_balance":"10"`, `"used_balance":"1.5"`, `"available":true`} {
		if !strings.Contains(text, expected) {
			t.Fatalf("custom balance missing %s: %s", expected, text)
		}
	}
	if balanceAuth != "Bearer fixture-secret-new-account" || strings.Contains(text, "fixture-secret") {
		t.Fatalf("credential handling failed: auth=%q body=%s", balanceAuth, text)
	}

	w = customRequest(s, "POST", "/api/v1/admin/llm/models", `{"provider":"custom","base_url":"http://127.0.0.1:19999/v1","api_key":"x"}`, "device")
	if w.Code != 401 {
		t.Fatalf("model discovery requires parent: %d", w.Code)
	}
}

func TestCustomBalanceRejectsCrossOriginTarget(t *testing.T) {
	s, _ := customServer(t)
	body := llmBody(t, map[string]any{"name": "跨域额度", "provider": "custom", "base_url": "http://127.0.0.1:19999/v1", "model": "m", "api_key": "x", "balance_url": "https://example.com/balance", "balance_remaining_path": "remaining"})
	w := customRequest(s, "POST", "/api/v1/admin/llm/profiles", body, "parent")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "相同协议和域名") {
		t.Fatalf("cross-origin balance accepted: %d %s", w.Code, w.Body.String())
	}
}

func jsonUnmarshalForLLMModelTest(w *httptest.ResponseRecorder, target any) error {
	return json.Unmarshal(w.Body.Bytes(), target)
}

func TestLLMSelectModelReusesProviderConfiguration(t *testing.T) {
	s, st := customServer(t)
	id := llmFixture(t, s, "http://127.0.0.1:19999/v1")
	for _, model := range []string{"model-b", "model-c"} {
		w := customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/llm/profiles/%d/model", id), fmt.Sprintf(`{"model":%q,"activate":true}`, model), "parent")
		if w.Code != 200 {
			t.Fatalf("select model %s: %d %s", model, w.Code, w.Body.String())
		}
		profile, err := st.GetLLMProfile(id)
		if err != nil || profile.Model != model || profile.APIKey != "fixture-secret-new-account" {
			t.Fatalf("model selection changed wrong fields: %+v, %v", profile, err)
		}
		profiles, _ := st.ListLLMProfiles()
		if len(profiles) != 1 {
			t.Fatalf("model selection duplicated provider: %+v", profiles)
		}
		if got := s.effectiveLLMOptions(); got.Model != model || got.ProfileID != id {
			t.Fatalf("active model not selected: %+v", got)
		}
	}
	s.cfg.DeepSeekAPIKey = "legacy-secret"
	w := customRequest(s, "PUT", "/api/v1/admin/llm/profiles/0/model", `{"model":"legacy-next","activate":true}`, "parent")
	if w.Code != 200 || st.GetSetting("deepseek_model") != "legacy-next" {
		t.Fatalf("legacy model selection failed: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, "PUT", fmt.Sprintf("/api/v1/admin/llm/profiles/%d/model", id), `{"model":""}`, "parent")
	if w.Code != 400 {
		t.Fatalf("empty model accepted: %d", w.Code)
	}
}
