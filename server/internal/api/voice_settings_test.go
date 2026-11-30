package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/voice"
)

func TestVoiceAdminSettingsAndIsolation(t *testing.T) {
	s, _ := customServer(t)
	s.cfg.VoiceProvider = "moss"
	s.cfg.VoiceMOSSKey, s.cfg.VoiceMOSSModel = "fixture-moss-key", "moss-live-1.0"
	const settings, browser = "/api/v1/admin/voice", "/api/v1/admin/ws/voice"
	for _, p := range []string{settings, browser, settings + "/default", settings + "/providers/openai"} {
		method := http.MethodGet
		if strings.Count(p, "/") > 4 && !strings.Contains(p, "/ws/") {
			method = http.MethodPut
		}
		for _, who := range []string{"", "device"} {
			if w := customRequest(s, method, p, "{}", who); w.Code != 401 {
				t.Fatalf("%s %s with %q: %d", method, p, who, w.Code)
			}
		}
	}
	save := func(key, model, want string) {
		t.Helper()
		w := customRequest(s, http.MethodPut, settings+"/providers/openai",
			llmBody(t, map[string]any{"model": model, "voice": "marin", "api_key": key}), "parent")
		if w.Code != 200 || strings.Contains(w.Body.String(), want) {
			t.Fatalf("save response %d: %s", w.Code, w.Body.String())
		}
	}
	save("fixture-openai-secret", "test-realtime", "fixture-openai-secret")
	save("", "test-realtime-next", "fixture-openai-secret")
	for _, endpoint := range []string{settings, "/api/v1/admin/settings"} {
		w := customRequest(s, http.MethodGet, endpoint, "", "parent")
		if w.Code != 200 || strings.Contains(w.Body.String(), "fixture-") || strings.Contains(w.Body.String(), "voice_openai_api_key") {
			t.Fatalf("%s leaked credentials: %d %s", endpoint, w.Code, w.Body.String())
		}
	}
	p, err := s.liveVoiceProvider("openai")
	if got, ok := p.(voice.OpenAI); !ok || err != nil || got.Key != "fixture-openai-secret" || got.Model != "test-realtime-next" || got.Voice != "marin" {
		t.Fatalf("OpenAI saved config not loaded: %v", err)
	}
	if p, err := s.liveVoiceProvider(""); err != nil {
		t.Fatal(err)
	} else if _, ok := p.(voice.MOSS); !ok {
		t.Fatalf("saving provider settings changed the default to %T", p)
	}
	w := customRequest(s, http.MethodPut, settings+"/default", `{"provider":"openai"}`, "parent")
	var snapshot voiceSettings
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &snapshot) != nil || snapshot.Default != "openai" {
		t.Fatalf("default not persisted: %d %s", w.Code, w.Body.String())
	}
	// A browser session may choose a saved vendor independently of the device default.
	bad := customRequest(s, http.MethodGet, browser+"?provider=not-a-vendor", "", "parent")
	if bad.Code != 503 || !strings.Contains(bad.Body.String(), "有效") {
		t.Fatalf("invalid browser vendor accepted: %d %s", bad.Code, bad.Body.String())
	}
}
