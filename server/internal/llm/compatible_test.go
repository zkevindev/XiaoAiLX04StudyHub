package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompatibleStreamingReportsCaptionBeforeCompletion(t *testing.T) {
	firstCaption := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Stream        bool `json:"stream"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !payload.Stream || !payload.StreamOptions.IncludeUsage {
			t.Errorf("expected streaming with metering: %+v (%v)", payload, err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-firstCaption:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"呀\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2},\"choices\":[]}\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var updates []string
	var usage Usage
	opts := Options{BaseURL: upstream.URL, APIKey: "fixture", Provider: "deepseek", Model: "fixture", OnUsage: func(u Usage) { usage = u }}
	opts.OnText = func(text string) error {
		updates = append(updates, text)
		if len(updates) == 1 {
			close(firstCaption)
		}
		return nil
	}
	answer, err := NewClient().callChat(ctx, opts, []chatMessage{{Role: "user", Content: "你好"}}, .6, 100)
	if err != nil || answer != "你好呀" || strings.Join(updates, "|") != "你好|你好呀" ||
		!usage.TokensKnown || usage.TotalTokens != 12 || usage.Status != "success" {
		t.Fatalf("answer %q, updates %v, usage %+v, error %v", answer, updates, usage, err)
	}
}

func TestCompatibleStreamingOptInByProvider(t *testing.T) {
	for _, tc := range []struct {
		provider     string
		alwaysStream bool
		includeUsage bool
	}{
		{"", true, true},
		{"openai", true, true},
		{"deepseek", true, true},
		{"qwen", true, true},
		{"kimi", false, true},
		{"doubao", false, true},
		{"zhipu", false, false},
		{"siliconflow", false, false},
		{"custom", false, false},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			for _, mode := range []struct {
				name   string
				optIn  bool
				onText bool
			}{
				{"ordinary", false, true},
				{"compatible_stream", true, true},
				{"no_consumer", true, false},
			} {
				t.Run(mode.name, func(t *testing.T) {
					wantStream := mode.onText && (tc.alwaysStream || mode.optIn)
					opts := Options{BaseURL: "https://fixture.example", APIKey: "fixture", Provider: tc.provider, StreamCompatible: mode.optIn}
					var updates []string
					if mode.onText {
						opts.OnText = func(text string) error {
							updates = append(updates, text)
							return nil
						}
					}
					var usage Usage
					opts.OnUsage = func(u Usage) { usage = u }
					client := &Client{httpClient: &http.Client{Transport: probeTestTransport(func(r *http.Request) (*http.Response, error) {
						var payload struct {
							Stream        bool            `json:"stream"`
							StreamOptions map[string]bool `json:"stream_options"`
						}
						if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
							t.Fatal(err)
						}
						if payload.Stream != wantStream || (payload.StreamOptions != nil) != (wantStream && tc.includeUsage) ||
							(payload.StreamOptions != nil && !payload.StreamOptions["include_usage"]) {
							t.Fatalf("wrong streaming payload %+v", payload)
						}
						contentType := "application/json"
						body := `{"choices":[{"message":{"content":"你好。"}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`
						if wantStream {
							contentType = "text/event-stream; charset=utf-8"
							body = "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n" +
								"data: {\"choices\":[{\"delta\":{\"content\":\"。\"},\"finish_reason\":\"stop\"}]}\n\n" +
								"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n"
						}
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}},
							Body: io.NopCloser(strings.NewReader(body))}, nil
					})}}
					answer, err := client.callChat(context.Background(), opts, []chatMessage{{Role: "user", Content: "你好"}}, .5, 100)
					if err != nil || answer != "你好。" || usage.Status != "success" || !usage.TokensKnown || usage.TotalTokens != 7 {
						t.Fatalf("answer %q, usage %+v, error %v", answer, usage, err)
					}
					wantUpdates := ""
					if wantStream {
						wantUpdates = "你好|你好。"
					}
					if strings.Join(updates, "|") != wantUpdates {
						t.Fatalf("got updates %v, want %q", updates, wantUpdates)
					}
				})
			}
		})
	}
}

func TestCompatibleStreamingFallbackOnlyOnUnbilledStreamRejection(t *testing.T) {
	const success = `{"choices":[{"message":{"content":"完整答复"}}],"usage":{"prompt_tokens":8,"completion_tokens":3}}`
	const rejection = `{"error":{"param":"stream","code":"unsupported_parameter"}}`
	for _, tc := range []struct {
		name, provider string
		status         int
		body           string
		retry, wantErr bool
	}{
		{"successful_json", "custom", http.StatusOK, success, false, false},
		{"explicit_rejection", "custom", http.StatusBadRequest, rejection, true, false},
		{"explicit_validation_rejection", "zhipu", http.StatusUnprocessableEntity, rejection, true, false},
		{"existing_provider", "openai", http.StatusBadRequest, rejection, false, true},
		{"unrelated_parameter", "custom", http.StatusBadRequest, `{"error":{"param":"model","code":"unsupported_parameter"}}`, false, true},
		{"usage_present", "custom", http.StatusBadRequest, `{"error":{"param":"stream","code":"unsupported_parameter"},"usage":{"prompt_tokens":8,"completion_tokens":0}}`, false, true},
		{"provider_outage", "custom", http.StatusServiceUnavailable, rejection, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requestCount := 0
			client := &Client{httpClient: &http.Client{Transport: probeTestTransport(func(r *http.Request) (*http.Response, error) {
				requestCount++
				var payload map[string]any
				err := json.NewDecoder(r.Body).Decode(&payload)
				if err != nil {
					t.Fatal(err)
				}
				code, body := tc.status, tc.body
				if requestCount == 1 {
					if payload["stream"] != true {
						t.Fatalf("first attempt should request a stream: %v", payload)
					}
				} else {
					if payload["stream"] != nil || payload["stream_options"] != nil {
						t.Fatalf("fallback retained streaming parameters: %v", payload)
					}
					code, body = http.StatusOK, success
				}
				return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			var usage []Usage
			opts := Options{
				BaseURL: "https://fixture.example", APIKey: "fixture", Provider: tc.provider, StreamCompatible: true,
				OnUsage: func(u Usage) { usage = append(usage, u) },
				OnText: func(text string) error {
					t.Fatalf("unexpected streaming update %q", text)
					return nil
				},
			}
			answer, err := client.callChat(context.Background(), opts, []chatMessage{{Role: "user", Content: "你好"}}, .5, 100)
			wantRequests := 1
			if tc.retry {
				wantRequests++
			}
			if requestCount != wantRequests || (err != nil) != tc.wantErr || len(usage) != 1 {
				t.Fatalf("got %d requests, answer %q, %d usage entries, error %v", requestCount, answer, len(usage), err)
			}
			if !tc.wantErr && (answer != "完整答复" || usage[0].Status != "success" || usage[0].TotalTokens != 11) {
				t.Fatalf("answer %q, usage %+v", answer, usage[0])
			}
		})
	}
}

func TestCompatibleUsageAndSafeErrors(t *testing.T) {
	cases := []struct {
		name, body                   string
		code                         int
		known                        bool
		input, output, total, cached int64
		wantErr                      bool
	}{
		{"deepseek-cache", `{"choices":[{"message":{"role":"assistant","content":"你好"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,"prompt_cache_hit_tokens":7}}`, 200, true, 10, 5, 15, 7, false},
		{"openai-cache", `{"choices":[{"message":{"content":"你好"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":8}}}`, 200, true, 10, 5, 15, 8, false},
		{"kimi-choice-cache", `{"model":"example","choices":[{"message":{"content":"你好"},"usage":{"cached_tokens":6}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`, 200, true, 10, 5, 15, 6, false},
		{"input-details-cache", `{"choices":[{"message":{"content":"你好"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"input_tokens_details":{"cached_tokens":4}}}`, 200, true, 10, 5, 15, 4, false},
		{"zero-is-known", `{"choices":[{"message":{"content":"你好"}}],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`, 200, true, 0, 0, 0, 0, false},
		{"missing-is-unknown", `{"choices":[{"message":{"content":"你好"}}]}`, 200, false, 0, 0, 0, 0, false},
		{"partial-is-unknown", `{"choices":[{"message":{"content":"你好"}}],"usage":{"prompt_tokens":9}}`, 200, false, 9, 0, 9, 0, false},
		{"upstream-error-secret", `{"error":{"message":"sk-secret-privatechildtext https://secret.example"}}`, 401, false, 0, 0, 0, 0, true},
		{"broken-body", `sk-secret-privatechildtext`, 502, false, 0, 0, 0, 0, true},
		{"empty", `{"choices":[],"usage":{"prompt_tokens":2,"completion_tokens":1}}`, 200, true, 2, 1, 3, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("path %s", r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer sk-secret" {
					t.Error("missingauth")
				}
				w.WriteHeader(tc.code)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			var usages []Usage
			opts := Options{BaseURL: srv.URL + "/v1", APIKey: "sk-secret", Model: "example", Provider: "custom", ProfileID: 7, Purpose: "math_generate", OnUsage: func(u Usage) { usages = append(usages, u) }}
			answer, err := NewClient().callChat(context.Background(), opts, []chatMessage{{Role: "user", Content: "privatechildtext"}}, 0.3, 20)
			if (err != nil) != tc.wantErr {
				t.Fatalf("answer=%q err=%v", answer, err)
			}
			if err != nil && (strings.Contains(err.Error(), "sk-secret") || strings.Contains(err.Error(), "privatechildtext") || strings.Contains(err.Error(), "https://")) {
				t.Fatalf("unsafe error: %v", err)
			}
			if len(usages) != 1 {
				t.Fatalf("usagecount %d", len(usages))
			}
			u := usages[0]
			if u.TokensKnown != tc.known || u.PromptTokens != tc.input || u.CompletionTokens != tc.output || u.TotalTokens != tc.total || u.CachedTokens != tc.cached {
				t.Fatalf("usage %+v", u)
			}
			wantStatus := "success"
			if tc.wantErr {
				wantStatus = "error"
			}
			if u.Status != wantStatus || u.HTTPStatus != tc.code || u.ProfileID != 7 || u.Provider != "custom" || u.Model != "example" || u.Purpose != "math_generate" || u.StartedAt.IsZero() || u.DurationMS < 0 {
				t.Fatalf("metadata %+v", u)
			}
		})
	}
}
func TestCompatibleCancellationValidationAndRedirect(t *testing.T) {
	var count int
	opts := Options{APIKey: "", OnUsage: func(Usage) { count++ }}
	if _, err := NewClient().TestConnection(context.Background(), opts); err == nil || count != 0 {
		t.Fatalf("missing credential recorded call %d %v", count, err)
	}
	var gotAuth string
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer final.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	var u Usage
	opts = Options{APIKey: "secret", BaseURL: redirect.URL, OnUsage: func(v Usage) { u = v; count++ }}
	if _, err := NewClient().TestConnection(context.Background(), opts); err == nil || gotAuth != "" || u.HTTPStatus != 307 || u.Status != "error" {
		t.Fatalf("redirect was followed/authleaked %q %+v %v", gotAuth, u, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opts.BaseURL = final.URL
	before := count
	if _, err := NewClient().TestConnection(ctx, opts); err != context.Canceled || count != before {
		t.Fatalf("preflight cancellation counted a call %d %d %v", before, count, err)
	}
	started := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(60 * time.Millisecond)
		w.Write([]byte(`{"choices":[]}`))
	}))
	defer slow.Close()
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	go func() { <-started; cancel() }()
	opts.BaseURL = slow.URL
	if _, err := NewClient().TestConnection(ctx, opts); err != context.Canceled || u.Status != "cancelled" || u.TokensKnown || count != before+1 {
		t.Fatalf("inflightcancel metadata %+v %d %v", u, count, err)
	}
}
func TestCompatibleProviderPayloadsAndConnectionPurpose(t *testing.T) {
	for _, provider := range []string{"openai", "qwen", "custom"} {
		t.Run(provider, func(t *testing.T) {
			var payload map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewDecoder(r.Body).Decode(&payload)
				w.Write([]byte(`{"choices":[{"message":{"content":"连接成功"}}]}`))
			}))
			defer srv.Close()
			var usage Usage
			_, err := NewClient().TestConnection(context.Background(), Options{APIKey: "fixture", BaseURL: srv.URL, Model: "gpt-5", Provider: provider, OnUsage: func(u Usage) { usage = u }})
			if err != nil {
				t.Fatal(err)
			}
			if usage.Purpose != "connection_test" {
				t.Fatal(usage)
			}
			if provider == "openai" {
				if _, ok := payload["temperature"]; ok {
					t.Fatal("reasoningtemperature")
				}
				if _, ok := payload["max_tokens"]; ok {
					t.Fatal("reasoningmax_tokens")
				}
				if payload["max_completion_tokens"] != float64(256) {
					t.Fatal(payload)
				}
			}
			if provider == "qwen" && payload["enable_thinking"] != false {
				t.Fatal(payload)
			}
		})
	}
}

func TestConnectionValidatesCompletionWithoutRequiringText(t *testing.T) {
	const reasoningOnly = `{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"thinking"},"finish_reason":"length"}],"usage":{"prompt_tokens":9,"completion_tokens":32}}`
	const noUsage = `{"choices":[{"message":{"role":"assistant","content":null},"finish_reason":"length"}]}`
	cases := []struct {
		name       string
		body       string
		httpStatus int
		wantStatus string
	}{
		{"reasoning only", reasoningOnly, http.StatusOK, "success"},
		{"null content and no usage", noUsage, http.StatusOK, "success"},
		{"HTTP 200 with upstream error", `{"choices":[{"message":{"content":""}}],"error":{"message":"fixture-error"}}`, http.StatusOK, "error"},
		{"missing choice", `{"choices":[]}`, http.StatusOK, "error"},
		{"missing message", `{"choices":[{}]}`, http.StatusOK, "error"},
		{"invalid JSON", `<html>gateway error</html>`, http.StatusOK, "error"},
		{"unexpected HTTP status", reasoningOnly, http.StatusAccepted, "error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := NewClient()
			client.httpClient.Transport = probeTestTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.httpStatus, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			var usage Usage
			opts := Options{APIKey: "fixture", BaseURL: "https://gateway.example/v1", Provider: "custom", OnUsage: func(u Usage) { usage = u }}
			answer, err := client.TestConnection(context.Background(), opts)
			if (err == nil) != (tc.wantStatus == "success") || answer != "" {
				t.Fatalf("probe answer=%q err=%v, want status %q", answer, err, tc.wantStatus)
			}
			if usage.Status != tc.wantStatus || usage.HTTPStatus != tc.httpStatus {
				t.Fatalf("probe usage %+v, want status %q and HTTP %d", usage, tc.wantStatus, tc.httpStatus)
			}
			if tc.wantStatus == "success" {
				if _, err := client.Playground(context.Background(), opts, nil, "你好"); err == nil || usage.Status != "error" {
					t.Fatalf("chat accepted empty text: usage=%+v err=%v", usage, err)
				}
			}
		})
	}
}

func TestCompatibleTimeoutIsErrorNotCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(60 * time.Millisecond)
		w.Write([]byte(`{"choices":[{"message":{"content":"too late"}}]}`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	var usage Usage
	_, err := NewClient().TestConnection(ctx, Options{APIKey: "fixture", BaseURL: srv.URL, OnUsage: func(u Usage) { usage = u }})
	if err != context.DeadlineExceeded || usage.Status != "error" {
		t.Fatalf("timeout %v %+v", err, usage)
	}
}

func TestKimiK26InstantParametersAndActualModelAccounting(t *testing.T) {
	var payload map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&payload)
		w.Write([]byte(`{"model":"kimi-k2.6-actual","choices":[{"message":{"content":"连接成功"}}],"usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13,"cached_tokens":6}}`))
	}))
	defer srv.Close()
	var usage Usage
	_, err := NewClient().TestConnection(context.Background(), Options{APIKey: "fixture", BaseURL: srv.URL, Provider: "kimi", Model: "kimi-k2.6", OnUsage: func(u Usage) { usage = u }})
	if err != nil {
		t.Fatal(err)
	}
	thinking, ok := payload["thinking"].(map[string]any)
	if !ok || thinking["type"] != "disabled" {
		t.Fatal(payload)
	}
	if _, ok := payload["temperature"]; ok {
		t.Fatal("K2.6 has fixed provider temperature")
	}
	if usage.Model != "kimi-k2.6-actual" || !usage.TokensKnown || usage.CachedTokens != 6 || usage.TotalTokens != 13 {
		t.Fatal(usage)
	}
}

type probeTestTransport func(*http.Request) (*http.Response, error)

func (f probeTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDeepSeekV4DisablesThinkingOnlyForOfficialProbes(t *testing.T) {
	cases := []struct {
		name, baseURL, model string
		playground           bool
		wantDisabled         bool
	}{
		{"pro probe", "https://api.deepseek.com/v1", "deepseek-v4-pro", false, true},
		{"flash probe", "https://api.deepseek.com", "deepseek-flash", false, true},
		{"playground", "https://api.deepseek.com/v1", "deepseek-v4-pro", true, false},
		{"compatible gateway", "https://gateway.example/v1", "deepseek-v4-pro", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient()
			c.httpClient.Transport = probeTestTransport(func(r *http.Request) (*http.Response, error) {
				var payload struct {
					Thinking *struct {
						Type string `json:"type"`
					} `json:"thinking"`
					MaxTokens int `json:"max_tokens"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if tc.wantDisabled {
					if payload.Thinking == nil || payload.Thinking.Type != "disabled" || payload.MaxTokens != 32 {
						t.Fatalf("expected a short probe without reasoning, got %+v", payload)
					}
				} else if payload.Thinking != nil {
					t.Fatal("unexpected thinking override")
				}
				body := io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"连接成功"}}]}`))
				return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
			})
			opts := Options{BaseURL: tc.baseURL, Model: tc.model, Provider: "deepseek", APIKey: "fixture"}
			var err error
			if tc.playground {
				_, err = c.Playground(context.Background(), opts, nil, "你好")
			} else {
				_, err = c.TestConnection(context.Background(), opts)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
