package api

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

func TestCascadePCMStartsBeforeMP3Finishes(t *testing.T) {
	mp3, err := os.ReadFile("testdata/cascade-tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	clips := make(chan string, 1)
	clips <- "first segment"
	close(clips)
	finishSynthesis := make(chan struct{})
	events := make(chan voiceEvent, 1)
	audio := make(chan []byte, 32)
	finished := make(chan cascadePlaybackResult, 1)
	go func() {
		finished <- streamCascadeAudio(ctx, clips, func(ctx context.Context, _ string, dst io.Writer) error {
			const prefix = 4 * 144 // Four complete 24 kHz, 48 kbps MP3 frames.
			if _, err := dst.Write(mp3[:prefix]); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-finishSynthesis:
				_, err := dst.Write(mp3[prefix:])
				return err
			}
		}, func(event voiceEvent) error {
			events <- event
			return nil
		}, func(pcm []byte) bool {
			audio <- pcm
			return true
		})
	}()
	select {
	case event := <-events:
		if event.Type != "stream_start" || event.AudioFormat != "pcm16" {
			t.Fatalf("unexpected start: %+v", event)
		}
	case result := <-finished:
		t.Fatalf("playback ended before audio: %+v", result)
	case <-ctx.Done():
		t.Fatal("decoder buffered all MP3 before starting playback")
	}
	select {
	case first := <-audio:
		if len(first) != 1920 {
			t.Fatalf("first PCM chunk length = %d", len(first))
		}
	case <-ctx.Done():
		t.Fatal("no PCM before synthesis finished")
	}
	close(finishSynthesis)
	select {
	case result := <-finished:
		if !result.started || result.err != nil || len(audio) == 0 {
			t.Fatalf("incomplete result: %+v (remaining chunks: %d)", result, len(audio))
		}
	case <-ctx.Done():
		t.Fatal("playback never finished")
	}
}

func TestStreamingCascadeOnBrowserAndLX04(t *testing.T) {
	routes := []struct {
		name, path string
	}{
		{"web", "/api/v1/admin/ws/voice?provider=cascade&cascade_stream=1"},
		{"lx04", "/api/v1/ws/voice?cascade_stream=1"},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			s, _ := customServer(t)
			var asrCalls, modelCalls atomic.Int32
			continueModel := make(chan struct{}, 1)
			modelCanceled := make(chan struct{}, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/audio/transcriptions" {
					if r.ParseMultipartForm(1<<20) != nil {
						t.Error("missing WAV upload")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					text := "正式问题"
					if asrCalls.Add(1) == 1 {
						text = "临时字幕"
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"text": text})
					return
				}
				var body struct {
					Stream   bool           `json:"stream"`
					Messages []llm.ChatTurn `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !body.Stream || len(body.Messages) != 2 || body.Messages[1].Content != "正式问题" {
					t.Errorf("expected streaming selected model, final transcript, and no unplayed history: %+v (%v)", body, err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				call := modelCalls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(text string) {
					_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", text)
					w.(http.Flusher).Flush()
				}
				send("先看3.14。")
				if call == 2 {
					<-r.Context().Done()
					modelCanceled <- struct{}{}
					return
				}
				select {
				case <-continueModel:
					send("下一句还没标点")
					_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
				case <-r.Context().Done():
				}
			}))
			defer upstream.Close()
			s.asr, s.cfg.ASRBaseURL = asr.NewClient(), upstream.URL+"/v1"
			profileID := llmFixture(t, s, upstream.URL+"/v1")
			if w := customRequest(s, http.MethodPut, "/api/v1/admin/llm/active", llmBody(t, map[string]any{"profile_id": profileID}), "parent"); w.Code != 200 {
				t.Fatalf("activate model: %s", w.Body)
			}
			server := httptest.NewServer(s.Handler())
			defer server.Close()
			headers := make(http.Header)
			if route.name == "web" {
				headers.Set("Cookie", "studyhub_admin="+s.adminSessionToken())
			} else {
				headers.Set("X-Device-Token", s.cfg.DeviceToken)
			}
			ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+route.path, headers)
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
			read := func(want string) voiceEvent {
				t.Helper()
				for {
					var event voiceEvent
					if err := ws.ReadJSON(&event); err != nil {
						t.Fatalf("want %s: %v", want, err)
					}
					if event.Type == want {
						return event
					}
					if event.Type != "caption_partial" {
						t.Fatalf("want %s, got %+v", want, event)
					}
				}
			}
			control := func(kind string) {
				t.Helper()
				if err := ws.WriteJSON(voiceEvent{Type: kind}); err != nil {
					t.Fatal(err)
				}
			}
			frame := make([]byte, voiceFrameBytes)
			for i := 0; i < len(frame); i += 2 {
				binary.LittleEndian.PutUint16(frame[i:], 1200)
			}
			speak := func(frames int) {
				t.Helper()
				for range frames {
					if err := ws.WriteMessage(websocket.BinaryMessage, frame); err != nil {
						t.Fatal(err)
					}
				}
				read("speech_started")
			}
			checkFirstSegment := func() {
				t.Helper()
				if got := read("stream_start"); got.AudioFormat != "mp3_segments" {
					t.Fatalf("format: %+v", got)
				}
				got := read("audio_segment")
				path, err := url.Parse(got.AudioURL)
				if err != nil || path.Path != "/api/v1/tts" || path.Query().Get("pet") != "cat" || path.Query().Get("text") != "先看3.14。" {
					t.Fatalf("invalid first TTS segment: %+v (%v)", got, err)
				}
			}
			read("ready")
			speak(48)
			if got := read("caption_partial"); got.Role != "user" || got.Text != "临时字幕" {
				t.Fatalf("expected caption while input was open, got %+v", got)
			}
			control("commit")
			read("processing")
			if got := read("transcript").Text; got != "正式问题" {
				t.Fatalf("final recognition = %q", got)
			}
			checkFirstSegment() // Model response is still open at this point.
			continueModel <- struct{}{}
			if got := read("audio_segment").Text; got != "下一句还没标点" {
				t.Fatalf("final segment = %q", got)
			}
			if got := read("assistant_transcript").Text; got != "先看3.14。下一句还没标点" {
				t.Fatalf("assistant transcript = %q", got)
			}
			read("stream_end")
			control("listen_without_history")
			read("listening")

			speak(voiceStartFrames)
			control("commit")
			read("processing")
			read("transcript")
			checkFirstSegment()
			control("interrupt")
			read("interrupted")
			select {
			case <-modelCanceled:
			case <-time.After(time.Second):
				t.Fatal("interrupt did not cancel the model stream")
			}
		})
	}
}

func TestRealtimeASRSettingsKeepSeparateCredentials(t *testing.T) {
	s, _ := customServer(t)
	s.asr = asr.NewClient()
	s.cfg.ASRAPIKey = "fixture-upload-secret"
	const endpoint = "wss://api.openai.com/v1/realtime"
	update := func(fields map[string]any, want int) {
		t.Helper()
		resp := customRequest(s, http.MethodPut, "/api/v1/admin/settings", llmBody(t, fields), "parent")
		if resp.Code != want {
			t.Fatalf("settings status = %d, want %d: %s", resp.Code, want, resp.Body)
		}
	}
	update(map[string]any{"asr_realtime_url": endpoint}, 400)
	update(map[string]any{
		"asr_realtime_url":     endpoint + "?api_key=bad",
		"asr_realtime_api_key": "fixture-realtime-secret",
	}, 400)
	update(map[string]any{
		"asr_realtime_url":     endpoint,
		"asr_realtime_api_key": "fixture-realtime-secret",
	}, 200)
	update(map[string]any{"asr_realtime_url": "wss://other.example/v1/realtime"}, 400)
	update(map[string]any{"asr_realtime_url": endpoint + "?intent=transcription"}, 200)
	opts := s.effectiveASROptions()
	if opts.APIKey != "fixture-upload-secret" || opts.RealtimeAPIKey != "fixture-realtime-secret" {
		t.Fatal("credentials were overwritten or reused")
	}
	response := customRequest(s, http.MethodGet, "/api/v1/admin/settings", "", "parent")
	if response.Code != 200 || strings.Contains(response.Body.String(), "fixture-") {
		t.Fatal("ASR settings exposed a secret or failed")
	}
	if _, err := s.selectVoiceProvider("cascade", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.liveVoiceProvider("cascade"); err == nil {
		t.Fatal("legacy upload path accepted native-only ASR")
	}
}

func TestOfflineVoiceVADKeepsInternalPauseAndShortensUploadTail(t *testing.T) {
	vad := voiceVAD{quietLimit: voiceDeviceQuietFrames, trimTrailingQuiet: true}
	speech := make([]byte, voiceFrameBytes)
	for i := 0; i < len(speech); i += 2 {
		binary.LittleEndian.PutUint16(speech[i:], 1200)
	}
	silence := make([]byte, voiceFrameBytes)
	for range voiceStartFrames {
		vad.push(speech)
	}

	const pauseFrames = voiceUploadTailFrames + 4
	framesSent := 0
	for range pauseFrames {
		_, pcm, ended := vad.push(silence)
		if ended {
			t.Fatal("VAD ended the turn during a short pause")
		}
		framesSent += len(pcm) / voiceFrameBytes
	}
	_, pcm, ended := vad.push(speech)
	framesSent += len(pcm) / voiceFrameBytes
	if ended || framesSent != pauseFrames+1 || binary.LittleEndian.Uint16(pcm[len(pcm)-voiceFrameBytes:]) != 1200 {
		t.Fatalf("speech after a pause lost frames: sent=%d, ended=%t", framesSent, ended)
	}

	framesSent = 0
	for i := range voiceDeviceQuietFrames {
		_, pcm, ended := vad.push(silence)
		framesSent += len(pcm) / voiceFrameBytes
		if ended != (i == voiceDeviceQuietFrames-1) {
			t.Fatalf("end detection changed at quiet frame %d", i+1)
		}
	}
	if framesSent != voiceUploadTailFrames {
		t.Fatalf("uploaded %d quiet tail frames, want %d", framesSent, voiceUploadTailFrames)
	}
}
