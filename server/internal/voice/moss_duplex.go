package voice

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gorilla/websocket"
)

type MOSSInput struct {
	Type, RunID, TurnID, ChunkID, Reason string
	PlayedAudioMS                        float64
	PCM                                  []byte
}

type MOSSOutput struct {
	Type, Text, Status, Turn, RunID, TurnID, ChunkID, Reason string
	PCM                                                      []byte
	Connection                                               *ConnectionUsage
}

// RunDuplex relays one continuous browser call, with input paced by the browser
// and playback acknowledged by its audio player.
func (p MOSS) RunDuplex(ctx context.Context, instructions string, input <-chan MOSSInput, emit func(MOSSOutput) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	conn, err := p.connect(ctx)
	if err != nil {
		return err
	}
	var attachedAt time.Time
	var sessionID string
	defer func() {
		conn.close()
		if !attachedAt.IsZero() {
			_ = emit(MOSSOutput{Connection: &ConnectionUsage{
				ID: sessionID, DurationMS: time.Since(attachedAt).Milliseconds(),
			}})
		}
	}()
	deadline, _ := ctx.Deadline()
	setupDeadline := time.Now().Add(10 * time.Second)
	if !deadline.IsZero() && deadline.Before(setupDeadline) {
		setupDeadline = deadline
	}
	_ = conn.SetReadDeadline(setupDeadline)
	if err := p.configure(conn, instructions, nil, "client", func(id string) {
		if attachedAt.IsZero() {
			attachedAt, sessionID = time.Now(), id
		}
	}); err != nil {
		return err
	}
	_ = conn.SetReadDeadline(deadline)
	if err := emit(MOSSOutput{Type: "ready"}); err != nil {
		return err
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		cancel(sendMOSSDuplexInput(ctx, conn, input))
	}()
	defer func() {
		cancel(nil)
		<-sent
	}()
	err = readMOSSDuplexOutput(conn, emit)
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

func sendMOSSDuplexInput(ctx context.Context, conn *connection, input <-chan MOSSInput) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case event, ok := <-input:
			if !ok || event.Type == "end" {
				return context.Canceled
			}
			if err := writeMOSSDuplexInput(conn, event); err != nil {
				return err
			}
		}
	}
}

func writeMOSSDuplexInput(conn *connection, event MOSSInput) error {
	if len(event.PCM) != 0 {
		if len(event.PCM) != voiceFramePCMBytes {
			return errors.New("invalid MOSS Live PCM frame")
		}
		return conn.writeBinary(event.PCM)
	}
	switch event.Type {
	case "mute", "unmute":
		return conn.write(mossMessage{"action": "mic_state", "enabled": event.Type == "unmute"})
	case "playback_chunk_completed":
		return conn.write(mossMessage{
			"action": "playback.chunk.completed", "run_id": event.RunID, "turn_id": event.TurnID, "chunk_id": event.ChunkID,
		})
	case "playback_completed":
		return conn.write(mossMessage{"action": "playback.completed", "run_id": event.RunID, "turn_id": event.TurnID})
	case "playback_stopped":
		return conn.write(mossMessage{
			"action": "playback.stopped", "run_id": event.RunID, "turn_id": event.TurnID,
			"played_audio_ms": event.PlayedAudioMS, "reason": event.Reason,
		})
	default:
		return errors.New("invalid MOSS Live control")
	}
}

func readMOSSDuplexOutput(conn *connection, emit func(MOSSOutput) error) error {
	var audio MOSSOutput
	for {
		kind, payload, err := conn.ReadMessage()
		if err != nil {
			// Provider close errors can contain details unsuitable for the browser.
			return errors.New("MOSS Live connection closed")
		}
		if kind == websocket.BinaryMessage {
			if audio.Type == "" || len(payload)%2 != 0 {
				return errors.New("MOSS Live returned unexpected audio")
			}
			audio.PCM = payload
			if err := emit(audio); err != nil {
				return err
			}
			audio = MOSSOutput{}
			continue
		}
		var message mossEnvelope
		if err := json.Unmarshal(payload, &message); err != nil {
			return errors.New("MOSS Live returned an invalid event")
		}
		var output MOSSOutput
		switch message.Action {
		case "session.closing":
			return errors.New("MOSS Live ended the session")
		case "error":
			output = MOSSOutput{Type: "error"}
		case "input.speech.started", "input.speech.stopped":
			output = MOSSOutput{Type: message.Action}
		case "input.transcript.updated", "input.transcript.done", "input.transcript.revised",
			"output.transcript.updated", "output.transcript.done",
			"response.audio.started", "response.audio.context", "response.audio.done",
			"response.audio.stop", "response.ended", "response.interrupted":
			var data struct {
				Text    string `json:"text"`
				Status  string `json:"status"`
				Turn    string `json:"turn"`
				RunID   string `json:"run_id"`
				TurnID  string `json:"turn_id"`
				ChunkID string `json:"chunk_id"`
				Reason  string `json:"reason"`
			}
			if err := json.Unmarshal(message.Data, &data); err != nil {
				return errors.New("MOSS Live returned invalid event data")
			}
			output = MOSSOutput{
				Type: message.Action, Text: data.Text, Status: data.Status, Turn: data.Turn,
				RunID: data.RunID, TurnID: data.TurnID, ChunkID: data.ChunkID, Reason: data.Reason,
			}
		default:
			continue
		}
		if output.Type == "response.audio.context" {
			if audio.Type != "" || output.RunID == "" || output.TurnID == "" || output.ChunkID == "" {
				return errors.New("MOSS Live returned invalid audio context")
			}
			audio = output
			continue
		}
		if err := emit(output); err != nil {
			return err
		}
	}
}
