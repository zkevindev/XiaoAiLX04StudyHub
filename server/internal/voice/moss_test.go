package voice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

func TestMOSSLiveProtocol(t *testing.T) {
	frame := bytes.Repeat([]byte{0x32, 0}, voiceFramePCMBytes/2)
	reply := []byte{0x13, 0, 0x14, 0}
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		mockMOSSSetup(t, conn, true)
		for range 2 {
			if !readMOSSPCM(t, conn, frame) {
				return
			}
		}
		// There is no commit event. The first generated zero frame follows the
		// device's last sample and lets MOSS determine when speech has ended.
		if !readMOSSPCM(t, conn, make([]byte, voiceFramePCMBytes)) {
			return
		}
		send(t, conn, `{"action":"input.transcript.updated","data":{"text":"在"}}`)
		send(t, conn, `{"action":"input.transcript.done","data":{"text":"在吗"}}`)
		send(t, conn, `{"action":"input.transcript.revised","data":{"text":"你在吗"}}`)
		send(t, conn, `{"action":"output.transcript.updated","data":{"text":"我"}}`)
		send(t, conn, `{"action":"response.audio.context","data":{"run_id":"r1","turn_id":"t1","chunk_id":"c1","duration_ms":20}}`)
		if err := conn.WriteMessage(websocket.BinaryMessage, reply); err != nil {
			t.Error(err)
			return
		}
		send(t, conn, `{"action":"output.transcript.done","data":{"text":"我在"}}`)
		send(t, conn, `{"action":"response.audio.done","data":{"run_id":"r1","turn_id":"t1"}}`)
		send(t, conn, `{"action":"response.ended","data":{"run_id":"r1","turn_id":"t1","status":"completed"}}`)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})

	want := []Event{
		{Role: "user", Text: "在", Snapshot: true},
		{Role: "user", Text: "在吗", Snapshot: true, Final: true},
		{Role: "user", Text: "你在吗", Snapshot: true, Final: true},
		{Role: "assistant", Text: "我", Snapshot: true},
		{PCM: reply},
		{Role: "assistant", Text: "我在", Snapshot: true, Final: true},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan []byte, 1)
	input <- bytes.Repeat(frame, 2)
	close(input)
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", Voice: "fixture-voice", endpoint: upstream}
	history := []llm.ChatTurn{{Role: "user", Content: "上一题"}, {Role: "assistant", Content: "正确"}}
	count := 0
	var measured *ConnectionUsage
	err := provider.Run(ctx, "fixture prompt", history, input, func(got Event) error {
		if got.Usage != nil {
			measured = got.Usage.Connection
			return nil
		}
		if count >= len(want) {
			t.Errorf("extra event: %+v", got)
			return errors.New("extra event")
		}
		expected := want[count]
		count++
		if got.Role != expected.Role || got.Text != expected.Text || got.Snapshot != expected.Snapshot ||
			got.Final != expected.Final || !bytes.Equal(got.PCM, expected.PCM) {
			t.Errorf("event %d = %+v, want %+v", count, got, expected)
		}
		return nil
	})
	if err != nil || count != len(want) {
		t.Fatalf("received %d of %d events: %v", count, len(want), err)
	}
	if measured == nil || measured.ID != "fixture" || measured.DurationMS < 40 {
		t.Fatalf("unexpected MOSS connection usage: %+v", measured)
	}
}

func TestMOSSLiveDiscardsEarlyReplyOnInterrupt(t *testing.T) {
	sentPCM := make(chan struct{})
	closedUpstream := make(chan struct{})
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		defer close(closedUpstream)
		mockMOSSSetup(t, conn, false)
		if !readMOSSPCM(t, conn, make([]byte, voiceFramePCMBytes)) {
			return
		}
		send(t, conn, `{"action":"response.audio.context","data":{"run_id":"r1","turn_id":"t1","chunk_id":"c1"}}`)
		if err := conn.WriteMessage(websocket.BinaryMessage, []byte{0x13, 0}); err != nil {
			t.Error(err)
			return
		}
		close(sentPCM)
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Error("unexpected audio after interrupt")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	input := make(chan []byte, 1)
	input <- make([]byte, voiceFramePCMBytes)
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", endpoint: upstream}
	output := make(chan Event, 1)
	done := make(chan error, 1)
	go func() {
		done <- provider.Run(ctx, "fixture prompt", nil, input, func(event Event) error {
			output <- event
			return nil
		})
	}()
	select {
	case <-sentPCM:
	case <-ctx.Done():
		t.Fatal("fixture did not send early audio")
	}
	select {
	case <-output:
		t.Fatal("reply started while the device was still recording")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("interrupted adapter did not return")
	}
	select {
	case result := <-output:
		if result.Usage == nil || result.Usage.Connection == nil || result.Usage.Connection.ID != "fixture" {
			t.Fatalf("interrupted turn did not report the connection: %+v", result)
		}
	default:
		t.Fatal("interrupted turn did not report usage")
	}
	select {
	case <-closedUpstream:
	case <-time.After(time.Second):
		t.Fatal("interrupted adapter left upstream socket open")
	}
}

func TestMOSSLiveKeepsListeningAfterEarlyUpstreamStop(t *testing.T) {
	frame := make([]byte, voiceFramePCMBytes)
	input := make(chan []byte, 1)
	stopObserved := make(chan struct{})
	input <- frame
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		mockMOSSSetup(t, conn, false)
		if !readMOSSPCM(t, conn, frame) {
			return
		}
		send(t, conn, `{"action":"output.transcript.updated","data":{"text":"过早的回复"}}`)
		send(t, conn, `{"action":"response.audio.context","data":{"run_id":"early","turn_id":"first","chunk_id":"chunk"}}`)
		if err := conn.WriteMessage(websocket.BinaryMessage, []byte{0x11, 0}); err != nil {
			t.Error(err)
			return
		}
		send(t, conn, `{"action":"response.audio.stop","data":{"run_id":"early","turn_id":"first"}}`)
		send(t, conn, `{"action":"input.transcript.done","data":{"text":"用户继续说"}}`)
		select {
		case <-stopObserved:
		case <-time.After(time.Second):
			t.Error("adapter stopped reading before user input ended")
			return
		}
		// The provider can emit both a playback stop and an interruption for that reply.
		close(input)
		if !readMOSSPCM(t, conn, frame) {
			return
		}
		send(t, conn, `{"action":"response.interrupted","data":{"run_id":"early","turn_id":"first"}}`)
		send(t, conn, `{"action":"output.transcript.done","data":{"text":"完整的回复"}}`)
		send(t, conn, `{"action":"response.audio.context","data":{"run_id":"final","turn_id":"second","chunk_id":"chunk"}}`)
		if err := conn.WriteMessage(websocket.BinaryMessage, []byte{0x22, 0}); err != nil {
			t.Error(err)
			return
		}
		send(t, conn, `{"action":"response.ended","data":{"run_id":"final","turn_id":"second","status":"completed"}}`)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", endpoint: upstream}
	var captions string
	var pcm []byte
	err := provider.Run(ctx, "fixture prompt", nil, input, func(event Event) error {
		if event.Role == "user" {
			close(stopObserved)
		}
		if event.Role == "assistant" {
			captions += event.Text
		}
		pcm = append(pcm, event.PCM...)
		return nil
	})
	if err != nil || captions != "完整的回复" || !bytes.Equal(pcm, []byte{0x22, 0}) {
		t.Fatalf("received captions %q and PCM %x with error %v", captions, pcm, err)
	}
}

func TestMOSSLiveFlushesQueuedReplyWhenInputDrains(t *testing.T) {
	frame := make([]byte, voiceFramePCMBytes)
	reply := []byte{0x23, 0}
	replyReceived := make(chan struct{})
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		mockMOSSSetup(t, conn, false)
		if !readMOSSPCM(t, conn, frame) {
			return
		}
		send(t, conn, `{"action":"output.transcript.updated","data":{"text":"你好"}}`)
		send(t, conn, `{"action":"response.audio.context","data":{"run_id":"r1","turn_id":"t1","chunk_id":"c1"}}`)
		if err := conn.WriteMessage(websocket.BinaryMessage, reply); err != nil {
			t.Error(err)
			return
		}
		send(t, conn, `{"action":"input.transcript.done","data":{"text":"在吗"}}`)
		// Pause between reply chunks. Input completion alone must release the
		// already received audio so that playback can begin.
		select {
		case <-replyReceived:
			send(t, conn, `{"action":"response.ended","data":{"run_id":"r1","turn_id":"t1","status":"completed"}}`)
		case <-time.After(2 * time.Second):
			t.Error("queued audio waited for the next upstream message")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan []byte, 1)
	input <- frame
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", endpoint: upstream}
	var userEnded, captionReceived bool
	err := provider.Run(ctx, "fixture prompt", nil, input, func(event Event) error {
		switch {
		case event.Role == "user":
			userEnded = true
			close(input)
		case event.Role == "assistant":
			if !userEnded || event.Text != "你好" {
				t.Errorf("unexpected early caption: %+v", event)
			}
			captionReceived = true
		case len(event.PCM) != 0:
			if !captionReceived || !bytes.Equal(event.PCM, reply) {
				t.Errorf("unexpected queued audio: %+v", event)
			}
			close(replyReceived)
		}
		return nil
	})
	if err != nil || !captionReceived {
		t.Fatalf("queued MOSS reply failed: %v", err)
	}
}

func TestMOSSLiveRejectsWrongSampleRate(t *testing.T) {
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		request(t, conn)
		send(t, conn, mossAttached)
		request(t, conn)
		request(t, conn)
		send(t, conn, `{"action":"session.updated","data":{"error":""}}`)
		send(t, conn, `{"action":"media.configured","data":{"error":"","playback":"server","input_audio":{"format":"pcm16","sample_rate":16000,"channels":1},"output_audio":{"format":"pcm16","sample_rate":48000,"channels":1}}}`)
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Error("adapter sent a request after invalid media negotiation")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", endpoint: upstream}
	var measured *ConnectionUsage
	err := provider.Run(ctx, "fixture prompt", nil, nil, func(got Event) error {
		if got.Usage == nil {
			t.Error("invalid upstream audio reached the device")
		} else {
			measured = got.Usage.Connection
		}
		return nil
	})
	if err == nil || err.Error() != "MOSS Live returned unexpected media settings" {
		t.Fatalf("expected media settings error, got %v", err)
	}
	if measured == nil || measured.ID != "fixture" {
		t.Fatalf("configuration failed after attach without reporting usage: %+v", measured)
	}
}

const mossAttached = `{"action":"session_attached","data":{"session_id":"fixture","memory_scope":"session","delegation":"none"}}`

func mossTestAuth(r *http.Request) bool {
	return r.Header.Get("Authorization") == "Bearer fixture-key" &&
		r.URL.RawQuery == "model=moss-live-1.0"
}

func mockMOSSSetup(t *testing.T, conn *websocket.Conn, voiceAndHistory bool) {
	t.Helper()
	mockMOSSPlaybackSetup(t, conn, voiceAndHistory, "server")
}

func mockMOSSPlaybackSetup(t *testing.T, conn *websocket.Conn, voiceAndHistory bool, playback string) {
	t.Helper()
	attach := request(t, conn)
	if string(attach["action"]) != `"attach_session"` || string(attach["memory_scope"]) != `"session"` ||
		string(attach["delegation"]) != `{"type":"none"}` {
		t.Errorf("invalid attach: %+v", attach)
	}
	send(t, conn, mossAttached)
	settings := request(t, conn)
	if string(settings["action"]) != `"session.update"` || string(settings["session"]) != `{"instructions":"fixture prompt"}` {
		t.Errorf("invalid session settings: %+v", settings)
	}
	media := request(t, conn)
	if string(media["action"]) != `"media.configure"` || string(media["input_audio"]) != `{"format":"pcm16"}` ||
		string(media["output_audio"]) != `{"format":"pcm16","sample_rate":24000}` || string(media["playback"]) != fmt.Sprintf("%q", playback) {
		t.Errorf("invalid media configuration: %+v", media)
	}
	if voiceAndHistory {
		voice := request(t, conn)
		if string(voice["action"]) != `"change_voice"` || string(voice["voice_name"]) != `"fixture-voice"` {
			t.Errorf("invalid voice settings: %+v", voice)
		}
		send(t, conn, `{"action":"voice_changed","data":{"name":"fixture-voice"}}`)
		for _, utterance := range []string{`"此前用户说过（对话记录，仅供衔接）：上一题"`, `"此前助手说过（对话记录，仅供衔接）：正确"`} {
			restore := request(t, conn)
			if string(restore["action"]) != `"session.thinking.append"` || string(restore["content"]) != utterance {
				t.Errorf("invalid conversation context: %+v", restore)
			}
			send(t, conn, `{"action":"session.thinking.appended","data":{}}`)
		}
	}
	send(t, conn, fmt.Sprintf(`{"action":"media.configured","data":{"error":"","playback":%q,"input_audio":{"format":"pcm16","sample_rate":16000,"channels":1},"output_audio":{"format":"pcm16","sample_rate":24000,"channels":1}}}`, playback))
	send(t, conn, `{"action":"session.updated","data":{"error":""}}`)
	mic := request(t, conn)
	if string(mic["action"]) != `"mic_state"` || string(mic["enabled"]) != "true" {
		t.Errorf("invalid microphone state: %+v", mic)
	}
}

func readMOSSPCM(t *testing.T, conn *websocket.Conn, want []byte) bool {
	t.Helper()
	kind, frame, err := conn.ReadMessage()
	if err == nil && kind == websocket.BinaryMessage && bytes.Equal(frame, want) {
		return true
	}
	t.Errorf("expected binary PCM (%d bytes), got message type %d (%d bytes): %v", len(want), kind, len(frame), err)
	return false
}
