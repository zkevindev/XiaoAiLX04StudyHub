package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestMathQuizAndAIGenerateAPI(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()

	// 1. Standard quiz respects difficulty and count
	w := customRequest(s, "GET", "/api/v1/math/quiz?grade=primary_low&difficulty=hard&count=6", "", "device")
	if w.Code != 200 {
		t.Fatalf("quiz status %d: %s", w.Code, w.Body.String())
	}
	var quizResp struct {
		Grade      string `json:"grade_level"`
		Difficulty string `json:"difficulty"`
		Source     string `json:"source"`
		Questions  []struct {
			Expression string   `json:"expression"`
			Answer     string   `json:"answer"`
			Options    []string `json:"options"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &quizResp); err != nil {
		t.Fatal(err)
	}
	if quizResp.Grade != "primary_low" || quizResp.Difficulty != "hard" || quizResp.Source != "standard" || len(quizResp.Questions) != 6 {
		t.Fatalf("unexpected quiz response: %+v", quizResp)
	}

	// 2. AI validates LLM output and sends only grade/difficulty/count.
	if _, err := st.AddMistake(store.Mistake{
		Subject:       "math",
		GradeLevel:    "primary_low",
		Question:      "17 + 8 = ?",
		UserAnswer:    "24",
		CorrectAnswer: "25",
	}); err != nil {
		t.Fatal(err)
	}

	var seenPrompt string
	mockLLM := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, m := range req.Messages {
			seenPrompt += m.Content + "\n"
		}
		reply := `{"questions":[` +
			`{"kind":"add","a":18,"b":7,"hint":"先凑成二十再加"},` +
			`{"kind":"sub","a":32,"b":9,"hint":"借一当十再减"},` +
			`{"kind":"mul","a":6,"b":4,"hint":"四六二十四"}` +
			`]}`
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": reply}}},
		})
	}))
	defer mockLLM.Close()

	if err := st.SetSettings(map[string]string{
		"deepseek_api_key":  "test-key",
		"deepseek_base_url": mockLLM.URL,
	}); err != nil {
		t.Fatal(err)
	}

	w = customRequest(s, "POST", "/api/v1/math/generate", `{"grade_level":"primary_low","difficulty":"standard","count":3}`, "device")
	if w.Code != 200 {
		t.Fatalf("generate status %d: %s", w.Code, w.Body.String())
	}
	var aiResp struct {
		Difficulty         string `json:"difficulty"`
		Source             string `json:"source"`
		MistakesConsidered int    `json:"mistakes_considered"`
		Questions          []struct {
			Expression string `json:"expression"`
			Answer     string `json:"answer"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &aiResp); err != nil {
		t.Fatal(err)
	}
	if aiResp.Source != "ai" || aiResp.Difficulty != "standard" || aiResp.MistakesConsidered != 0 || len(aiResp.Questions) != 3 {
		t.Fatalf("unexpected ai response: %+v", aiResp)
	}
	if strings.Contains(seenPrompt, "17 + 8 = ?") || strings.Contains(seenPrompt, "首次答案") {
		t.Fatal("AI generation must not send stored learning records")
	}
	if aiResp.Questions[0].Expression != "18 + 7 = ?" || aiResp.Questions[0].Answer != "25" {
		t.Fatalf("unexpected first AI question: %+v", aiResp.Questions[0])
	}

	// 3. Invalid count rejected
	if w := customRequest(s, "POST", "/api/v1/math/generate", `{"count":50}`, "device"); w.Code != 400 {
		t.Fatalf("expected 400 for count=50, got %d", w.Code)
	}

	// 4. Voice commands detect difficulty & AI intent
	cmd, _ := s.detectVoiceCommand("请AI出15道挑战口算题")
	if cmd == nil || cmd.Action != "open_math" || cmd.Count != 15 || cmd.Difficulty != "hard" || !cmd.AI {
		t.Fatalf("unexpected voice command: %+v", cmd)
	}
	cmd2, _ := s.detectVoiceCommand("来5道简单口算")
	if cmd2 == nil || cmd2.Action != "open_math" || cmd2.Count != 5 || cmd2.Difficulty != "easy" || cmd2.AI {
		t.Fatalf("unexpected voice command2: %+v", cmd2)
	}
}

func TestMathRequestValidationAndAuth(t *testing.T) {
	s, _ := customServer(t)
	for _, path := range []struct{ method, path string }{{"GET", "/api/v1/math/quiz"}, {"POST", "/api/v1/math/generate"}} {
		if w := customRequest(s, path.method, path.path, `{"count":3}`, ""); w.Code != 401 {
			t.Fatalf("unauthenticated %s: %d", path.path, w.Code)
		}
	}
	for _, body := range []string{
		`{}`, `{"count":0}`, `{"count":31}`, `{"count":3,"difficulty":"unknown"}`,
		`{"count":3,"grade_level":"invalid"}`, `{"count":3,"answer":"injected"}`,
		`{"count":3} {}`, `{"count":"3"}`, strings.Repeat(" ", 4100) + `{"count":3}`,
	} {
		if w := customRequest(s, "POST", "/api/v1/math/generate", body, "device"); w.Code != 400 {
			t.Fatalf("invalid request %q: %d", body[:min(80, len(body))], w.Code)
		}
	}
	if w := customRequest(s, "POST", "/api/v1/math/generate", `{"count":3}`, "device"); w.Code != 503 {
		t.Fatalf("missing AI configuration: %d", w.Code)
	}
}

func TestMathAIRepairProvenanceAndFailureRecovery(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	var content atomic.Value
	content.Store(`{"questions":[{"kind":"add","a":12,"b":8},{"kind":"sub","a":31,"b":6},{"kind":"mul","a":200,"b":300}]}`)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content.Load().(string)}}}})
	}))
	defer upstream.Close()
	if err := st.SetSettings(map[string]string{"deepseek_api_key": "test-key", "deepseek_base_url": upstream.URL}); err != nil {
		t.Fatal(err)
	}
	request := func() *httptest.ResponseRecorder {
		return customRequest(s, "POST", "/api/v1/math/generate", `{"grade_level":"primary_low","difficulty":"standard","count":3}`, "device")
	}
	w := request()
	var reply struct {
		Source    string `json:"source"`
		AI        int    `json:"ai_questions"`
		Regular   int    `json:"regular_questions"`
		Questions []any  `json:"questions"`
	}
	if w.Code != 200 {
		t.Fatalf("repair: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.Source != "ai" || reply.AI != 2 || reply.Regular != 1 || len(reply.Questions) != 3 {
		t.Fatalf("repair must disclose actual provenance: %+v", reply)
	}
	for _, broken := range []string{`{"questions":[{"kind":"mul","a":10000,"b":500}]}`, `not json`, `{"questions":[]}`} {
		content.Store(broken)
		if w := request(); w.Code != 502 {
			t.Fatalf("bad provider response should fail explicitly: %d %s", w.Code, w.Body.String())
		}
		if s.mathGenerating.Load() {
			t.Fatal("failed generation must release capacity")
		}
	}
	content.Store(`{"questions":[{"kind":"add","a":12,"b":8},{"kind":"sub","a":31,"b":6},{"kind":"mul","a":6,"b":8}]}`)
	if w := request(); w.Code != 200 {
		t.Fatalf("retry after provider failure: %d %s", w.Code, w.Body.String())
	}
}

func TestMathAIConcurrentRequestAndCancellation(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	entered, release := make(chan struct{}, 2), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"questions":[{"kind":"add","a":8,"b":6}]}`}}}})
	}))
	defer upstream.Close()
	defer close(release)
	if err := st.SetSettings(map[string]string{"deepseek_api_key": "test-key", "deepseek_base_url": upstream.URL}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := httptest.NewRequest("POST", "/api/v1/math/generate", strings.NewReader(`{"count":1}`)).WithContext(ctx)
	r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
	done := make(chan int, 1)
	go func() { w := httptest.NewRecorder(); s.Handler().ServeHTTP(w, r); done <- w.Code }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("AI request never started")
	}
	if w := customRequest(s, "POST", "/api/v1/math/generate", `{"count":1}`, "device"); w.Code != 429 {
		t.Fatalf("simultaneous generation should be bounded: %d", w.Code)
	}
	cancel()
	select {
	case code := <-done:
		if code != 502 {
			t.Fatalf("cancellation status %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled provider call did not return")
	}
	if s.mathGenerating.Load() {
		t.Fatal("cancellation must release generation capacity")
	}
}
