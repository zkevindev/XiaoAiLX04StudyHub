package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/weather"
)

type weatherAnswerFunc func(context.Context, weather.Question) (string, error)

func (f weatherAnswerFunc) Answer(ctx context.Context, query weather.Question) (string, error) {
	return f(ctx, query)
}

func TestWeatherChatUsesSelectedModelWithWeatherData(t *testing.T) {
	s, st := customServer(t)
	type modelRequest struct {
		Model    string         `json:"model"`
		Messages []llm.ChatTurn `json:"messages"`
	}
	calls := make(chan modelRequest, 8)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body modelRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture-secret-new-account" {
			t.Error("weather request did not use the configured channel")
		}
		calls <- body
		reply := "模型整理的天气回复"
		if strings.Contains(body.Messages[0].Content, "查询状态：缺少城市") {
			reply = "模型追问：请告诉我城市。"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
	}))
	defer upstream.Close()
	profileID := llmFixture(t, s, upstream.URL+"/v1")
	activate := customRequest(s, http.MethodPut, "/api/v1/admin/llm/active", llmBody(t, map[string]any{"profile_id": profileID}), "parent")
	if activate.Code != http.StatusOK {
		t.Fatal(activate.Body.String())
	}
	var got []weather.Question
	s.weather = weatherAnswerFunc(func(_ context.Context, query weather.Question) (string, error) {
		got = append(got, query)
		return "杭州，晴朗，约 21 摄氏度。", nil
	})
	w := customRequest(s, http.MethodPost, "/api/v1/admin/llm/chat", `{"messages":[{"role":"user","content":"帮我查一下最近3天的天气"}]}`, "parent")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "模型追问") || len(got) != 0 || len(calls) != 1 {
		t.Fatalf("missing city: %d %s", w.Code, w.Body.String())
	}
	<-calls
	w = customRequest(s, http.MethodPost, "/api/v1/admin/llm/chat", `{"model":"selected-weather-model","messages":[{"role":"user","content":"最近3天天气怎么样"},{"role":"assistant","content":"模型追问：请告诉我城市。"},{"role":"user","content":"杭州市"}]}`, "parent")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"source":"model"`) || !strings.Contains(w.Body.String(), `"data_source":"open-meteo"`) || !strings.Contains(w.Body.String(), "模型整理的天气回复") || len(got) != 1 ||
		got[0] != (weather.Question{Place: "杭州", Day: weather.DayBeforeYesterday, Days: 3}) || len(calls) != 1 {
		t.Fatalf("clarified forecast: %d %s %v", w.Code, w.Body.String(), got)
	}
	call := <-calls
	if call.Model != "selected-weather-model" || len(call.Messages) != 2 ||
		call.Messages[1].Content != "杭州市" || !strings.Contains(call.Messages[0].Content, "21 摄氏度") {
		t.Fatalf("model request = %+v", call)
	}
	w = customRequest(s, http.MethodPost, "/api/v1/chat/ask", `{"text":"杭州天气如何"}`, "device")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "audio_url") || !strings.Contains(w.Body.String(), "模型整理的天气回复") {
		t.Fatalf("device chat: %d %s", w.Code, w.Body.String())
	}
	w = customRequest(s, http.MethodPost, "/api/v1/chat/ask", `{"text":"明天呢？"}`, "device")
	if w.Code != http.StatusOK || len(got) != 3 || got[2] != (weather.Question{Place: "杭州", Day: weather.Tomorrow}) || len(calls) != 2 {
		t.Fatalf("weather follow-up: %d %s %v", w.Code, w.Body.String(), got)
	}
	if (<-calls).Model != "test-model" || (<-calls).Model != "test-model" {
		t.Fatal("device chat did not use the active model")
	}
	usage, err := st.SummarizeLLMUsage(1, time.Now())
	if err != nil || usage.Totals.Calls != 4 {
		t.Fatalf("weather should record all model calls: %+v %v", usage.Totals, err)
	}
	logs := customRequest(s, http.MethodGet, "/api/v1/admin/llm/logs?purpose=weather_summary", "", "parent")
	if logs.Code != http.StatusOK || !strings.Contains(logs.Body.String(), `"total":4`) {
		t.Fatalf("weather model calls missing from logs: %s", logs.Body.String())
	}
}

func TestWeatherVoiceAskAndWeatherErrors(t *testing.T) {
	s, st := customServer(t)
	s.weather = weatherAnswerFunc(func(_ context.Context, query weather.Question) (string, error) {
		switch query.Place {
		case "杭州", "广州":
			return "杭州，天气晴朗。", nil
		case "未知城":
			return "", weather.ErrUnknownPlace
		default:
			return "", errors.New("private upstream address")
		}
	})
	var transcript atomic.Value
	transcript.Store("杭州今天天气怎么样")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/audio/transcriptions") {
			_ = json.NewEncoder(w).Encode(map[string]string{"text": transcript.Load().(string)})
			return
		}
		data, _ := io.ReadAll(r.Body)
		reply := "模型回答"
		switch {
		case strings.Contains(string(data), "广州天气"):
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"error":{"message":"provider private detail"}}`)
			return
		case strings.Contains(string(data), "未找到匹配的城市"):
			reply = "模型回答：没有找到该城市。"
		case strings.Contains(string(data), "以下是本次查到的学习数据"):
			reply = "模型根据学习数据回答"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
	}))
	defer upstream.Close()
	s.asr = asr.NewClient()
	s.cfg.ASRBaseURL = upstream.URL
	profileID := llmFixture(t, s, upstream.URL+"/v1")
	activate := customRequest(s, http.MethodPut, "/api/v1/admin/llm/active", llmBody(t, map[string]any{"profile_id": profileID}), "parent")
	if activate.Code != http.StatusOK {
		t.Fatal(activate.Body.String())
	}
	if _, err := st.CreateTodo(store.Todo{Title: "语文朗读"}); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("audio", "fixture.wav")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(part, "test audio")
	form.Close()
	ask := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/voice/ask", bytes.NewReader(body.Bytes()))
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("X-Device-Token", s.cfg.DeviceToken)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	rec := ask()
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "transcript") || !strings.Contains(rec.Body.String(), `"data_source":"open-meteo"`) || !strings.Contains(rec.Body.String(), "模型回答") {
		t.Fatalf("voice response: %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct{ text, answer string }{
		{"英语怎么说蝴蝶", "模型回答"},
		{"今天还有什么作业", "模型根据学习数据回答"},
		{"口算是什么", "模型回答"},
	} {
		transcript.Store(tc.text)
		rec = ask()
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"command"`) || !strings.Contains(rec.Body.String(), tc.answer) {
			t.Fatalf("voice question %q: %d %s", tc.text, rec.Code, rec.Body.String())
		}
	}
	transcript.Store("打开英语词卡")
	if rec = ask(); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"action":"open_english"`) {
		t.Fatalf("device action: %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		question, text string
		status         int
	}{
		{"未知城天气", "没有找到", http.StatusOK},
		{"上海天气", "天气服务暂时不可用", http.StatusBadGateway},
		{"天气和气候有什么区别？", "模型回答", http.StatusOK},
		{"广州天气", "HTTP 404", http.StatusBadGateway},
	} {
		res := customRequest(s, http.MethodPost, "/api/v1/chat/ask", llmBody(t, map[string]any{"text": tc.question}), "device")
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.text) || strings.Contains(res.Body.String(), "private upstream") || strings.Contains(res.Body.String(), "provider private") {
			t.Fatalf("%q: %d %s", tc.question, res.Code, res.Body.String())
		}
	}
}
