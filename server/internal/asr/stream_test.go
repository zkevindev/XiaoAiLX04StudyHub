package asr

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type testTranscript struct {
	text string
	err  error
}

func TestTranscribeStreamUploadPreviewsAndAuthoritativeFinal(t *testing.T) {
	secondStarted := make(chan struct{})
	secondCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer fixture-upload" {
			t.Errorf("unexpected ASR upload request: %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("read ASR fixture multipart file: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		wav, err := io.ReadAll(file)
		if err != nil || len(wav) < 44 || string(wav[:4]) != "RIFF" || header.Filename != "speech.wav" {
			t.Errorf("invalid ASR fixture WAV: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch len(wav[44:]) {
		case firstPreviewBytes:
			_ = json.NewEncoder(w).Encode(map[string]string{"text": "杭州"})
		case firstPreviewBytes + nextPreviewBytes:
			close(secondStarted)
			<-r.Context().Done()
			close(secondCanceled)
		case firstPreviewBytes + nextPreviewBytes + 640:
			if binary.LittleEndian.Uint32(wav[40:44]) != uint32(len(wav)-44) || !bytes.Equal(wav[len(wav)-640:], bytes.Repeat([]byte{0x27}, 640)) {
				t.Error("final upload did not carry the complete turn")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"text": "杭州的天气怎么样？"})
		default:
			t.Errorf("unexpected ASR audio length: %d", len(wav)-44)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan []byte, 3)
	captions := make(chan string, 2)
	result := make(chan testTranscript, 1)
	go func() {
		text, err := NewClient().TranscribeStream(ctx, Options{
			BaseURL: server.URL + "/v1", APIKey: "fixture-upload", RealtimeAPIKey: "fixture-realtime",
		}, input, func(text string) error {
			captions <- text
			return nil
		})
		result <- testTranscript{text, err}
	}()
	input <- make([]byte, firstPreviewBytes)
	select {
	case got := <-captions:
		if got != "杭州" {
			t.Fatalf("unexpected provisional transcript: %q", got)
		}
	case <-ctx.Done():
		t.Fatal("did not receive a provisional transcript while input remained open")
	}
	input <- make([]byte, nextPreviewBytes)
	select {
	case <-secondStarted:
	case <-ctx.Done():
		t.Fatal("next preview did not start")
	}
	input <- bytes.Repeat([]byte{0x27}, 640)
	close(input)
	select {
	case got := <-result:
		if got.err != nil || got.text != "杭州的天气怎么样？" {
			t.Fatalf("unexpected final recognition: %q (%v)", got.text, got.err)
		}
	case <-ctx.Done():
		t.Fatal("unfinished snapshot delayed the full recognition request")
	}
	select {
	case <-secondCanceled:
	case <-ctx.Done():
		t.Fatal("in-flight preview was not canceled")
	}
	select {
	case stale := <-captions:
		t.Fatalf("received superseded preview %q", stale)
	default:
	}
}

func TestTranscribeStreamNativeBeforeCommit(t *testing.T) {
	upgrader := websocket.Upgrader{}
	audioOnWire := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("intent") != "transcription" || r.Header.Get("Authorization") != "Bearer fixture-realtime" {
			t.Error("expected a transcription-only connection with the dedicated key")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade ASR fixture: %v", err)
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		var cfg struct {
			Type    string
			Session struct {
				Type  string
				Audio struct {
					Input struct {
						Format struct {
							Type string
							Rate int
						}
						Transcription struct {
							Model string
							Delay string
						}
						TurnDetection json.RawMessage `json:"turn_detection"`
					}
				}
			}
		}
		if err := conn.ReadJSON(&cfg); err != nil || cfg.Type != "session.update" || cfg.Session.Type != "transcription" {
			t.Errorf("invalid ASR session config: %#v (%v)", cfg, err)
			return
		}
		options := cfg.Session.Audio.Input
		if options.Format.Type != "audio/pcm" || options.Format.Rate != 24000 || options.Transcription.Model != "gpt-live-transcribe" || options.Transcription.Delay != "low" || string(options.TurnDetection) != "null" {
			t.Errorf("invalid ASR input config: %#v", options)
			return
		}
		if err := conn.WriteJSON(realtimeEvent{Type: "session.updated"}); err != nil {
			return
		}

		var audio []byte
		for {
			var event struct {
				Type  string
				Audio []byte
			}
			if err := conn.ReadJSON(&event); err != nil {
				t.Errorf("read realtime audio fixture: %v", err)
				return
			}
			if event.Type == "input_audio_buffer.commit" {
				break
			}
			if event.Type != "input_audio_buffer.append" {
				t.Errorf("invalid realtime audio action: %q", event.Type)
				return
			}
			if len(audio) == 0 {
				err := conn.WriteJSON(realtimeEvent{Type: "conversation.item.input_audio_transcription.delta", ItemID: "actual", Delta: "杭州"})
				if err != nil {
					return
				}
			}
			audio = append(audio, event.Audio...)
		}
		audioOnWire <- audio
		for _, event := range []realtimeEvent{
			{Type: "input_audio_buffer.committed", ItemID: "actual"},
			{Type: "conversation.item.input_audio_transcription.delta", ItemID: "unrelated", Delta: "other"},
			{Type: "conversation.item.input_audio_transcription.delta", ItemID: "actual", Delta: "的天气"},
			{Type: "conversation.item.input_audio_transcription.completed", ItemID: "unrelated", Transcript: "wrong"},
			{Type: "conversation.item.input_audio_transcription.completed", ItemID: "actual", Transcript: "杭州的天气。"},
		} {
			if err := conn.WriteJSON(event); err != nil {
				t.Errorf("write ASR fixture transcript: %v", err)
				return
			}
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan []byte, 2)
	captions := make(chan string, 2)
	result := make(chan testTranscript, 1)
	go func() {
		text, err := NewClient().TranscribeStream(ctx, Options{
			RealtimeURL: "ws" + strings.TrimPrefix(server.URL, "http"), RealtimeAPIKey: "fixture-realtime",
			APIKey: "fixture-upload",
		}, input, func(text string) error {
			captions <- text
			return nil
		})
		result <- testTranscript{text, err}
	}()
	input <- []byte{0, 0, 0x2c, 0x01} // 0, 300
	select {
	case got := <-captions:
		if got != "杭州" {
			t.Fatalf("unexpected pre-commit transcript: %q", got)
		}
	case <-ctx.Done():
		t.Fatal("native Realtime provider did not publish text while the turn was still open")
	}
	input <- []byte{0x58, 0x02, 0x84, 0x03} // 600, 900
	close(input)
	select {
	case got := <-result:
		if got.err != nil || got.text != "杭州的天气。" {
			t.Fatalf("unexpected final native transcript: %q (%v)", got.text, got.err)
		}
	case <-ctx.Done():
		t.Fatal("native Realtime did not return the committed transcript")
	}
	select {
	case got := <-captions:
		if got != "杭州的天气" {
			t.Fatalf("unexpected accumulated native transcript: %q", got)
		}
	default:
		t.Fatal("native Realtime did not accumulate two deltas")
	}
	var expected []byte
	for _, sample := range []uint16{0, 200, 400, 600, 800, 900} {
		expected = binary.LittleEndian.AppendUint16(expected, sample)
	}
	if got := <-audioOnWire; !bytes.Equal(got, expected) {
		t.Fatalf("expected phase-continuous 24 kHz PCM, got %x; want %x", got, expected)
	}
}

func TestTranscribeStreamNativeDoesNotFallBackToUpload(t *testing.T) {
	uploadCalls := make(chan struct{}, 1)
	uploadServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uploadCalls <- struct{}{}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer uploadServer.Close()
	wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer wsServer.Close()

	input := make(chan []byte, 1)
	input <- make([]byte, firstPreviewBytes)
	close(input)
	_, err := NewClient().TranscribeStream(context.Background(), Options{
		BaseURL: uploadServer.URL, RealtimeURL: "ws" + strings.TrimPrefix(wsServer.URL, "http"),
		RealtimeAPIKey: "fixture-realtime",
	}, input, nil)
	if err == nil {
		t.Fatal("native connection failure should reach the caller")
	}
	select {
	case <-uploadCalls:
		t.Fatal("native connection failure leaked PCM to the configured upload endpoint")
	default:
	}
}

func TestValidRealtimeURL(t *testing.T) {
	for _, endpoint := range []string{
		"wss://api.openai.com/v1/realtime?intent=transcription",
		"wss://asr.example.invalid/realtime",
		"ws://127.0.0.1:1234/v1/realtime",
		"ws://[::1]:1234/v1/realtime",
	} {
		if !ValidRealtimeURL(endpoint) {
			t.Errorf("rejected %q", endpoint)
		}
	}
	for _, endpoint := range []string{
		"",
		"https://api.openai.com/v1/realtime",
		"ws://asr.example.invalid/realtime",
		"wss://user:password@asr.example.invalid/realtime",
		"wss://asr.example.invalid/realtime#secret",
		"wss://asr.example.invalid/realtime?intent=wrong",
		"wss://api.openai.com/v1/realtime?model=gpt-realtime",
	} {
		if ValidRealtimeURL(endpoint) {
			t.Errorf("accepted %q", endpoint)
		}
	}
}
