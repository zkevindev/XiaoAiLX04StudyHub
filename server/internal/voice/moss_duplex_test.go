package voice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMOSSDuplexRelaysInputDuringPlaybackAndReusesSession(t *testing.T) {
	first, second := make([]byte, voiceFramePCMBytes), bytes.Repeat([]byte{0x42, 0}, voiceFramePCMBytes/2)
	pcm := []byte{0x21, 0, 0x22, 0}
	var connections atomic.Int32
	upstream := fakeVoiceServer(t, mossTestAuth, func(conn *websocket.Conn) {
		connections.Add(1)
		mockMOSSPlaybackSetup(t, conn, false, "client")
		sendAudio := func(run, turn string) {
			send(t, conn, fmt.Sprintf(`{"action":"response.audio.context","data":{"run_id":%q,"turn_id":%q,"chunk_id":"c1"}}`, run, turn))
			if err := conn.WriteMessage(websocket.BinaryMessage, pcm); err != nil {
				t.Error(err)
			}
		}
		if !readMOSSPCM(t, conn, first) {
			return
		}
		sendAudio("r1", "t1")
		if !readMOSSPCM(t, conn, second) {
			return
		}
		send(t, conn, `{"action":"response.audio.stop","data":{"run_id":"r1","turn_id":"t1","reason":"barge_in"}}`)
		stopped := request(t, conn)
		if string(stopped["action"]) != `"playback.stopped"` || string(stopped["run_id"]) != `"r1"` ||
			string(stopped["turn_id"]) != `"t1"` || string(stopped["played_audio_ms"]) != "12.5" {
			t.Errorf("invalid partial playback receipt: %+v", stopped)
		}
		send(t, conn, `{"action":"response.interrupted","data":{"run_id":"r1","turn_id":"t1"}}`)
		send(t, conn, `{"action":"input.transcript.done","data":{"turn":"2","text":"等等"}}`)
		sendAudio("r2", "t2")
		send(t, conn, `{"action":"response.audio.done","data":{"run_id":"r2","turn_id":"t2"}}`)
		ack := request(t, conn)
		if string(ack["action"]) != `"playback.chunk.completed"` || string(ack["run_id"]) != `"r2"` || string(ack["chunk_id"]) != `"c1"` {
			t.Errorf("invalid chunk receipt: %+v", ack)
		}
		completed := request(t, conn)
		if string(completed["action"]) != `"playback.completed"` || string(completed["run_id"]) != `"r2"` {
			t.Errorf("invalid completion receipt: %+v", completed)
		}
		send(t, conn, `{"action":"response.ended","data":{"run_id":"r2","turn_id":"t2","status":"completed"}}`)
		_, _, _ = conn.ReadMessage()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := make(chan MOSSInput, 2)
	provider := MOSS{Key: "fixture-key", Model: "moss-live-1.0", endpoint: upstream}
	var gotAudio, gotUsage int
	var interrupted, completed bool
	err := provider.RunDuplex(ctx, "fixture prompt", input, func(event MOSSOutput) error {
		switch event.Type {
		case "ready":
			input <- MOSSInput{PCM: first}
		case "response.audio.context":
			gotAudio++
			if !bytes.Equal(event.PCM, pcm) || event.ChunkID != "c1" {
				t.Errorf("invalid audio payload: %+v", event)
			}
			if event.RunID == "r1" {
				input <- MOSSInput{PCM: second}
			} else {
				input <- MOSSInput{Type: "playback_chunk_completed", RunID: event.RunID, TurnID: event.TurnID, ChunkID: event.ChunkID}
			}
		case "response.audio.stop":
			input <- MOSSInput{Type: "playback_stopped", RunID: event.RunID, TurnID: event.TurnID, PlayedAudioMS: 12.5}
		case "response.interrupted":
			interrupted = event.RunID == "r1"
		case "input.transcript.done":
			if event.Turn != "2" || event.Text != "等等" {
				t.Errorf("invalid user caption: %+v", event)
			}
		case "response.audio.done":
			input <- MOSSInput{Type: "playback_completed", RunID: event.RunID, TurnID: event.TurnID}
		case "response.ended":
			completed = event.RunID == "r2" && event.Status == "completed"
			close(input)
		}
		if event.Connection != nil && event.Connection.ID == "fixture" {
			gotUsage++
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || connections.Load() != 1 || gotAudio != 2 || gotUsage != 1 || !interrupted || !completed {
		t.Fatalf("duplex session failed: connections=%d, audio=%d, usage=%d, interrupted=%v, completed=%v, err=%v",
			connections.Load(), gotAudio, gotUsage, interrupted, completed, err)
	}
}
