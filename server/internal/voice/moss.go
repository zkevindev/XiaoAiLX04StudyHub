package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/llm"
)

type MOSS struct {
	Key, Model, Voice string
	endpoint          string
}

func (p MOSS) Run(ctx context.Context, instructions string, history []llm.ChatTurn, input <-chan []byte, emit func(Event) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	conn, err := p.connect(ctx)
	if err != nil {
		return err
	}
	var attachedAt time.Time
	var sessionID string
	defer func() {
		conn.close()
		if !attachedAt.IsZero() {
			_ = emit(Event{Usage: &Usage{Connection: &ConnectionUsage{
				ID: sessionID, DurationMS: time.Since(attachedAt).Milliseconds(),
			}}})
		}
	}()
	if err := p.configure(conn, instructions, history, "server", func(id string) {
		if attachedAt.IsZero() {
			attachedAt, sessionID = time.Now(), id
		}
	}); err != nil {
		return err
	}

	inputSent := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		if err := sendPCMWithSilence(ctx, input, inputSent, conn.writeBinary); err != nil {
			cancel()
		}
	}()
	defer func() {
		cancel()
		<-stopped
	}()

	return readMOSSReply(ctx, conn, inputSent, emit)
}

func (p MOSS) connect(ctx context.Context) (*connection, error) {
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "wss://api.mosi.cn/v1/realtime"
	}
	return dial(ctx, endpoint+"?model="+url.QueryEscape(p.Model), http.Header{
		"Authorization": {"Bearer " + p.Key},
	})
}

func (p MOSS) configure(conn *connection, instructions string, history []llm.ChatTurn, playback string, attached func(string)) error {
	if err := conn.write(mossMessage{
		"action": "attach_session", "memory_scope": "session", "delegation": mossMessage{"type": "none"},
	}); err != nil {
		return err
	}
	if err := awaitMOSSConfiguration(conn, map[string]int{"session_attached": 1}, playback, attached); err != nil {
		return err
	}

	setup := []mossMessage{
		{"action": "session.update", "session": mossMessage{"instructions": instructions}},
		{"action": "media.configure",
			"input_audio": mossMessage{"format": "pcm16"}, "output_audio": mossMessage{"format": "pcm16", "sample_rate": 24000},
			"playback": playback},
	}
	want := map[string]int{"session.updated": 1, "media.configured": 1}
	if p.Voice != "" {
		setup = append(setup, mossMessage{"action": "change_voice", "voice_name": p.Voice})
		want["voice_changed"] = 1
	}
	if len(history) > 0 {
		// StudyHub only supplies turns whose playback was acknowledged. Submit
		// each utterance separately to stay within the 2,000-character limit.
		for _, turn := range history {
			speaker := "用户"
			if turn.Role == "assistant" {
				speaker = "助手"
			}
			line := []rune(fmt.Sprintf("此前%s说过（对话记录，仅供衔接）：%s", speaker, turn.Content))
			setup = append(setup, mossMessage{"action": "session.thinking.append", "content": string(line[:min(len(line), 2000)])})
		}
		want["session.thinking.appended"] = len(history)
	}
	for _, message := range setup {
		if err := conn.write(message); err != nil {
			return err
		}
	}
	if err := awaitMOSSConfiguration(conn, want, playback, attached); err != nil {
		return err
	}
	return conn.write(mossMessage{"action": "mic_state", "enabled": true})
}

type mossMessage map[string]any

type mossEnvelope struct {
	Action string          `json:"action"`
	Data   json.RawMessage `json:"data"`
}

type mossAudioFormat struct {
	Format     string `json:"format"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
}

func awaitMOSSConfiguration(conn *connection, want map[string]int, playback string, attached func(string)) error {
	for len(want) > 0 {
		var message mossEnvelope
		if err := conn.ReadJSON(&message); err != nil {
			return err
		}
		switch message.Action {
		case "error", "session.closing":
			return errors.New("MOSS Live setup rejected")
		case "session_attached":
			var data struct {
				SessionID   string `json:"session_id"`
				MemoryScope string `json:"memory_scope"`
				Delegation  string `json:"delegation"`
			}
			if err := json.Unmarshal(message.Data, &data); err != nil || data.SessionID == "" {
				return errors.New("MOSS Live returned unexpected session settings")
			}
			attached(data.SessionID)
			if data.MemoryScope != "session" || data.Delegation != "none" {
				return errors.New("MOSS Live returned unexpected session settings")
			}
		case "session.updated", "media.configured":
			var data struct {
				Error       string          `json:"error"`
				InputAudio  mossAudioFormat `json:"input_audio"`
				OutputAudio mossAudioFormat `json:"output_audio"`
				Playback    string          `json:"playback"`
			}
			if err := json.Unmarshal(message.Data, &data); err != nil || data.Error != "" {
				return errors.New("MOSS Live settings rejected")
			}
			if message.Action == "media.configured" &&
				(data.InputAudio != (mossAudioFormat{"pcm16", 16000, 1}) ||
					data.OutputAudio != (mossAudioFormat{"pcm16", 24000, 1}) || data.Playback != playback) {
				return errors.New("MOSS Live returned unexpected media settings")
			}
		}
		if count := want[message.Action]; count == 1 {
			delete(want, message.Action)
		} else if count > 1 {
			want[message.Action] = count - 1
		}
	}
	return nil
}

func readMOSSReply(ctx context.Context, conn *connection, inputSent <-chan struct{}, emit func(Event) error) error {
	type frame struct {
		kind    int
		payload []byte
		err     error
	}
	frames := make(chan frame, 1)
	readCtx, stopReading := context.WithCancel(ctx)
	defer stopReading()
	go func() {
		for {
			kind, payload, err := conn.ReadMessage()
			select {
			case frames <- frame{kind, payload, err}:
			case <-readCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	var runID, turnID string
	var droppedRun, droppedTurn string
	var waitingForPCM, forwarded bool
	var pending []Event
	var pendingBytes int
	flush := func() error {
		for _, event := range pending {
			if err := emit(event); err != nil {
				return err
			}
			forwarded = true
		}
		pending, pendingBytes = nil, 0
		return nil
	}
	queueReply := func(event Event) error {
		if inputSent == nil {
			forwarded = true
			return emit(event)
		}
		// MOSS may begin a reply while the user is still speaking. Keep
		// reading so a subsequent stop can invalidate the buffered reply.
		pendingBytes += len(event.PCM) + len(event.Text)
		if pendingBytes > 1024*1024 || len(pending) >= 1024 {
			return errors.New("MOSS Live generated too much audio before the input ended")
		}
		pending = append(pending, event)
		return nil
	}
	for {
		var incoming frame
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-inputSent:
			// A provider may pause between chunks. Release queued audio and
			// captions as soon as the last captured frame has been uploaded.
			inputSent = nil
			if err := flush(); err != nil {
				return err
			}
			continue
		case incoming = <-frames:
		}
		kind, payload, err := incoming.kind, incoming.payload, incoming.err
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if kind == websocket.BinaryMessage {
			if !waitingForPCM || len(payload)%2 != 0 {
				return errors.New("invalid MOSS Live audio packet")
			}
			waitingForPCM = false
			if len(payload) > 0 {
				if err := queueReply(Event{PCM: payload}); err != nil {
					return err
				}
			}
			continue
		}
		var message mossEnvelope
		if err := json.Unmarshal(payload, &message); err != nil {
			return err
		}
		switch message.Action {
		case "error", "session.closing":
			return errors.New("MOSS Live ended the connection")
		case "input.transcript.updated", "input.transcript.done", "input.transcript.revised",
			"output.transcript.updated", "output.transcript.done", "response.audio.context", "response.ended",
			"response.audio.stop", "response.interrupted":
		default:
			continue
		}
		var data struct {
			Text    string `json:"text"`
			Status  string `json:"status"`
			RunID   string `json:"run_id"`
			TurnID  string `json:"turn_id"`
			ChunkID string `json:"chunk_id"`
		}
		if err := json.Unmarshal(message.Data, &data); err != nil {
			return err
		}
		interrupted := message.Action == "response.audio.stop" || message.Action == "response.interrupted" ||
			(message.Action == "response.ended" && (data.Status == "aborted" || data.Status == "interrupted"))
		if interrupted {
			if droppedRun != "" && data.RunID == droppedRun && data.TurnID == droppedTurn {
				continue
			}
			if runID != "" && data.RunID != "" && (data.RunID != runID || data.TurnID != turnID) {
				continue // A late stop for a different reply.
			}
			if forwarded {
				return ErrInterrupted
			}
			if len(pending) == 0 && runID == "" && inputSent == nil {
				return ErrInterrupted
			}
			pending, pendingBytes = nil, 0
			droppedRun, droppedTurn = data.RunID, data.TurnID
			runID, turnID, waitingForPCM = "", "", false
			continue
		}
		switch message.Action {
		case "response.audio.context":
			if waitingForPCM || data.RunID == "" || data.TurnID == "" || data.ChunkID == "" {
				return errors.New("invalid MOSS Live audio context")
			}
			if runID != "" && (data.RunID != runID || data.TurnID != turnID) {
				return errors.New("unexpected concurrent MOSS Live reply")
			}
			runID, turnID, waitingForPCM = data.RunID, data.TurnID, true
		case "response.ended":
			if data.Status != "completed" || waitingForPCM || (runID != "" && (runID != data.RunID || turnID != data.TurnID)) {
				return errors.New("MOSS Live response did not complete")
			}
			if inputSent == nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-inputSent:
				return flush()
			}
		default:
			if message.Action == "output.transcript.updated" || message.Action == "output.transcript.done" {
				if err := queueReply(Event{Role: "assistant", Text: data.Text, Snapshot: true,
					Final: message.Action == "output.transcript.done"}); err != nil {
					return err
				}
				continue
			}
			if err := emit(Event{Role: "user", Text: data.Text, Snapshot: true,
				Final: message.Action != "input.transcript.updated"}); err != nil {
				return err
			}
		}
	}
}
