package voice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

func fakeVoiceServer(t *testing.T, handshake func(*http.Request) bool, serve func(*websocket.Conn)) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !handshake(r) {
			t.Error("unexpected provider credentials or configuration")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		serve(conn)
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}

func request(t *testing.T, conn *websocket.Conn) map[string]json.RawMessage {
	t.Helper()
	var got map[string]json.RawMessage
	if err := conn.ReadJSON(&got); err != nil {
		t.Error(err)
	}
	return got
}

func send(t *testing.T, conn *websocket.Conn, message string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		t.Error(err)
	}
}

func TestOpenAIRealtimeProtocol(t *testing.T) {
	upstream := fakeVoiceServer(t, func(r *http.Request) bool {
		return r.Header.Get("Authorization") == "Bearer fixture-key" && r.URL.Query().Get("model") == "fixture-model"
	}, func(conn *websocket.Conn) {
		setup := request(t, conn)
		if string(setup["type"]) != `"session.update"` || !strings.Contains(string(setup["session"]), `"turn_detection":null`) {
			t.Error("missing manual endpointing")
		}
		send(t, conn, `{"type":"session.updated"}`)
		for _, kind := range []string{"input_text", "output_text"} {
			history := request(t, conn)
			if string(history["type"]) != `"conversation.item.create"` || !strings.Contains(string(history["item"]), kind) {
				t.Errorf("missing history type %s", kind)
			}
		}
		pcm := request(t, conn)
		var audio []byte
		if err := json.Unmarshal(pcm["audio"], &audio); err != nil || len(audio) != 960 ||
			string(pcm["type"]) != `"input_audio_buffer.append"` {
			t.Error("expected upsampled 24 kHz PCM")
		}
		for _, kind := range []string{`"input_audio_buffer.commit"`, `"response.create"`} {
			if got := string(request(t, conn)["type"]); got != kind {
				t.Errorf("wanted %s, got %s", kind, got)
			}
		}
		// Input transcription can complete after the final model audio.
		send(t, conn, `{"type":"response.output_audio.delta","delta":"EwAUAA=="}`)
		send(t, conn, `{"type":"response.output_audio_transcript.done","transcript":"你好"}`)
		send(t, conn, `{"type":"response.done","response":{"id":"fixture-response","status":"completed","usage":{"input_tokens":40,"output_tokens":24,"input_token_details":{"text_tokens":20,"audio_tokens":20,"cached_tokens":12,"cached_tokens_details":{"text_tokens":12}},"output_token_details":{"audio_tokens":24}}}}`)
		send(t, conn, `{"type":"conversation.item.input_audio_transcription.completed","item_id":"fixture-input","transcript":"在吗","usage":{"type":"tokens","input_tokens":20,"output_tokens":3}}`)
	})
	p := OpenAI{Key: "fixture-key", Model: "fixture-model", Voice: "marin", endpoint: upstream}
	usage := verifyVoiceOutput(t, p, []Event{
		{PCM: []byte{0x13, 0, 0x14, 0}},
		{Role: "assistant", Text: "你好", Final: true},
		{Role: "user", Text: "在吗", Final: true},
	})
	if gen := usage.Generation; gen == nil || gen.ID != "fixture-response" || value(gen.Input) != 40 ||
		gen.CachedDetails["text"] != 12 || gen.OutputDetails["audio"] != 24 {
		t.Fatalf("unexpected generation usage: %+v", gen)
	}
	if asr := usage.Transcription; asr == nil || asr.Tokens == nil || asr.Tokens.ID != "fixture-input" || value(asr.Tokens.Output) != 3 {
		t.Fatalf("unexpected transcript usage: %+v", asr)
	}
}

func TestGeminiLiveProtocol(t *testing.T) {
	upstream := fakeVoiceServer(t, func(r *http.Request) bool {
		return r.Header.Get("X-Goog-Api-Key") == "fixture-key" && r.URL.RawQuery == ""
	}, func(conn *websocket.Conn) {
		setup := string(request(t, conn)["setup"])
		for _, expected := range []string{`"model":"models/fixture-model"`, `"disabled":true`, `"initialHistoryInClientContent":true`, `"inputAudioTranscription":{}`} {
			if !strings.Contains(setup, expected) {
				t.Errorf("Gemini setup missing %s", expected)
			}
		}
		send(t, conn, `{"setupComplete":{}}`)
		if history := string(request(t, conn)["clientContent"]); !strings.Contains(history, `"role":"model"`) {
			t.Error("assistant history not mapped")
		}
		if frame := string(request(t, conn)["realtimeInput"]); !strings.Contains(frame, `"activityStart":{}`) {
			t.Error("missing activity start")
		}
		if frame := string(request(t, conn)["realtimeInput"]); !strings.Contains(frame, `"mimeType":"audio/pcm;rate=16000"`) ||
			!strings.Contains(frame, base64.StdEncoding.EncodeToString(make([]byte, 640))) {
			t.Error("expected 16 kHz PCM")
		}
		if frame := string(request(t, conn)["realtimeInput"]); !strings.Contains(frame, `"activityEnd":{}`) {
			t.Error("missing activity end")
		}
		send(t, conn, `{"serverContent":{"inputTranscription":{"text":"在吗"}}}`)
		send(t, conn, `{"usageMetadata":{"promptTokenCount":160,"responseTokenCount":0}}`)
		send(t, conn, `{"serverContent":{"modelTurn":{"parts":[{"inlineData":{"data":"EwAUAA==","mimeType":"audio/pcm;rate=24000"}}]}}}`)
		send(t, conn, `{"serverContent":{"outputTranscription":{"text":"你好"},"turnComplete":true}}`)
		send(t, conn, `{"usageMetadata":{"promptTokenCount":160,"responseTokenCount":25,"promptTokensDetails":[{"modality":"AUDIO","tokenCount":120},{"modality":"TEXT","tokenCount":40}],"responseTokensDetails":[{"modality":"AUDIO","tokenCount":25}]}}`)
	})
	p := Gemini{Key: "fixture-key", Model: "fixture-model", endpoint: upstream}
	usage := verifyVoiceOutput(t, p, []Event{
		{Role: "user", Text: "在吗"},
		{PCM: []byte{0x13, 0, 0x14, 0}},
		{Role: "assistant", Text: "你好"},
	})
	if gen := usage.Generation; gen == nil || value(gen.Input) != 160 || value(gen.Output) != 25 ||
		gen.InputDetails["audio"] != 120 || gen.OutputDetails["audio"] != 25 {
		t.Fatalf("unexpected generation usage: %+v", gen)
	}
}

func verifyVoiceOutput(t *testing.T, provider LiveProvider, want []Event) Usage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan []byte, 1)
	input <- make([]byte, 640)
	close(input)
	history := []llm.ChatTurn{{Role: "user", Content: "上一题"}, {Role: "assistant", Content: "正确"}}
	var events []Event
	var usage Usage
	err := provider.Run(ctx, "fixture prompt", history, input, func(event Event) error {
		if event.Usage != nil {
			usage.Merge(*event.Usage)
			return nil
		}
		events = append(events, event)
		return nil
	})
	if err != nil || !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, err = %v, want %#v", events, err, want)
	}
	return usage
}
