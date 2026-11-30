package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/voice"
)

type mossDuplexProvider interface {
	RunDuplex(context.Context, string, <-chan voice.MOSSInput, func(voice.MOSSOutput) error) error
}

type mossBrowserControl struct {
	Type          string  `json:"type"`
	RunID         string  `json:"run_id"`
	TurnID        string  `json:"turn_id"`
	ChunkID       string  `json:"chunk_id"`
	Reason        string  `json:"reason"`
	PlayedAudioMS float64 `json:"played_audio_ms"`
}

type mossBrowserEvent struct {
	Type      string `json:"type"`
	Duplex    bool   `json:"duplex,omitempty"`
	Text      string `json:"text,omitempty"`
	Role      string `json:"role,omitempty"`
	CaptionID string `json:"caption_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	TurnID    string `json:"turn_id,omitempty"`
	ChunkID   string `json:"chunk_id,omitempty"`
	Status    string `json:"status,omitempty"`
}

func (s *Server) runMOSSBrowserVoice(parent context.Context, conn *websocket.Conn, p curriculum.Profile, model string, provider mossDuplexProvider) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	started := time.Now()
	input := make(chan voice.MOSSInput, 8)
	var clientEnded atomic.Bool
	conn.SetReadLimit(2048)
	_ = conn.SetReadDeadline(time.Now().Add(55 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(55 * time.Second))
	})
	go readMOSSBrowser(ctx, conn, input, cancel, &clientEnded)
	go pingMOSSBrowser(ctx, conn, cancel)

	bridge := mossBrowserOutput{conn: conn}
	instructions := llm.BuildSystemPromptForProfile(p, "general") + "用简短、自然的中文口语回答，一次讲清一个主要观点。"
	err := provider.RunDuplex(ctx, instructions, input, bridge.emit)
	status := voiceTurnStatus(ctx, err)
	if clientEnded.Load() && (err == nil || errors.Is(err, context.Canceled)) {
		status = "completed"
	}
	switch {
	case status == "timed_out":
		_ = bridge.write(mossBrowserEvent{Type: "session_error", Text: "实时语音会话已超时，请重新开始"}, nil)
	case status == "failed":
		_ = bridge.write(mossBrowserEvent{Type: "session_error", Text: "MOSS Live 连接中断，请重新开始"}, nil)
	}
	cancel()
	_ = conn.Close()

	if bridge.connection != nil {
		recordCtx, stop := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
		defer stop()
		usage := voice.Usage{Connection: bridge.connection}
		err := s.store.RecordVoiceUsage(recordCtx, store.VoiceTurnUsage{
			SessionID: uuid.NewString(), Turn: 1, Provider: "moss", Model: model, Source: "web",
			StartedMS: started.UnixMilli(), ElapsedMS: time.Since(started).Milliseconds(), Status: status,
			Usage: usage, Estimate: voice.EstimateCost("moss", model, usage),
		})
		if err != nil {
			log.Printf("record MOSS browser voice usage: %v", err)
		}
	}
}

func readMOSSBrowser(ctx context.Context, conn *websocket.Conn, input chan<- voice.MOSSInput, cancel context.CancelFunc, clientEnded *atomic.Bool) {
	defer close(input)
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				clientEnded.Store(true)
			} else {
				cancel()
			}
			return
		}
		message, ok := parseMOSSBrowserInput(kind, data)
		if !ok {
			continue
		}
		if message.Type == "end" {
			clientEnded.Store(true)
			return
		}
		select {
		case input <- message:
		case <-ctx.Done():
			return
		}
	}
}

func pingMOSSBrowser(ctx context.Context, conn *websocket.Conn, cancel context.CancelFunc) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, now.Add(5*time.Second)); err != nil {
				cancel()
				return
			}
		}
	}
}

func parseMOSSBrowserInput(kind int, data []byte) (voice.MOSSInput, bool) {
	if kind == websocket.BinaryMessage {
		if len(data) != voiceFrameBytes {
			return voice.MOSSInput{}, false
		}
		return voice.MOSSInput{Type: "audio", PCM: data}, true
	}
	var control mossBrowserControl
	if kind != websocket.TextMessage || json.Unmarshal(data, &control) != nil {
		return voice.MOSSInput{}, false
	}
	message := voice.MOSSInput{Type: control.Type}
	switch control.Type {
	case "end", "mute", "unmute":
		return message, true
	case "playback_completed", "playback_chunk_completed", "playback_stopped":
		if !validMOSSBrowserID(control.RunID) || !validMOSSBrowserID(control.TurnID) {
			return voice.MOSSInput{}, false
		}
		message.RunID, message.TurnID = control.RunID, control.TurnID
		switch control.Type {
		case "playback_chunk_completed":
			if !validMOSSBrowserID(control.ChunkID) {
				return voice.MOSSInput{}, false
			}
			message.ChunkID = control.ChunkID
		case "playback_stopped":
			if control.PlayedAudioMS < 0 || control.PlayedAudioMS > (15*time.Minute).Seconds()*1000 {
				return voice.MOSSInput{}, false
			}
			message.PlayedAudioMS = control.PlayedAudioMS
			switch control.Reason {
			case "client_stop", "buffer_limit":
				message.Reason = control.Reason
			default:
				message.Reason = "server_stop"
			}
		}
		return message, true
	default:
		return voice.MOSSInput{}, false
	}
}

func validMOSSBrowserID(id string) bool {
	return id != "" && len(id) <= 256 && strings.IndexFunc(id, unicode.IsControl) == -1
}

type mossBrowserReplyKey struct {
	runID  string
	turnID string
}

func hasMOSSBrowserReplyID(update voice.MOSSOutput) bool {
	return validMOSSBrowserID(update.RunID) && validMOSSBrowserID(update.TurnID)
}

type mossBrowserReply struct {
	key       mossBrowserReplyKey
	captionID string
	started   bool
	audioDone bool
	stopped   bool
	ended     bool
}

// The provider calls emit serially. Only write publishes WebSocket data messages.
type mossBrowserOutput struct {
	conn       *websocket.Conn
	connection *voice.ConnectionUsage
	sequence   int
	user       string
	users      map[string]string
	replies    map[mossBrowserReplyKey]*mossBrowserReply
	active     *mossBrowserReply
}

func (b *mossBrowserOutput) captionID(role string) string {
	b.sequence++
	return role + "-" + strconv.Itoa(b.sequence)
}

func (b *mossBrowserOutput) write(event mossBrowserEvent, pcm []byte) error {
	if err := b.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	if err := b.conn.WriteJSON(event); err != nil {
		return err
	}
	if event.Type == "audio_chunk" {
		return b.conn.WriteMessage(websocket.BinaryMessage, pcm)
	}
	return nil
}

func (b *mossBrowserOutput) userCaption(update voice.MOSSOutput) error {
	turn := update.Turn
	if !validMOSSBrowserID(turn) {
		turn = ""
	}
	id := b.users[turn]
	event := mossBrowserEvent{Type: "caption_partial", Role: "user", Text: truncateVoiceText(update.Text, 800)}
	if update.Type == "input.transcript.revised" && id == "" {
		// A revision updates a confirmed row and must not overwrite the live transcript.
		return nil
	}
	if id == "" {
		if b.user == "" {
			b.user = b.captionID("user")
		}
		id = b.user
	}
	if update.Type != "input.transcript.updated" {
		event.Type = "transcript"
		if b.user == id {
			b.user = ""
		}
		if turn != "" {
			if b.users == nil {
				b.users = make(map[string]string)
			}
			b.users[turn] = id
		}
	}
	event.CaptionID = id
	return b.write(event, nil)
}

func (b *mossBrowserOutput) replyFor(update voice.MOSSOutput) *mossBrowserReply {
	if hasMOSSBrowserReplyID(update) {
		key := mossBrowserReplyKey{runID: update.RunID, turnID: update.TurnID}
		if reply := b.replies[key]; reply != nil {
			return reply
		}
		if b.active == nil || b.active.key != (mossBrowserReplyKey{}) {
			b.active = &mossBrowserReply{captionID: b.captionID("assistant")}
		}
		b.active.key = key
		if b.replies == nil {
			b.replies = make(map[mossBrowserReplyKey]*mossBrowserReply)
		}
		b.replies[key] = b.active
		return b.active
	}
	if b.active == nil {
		b.active = &mossBrowserReply{captionID: b.captionID("assistant")}
	}
	return b.active
}

func (r *mossBrowserReply) event(kind string) mossBrowserEvent {
	return mossBrowserEvent{Type: kind, RunID: r.key.runID, TurnID: r.key.turnID, CaptionID: r.captionID}
}

func (b *mossBrowserOutput) replyCaption(reply *mossBrowserReply, kind, text string) error {
	if reply.stopped || reply.ended {
		return nil
	}
	event := reply.event(kind)
	event.Role = "assistant"
	event.Text = truncateVoiceText(text, 400)
	return b.write(event, nil)
}

func (b *mossBrowserOutput) startAudio(reply *mossBrowserReply) error {
	if reply.started {
		return nil
	}
	reply.started = true
	return b.write(reply.event("stream_start"), nil)
}

func (b *mossBrowserOutput) stopAudio(reply *mossBrowserReply) error {
	if reply.stopped {
		return nil
	}
	reply.stopped = true
	return b.write(reply.event("stream_stop"), nil)
}

func (b *mossBrowserOutput) endReply(reply *mossBrowserReply, status, text string) error {
	if reply.ended {
		return nil
	}
	if status != "completed" && reply.started {
		if err := b.stopAudio(reply); err != nil {
			return err
		}
	}
	reply.ended = true
	if b.active == reply {
		b.active = nil
	}
	event := reply.event("response_ended")
	event.Status = status
	event.Text = truncateVoiceText(text, 400)
	return b.write(event, nil)
}

func (b *mossBrowserOutput) emit(update voice.MOSSOutput) error {
	if update.Connection != nil {
		b.connection = update.Connection
		return nil
	}
	switch update.Type {
	case "response.audio.started", "response.audio.done", "response.audio.stop", "response.audio.context":
		if !hasMOSSBrowserReplyID(update) {
			return errors.New("invalid MOSS audio event")
		}
	}
	switch update.Type {
	case "ready":
		return b.write(mossBrowserEvent{Type: "ready", Duplex: true}, nil)
	case "input.speech.started":
		return b.write(mossBrowserEvent{Type: "speech_started"}, nil)
	case "input.speech.stopped":
		return b.write(mossBrowserEvent{Type: "processing"}, nil)
	case "input.transcript.updated", "input.transcript.done", "input.transcript.revised":
		return b.userCaption(update)
	case "output.transcript.updated":
		return b.replyCaption(b.replyFor(update), "caption_partial", update.Text)
	case "output.transcript.done":
		return b.replyCaption(b.replyFor(update), "assistant_transcript", update.Text)
	case "response.audio.started":
		return b.startAudio(b.replyFor(update))
	case "response.audio.context":
		if !validMOSSBrowserID(update.ChunkID) || len(update.PCM)%2 != 0 {
			return errors.New("invalid MOSS audio chunk")
		}
		reply := b.replyFor(update)
		if reply.stopped || reply.audioDone {
			return nil
		}
		if err := b.startAudio(reply); err != nil {
			return err
		}
		event := reply.event("audio_chunk")
		event.ChunkID = update.ChunkID
		return b.write(event, update.PCM)
	case "response.audio.done":
		reply := b.replyFor(update)
		if reply.audioDone || reply.stopped {
			return nil
		}
		reply.audioDone = true
		return b.write(reply.event("stream_end"), nil)
	case "response.audio.stop":
		return b.stopAudio(b.replyFor(update))
	case "response.ended":
		status := update.Status
		switch status {
		case "completed", "aborted", "failed":
		default:
			status = "failed"
		}
		return b.endReply(b.replyFor(update), status, "")
	case "response.interrupted":
		return b.endReply(b.replyFor(update), "interrupted", update.Text)
	case "error":
		return b.write(mossBrowserEvent{Type: "turn_error", Text: "MOSS Live 暂时无法处理本轮语音，请再试一次"}, nil)
	default:
		return nil
	}
}
