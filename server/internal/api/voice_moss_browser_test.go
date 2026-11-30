package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/voice"
)

type mossDuplexFixture func(context.Context, <-chan voice.MOSSInput, func(voice.MOSSOutput) error) error

func (f mossDuplexFixture) RunDuplex(ctx context.Context, _ string, input <-chan voice.MOSSInput, emit func(voice.MOSSOutput) error) error {
	return f(ctx, input, emit)
}

func TestMOSSBrowserDuplexBridge(t *testing.T) {
	s, _ := customServer(t)
	inputs := make(chan voice.MOSSInput, 8)
	handlerDone := make(chan struct{})
	sentAudio := []byte{0x13, 0x00, 0x14, 0x00}
	provider := mossDuplexFixture(func(ctx context.Context, input <-chan voice.MOSSInput, emit func(voice.MOSSOutput) error) error {
		for _, update := range []voice.MOSSOutput{
			{Type: "ready"},
			{Type: "input.speech.started"},
			{Type: "input.transcript.updated", Text: "first"},
			{Type: "input.speech.stopped"},
			{Type: "input.transcript.done", Text: "first confirmed", Turn: "user-1"},
			{Type: "output.transcript.updated", Text: "answer"},
			{Type: "response.audio.started", RunID: "r1", TurnID: "t1"},
			{Type: "response.audio.context", RunID: "r1", TurnID: "t1", ChunkID: "c1", PCM: sentAudio},
			{Type: "response.audio.done", RunID: "r1", TurnID: "t1"},
			{Type: "output.transcript.done", Text: "answer complete", RunID: "r1", TurnID: "t1"},
			{Type: "response.ended", Status: "completed", RunID: "r1", TurnID: "t1"},
			{Type: "input.transcript.updated", Text: "second"},
			{Type: "input.transcript.revised", Text: "first revised", Turn: "user-1"},
			{Type: "input.transcript.done", Text: "second confirmed", Turn: "user-2"},
			{Type: "response.audio.started", RunID: "r2", TurnID: "t2"},
			{Type: "response.audio.context", RunID: "r2", TurnID: "t2", ChunkID: "empty"},
			{Type: "response.audio.stop", RunID: "r2", TurnID: "t2", Reason: "private detail"},
			{Type: "response.interrupted", Text: "part reply"},
			{Type: "response.ended", Status: "aborted", RunID: "r2", TurnID: "t2"},
			{Type: "error", Text: "private detail"},
			{Type: "output.transcript.updated", Text: "caption only"},
			{Type: "response.ended", Status: "aborted"},
		} {
			if err := emit(update); err != nil {
				return err
			}
		}
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case message, ok := <-input:
				if !ok {
					_ = emit(voice.MOSSOutput{Connection: &voice.ConnectionUsage{ID: "upstream", DurationMS: 4500}})
					return context.Canceled
				}
				inputs <- message
			}
		}
	})
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handlerDone)
		conn, err := voiceUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		s.runMOSSBrowserVoice(r.Context(), conn, curriculum.ResolveProfile("", "", "", ""), "moss-live-1.0", provider)
	}))
	defer httpServer.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpServer.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))

	read := func(want string) mossBrowserEvent {
		t.Helper()
		var event mossBrowserEvent
		if err := ws.ReadJSON(&event); err != nil || event.Type != want {
			t.Fatalf("expected %s, got %#v (%v)", want, event, err)
		}
		return event
	}
	readChunk := func(runID, turnID, chunkID string, pcm []byte) {
		t.Helper()
		if event := read("audio_chunk"); event.RunID != runID || event.TurnID != turnID || event.ChunkID != chunkID {
			t.Fatalf("unexpected chunk metadata: %#v", event)
		}
		kind, data, err := ws.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage || !bytes.Equal(data, pcm) {
			t.Fatalf("unexpected chunk: %d %x (%v)", kind, data, err)
		}
	}

	if !read("ready").Duplex {
		t.Fatal("missing duplex negotiation")
	}
	read("speech_started")
	first := read("caption_partial")
	read("processing")
	if got := read("transcript"); got.Role != "user" || got.CaptionID == "" || got.CaptionID != first.CaptionID {
		t.Fatalf("first final lost its draft identity: %#v → %#v", first, got)
	}
	assistant := read("caption_partial")
	if got := read("stream_start"); got.CaptionID != assistant.CaptionID || got.RunID != "r1" {
		t.Fatalf("playback did not associate the draft with its run: %#v", got)
	}
	readChunk("r1", "t1", "c1", sentAudio)
	read("stream_end")
	if got := read("assistant_transcript"); got.CaptionID == "" || got.CaptionID != assistant.CaptionID || got.RunID != "r1" {
		t.Fatalf("assistant final lost its draft identity: %#v → %#v", assistant, got)
	}
	if got := read("response_ended"); got.Status != "completed" || got.TurnID != "t1" {
		t.Fatalf("unexpected completed terminal: %#v", got)
	}
	second := read("caption_partial")
	if got := read("transcript"); got.CaptionID != first.CaptionID || got.Text != "first revised" {
		t.Fatalf("late revision updated the wrong caption: %#v", got)
	}
	if got := read("transcript"); got.CaptionID == first.CaptionID || got.CaptionID != second.CaptionID {
		t.Fatalf("second caption lost its identity: %#v", got)
	}
	read("stream_start")
	readChunk("r2", "t2", "empty", nil)
	if got := read("stream_stop"); got.RunID != "r2" || got.TurnID != "t2" {
		t.Fatalf("unexpected stream stop: %#v", got)
	}
	if got := read("response_ended"); got.Status != "interrupted" || got.RunID != "r2" || got.Text != "part reply" {
		t.Fatalf("unexpected interrupted terminal: %#v", got)
	}
	if got := read("turn_error"); strings.Contains(got.Text, "private detail") {
		t.Fatalf("provider error leaked: %#v", got)
	}
	draft := read("caption_partial")
	if got := read("response_ended"); got.Status != "aborted" || got.CaptionID != draft.CaptionID {
		t.Fatalf("no-audio terminal lost its draft identity: %#v", got)
	}

	if err := ws.WriteMessage(websocket.BinaryMessage, make([]byte, voiceFrameBytes)); err != nil {
		t.Fatal(err)
	}
	for _, event := range []mossBrowserControl{
		{Type: "mute"},
		{Type: "unmute"},
		{Type: "conversation.item.create"},
		{Type: "playback_chunk_completed", RunID: "r1", TurnID: "t1", ChunkID: "c1"},
		{Type: "playback_completed", RunID: "r1", TurnID: "t1"},
		{Type: "playback_stopped", RunID: "r2", TurnID: "t2", PlayedAudioMS: 8.5, Reason: "client_stop"},
		{Type: "end"},
	} {
		if err := ws.WriteJSON(event); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-handlerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("browser end did not finish the provider session")
	}
	want := []string{"audio", "mute", "unmute", "playback_chunk_completed", "playback_completed", "playback_stopped"}
	if len(inputs) != len(want) {
		t.Fatalf("provider got %d client events, want %d", len(inputs), len(want))
	}
	for _, kind := range want {
		event := <-inputs
		if event.Type != kind {
			t.Fatalf("expected %s, got %#v", kind, event)
		}
		if kind == "audio" && len(event.PCM) != voiceFrameBytes {
			t.Fatalf("audio upload length: %d", len(event.PCM))
		}
		if kind == "playback_stopped" && (event.RunID != "r2" || event.TurnID != "t2" || event.PlayedAudioMS != 8.5 || event.Reason != "client_stop") {
			t.Fatalf("lost browser playback position: %#v", event)
		}
	}
	page, err := s.store.QueryVoiceUsage(context.Background(), store.VoiceUsageFilter{
		Since: time.Now().Add(-time.Minute), Provider: "moss", Source: "web", Page: 1, Limit: 10,
	})
	if err != nil || page.Count != 1 || len(page.Turns) != 1 {
		t.Fatalf("connection usage not recorded once: %#v (%v)", page, err)
	}
	row := page.Turns[0]
	if row.Status != "completed" || row.Usage.Connection == nil || row.Usage.Connection.DurationMS != 4500 {
		t.Fatalf("bad usage row: %#v", row)
	}
}
