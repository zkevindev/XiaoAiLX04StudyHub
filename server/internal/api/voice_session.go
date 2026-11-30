package api

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/voice"
)

const (
	voiceSampleRate        = 16000
	voiceFrameBytes        = 640 // 20 ms of mono PCM16
	voiceLeadFrames        = 12
	voiceStartFrames       = 6
	voiceQuietFrames       = 50
	voiceDeviceQuietFrames = 30
	voiceUploadTailFrames  = 8
	voiceMaxFrames         = 600
)

type voiceEvent struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	AudioURL    string `json:"audio_url,omitempty"`
	AudioFormat string `json:"audio_format,omitempty"`
	Role        string `json:"role,omitempty"`
}

type voiceFrame struct {
	kind int
	data []byte
}

type voiceResult struct {
	turn  int
	event voiceEvent
	pcm   []byte
}

var voiceUpgrader = websocket.Upgrader{HandshakeTimeout: 5 * time.Second}

func (s *Server) handleVoiceSession(w http.ResponseWriter, r *http.Request) {
	if !s.isDeviceAuthed(r) {
		writeError(w, http.StatusUnauthorized, "未授权设备访问")
		return
	}
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.serveVoiceSession(w, r, p, r.URL.Query().Get("pet"), "", "lx04")
}

func (s *Server) handleBrowserVoiceSession(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := s.currentProfile()
	pet := s.store.GetSetting("pet_kind")
	if child := s.resolveChildProfile(r); child.ID > 1 {
		p = child.CurriculumProfile()
		pet = child.PetKind
	}
	s.serveVoiceSession(w, r, p, pet, q.Get("provider"), "web")
}

func (s *Server) serveVoiceSession(w http.ResponseWriter, r *http.Request, p curriculum.Profile, pet, providerID, source string) {
	cascadeStreaming := r.URL.Query().Get("cascade_stream") == "1"
	provider, err := s.selectVoiceProvider(providerID, cascadeStreaming)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	select {
	case s.voiceSessions <- struct{}{}:
		defer func() { <-s.voiceSessions }()
	default:
		writeError(w, http.StatusServiceUnavailable, "语音会话已满")
		return
	}
	if _, ok := petTTSVoice(pet); !ok {
		pet = "cat"
	}
	conn, err := voiceUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	if moss, ok := provider.(voice.MOSS); ok && source == "web" && providerID == "moss" && r.URL.Query().Get("duplex") == "1" {
		s.runMOSSBrowserVoice(ctx, conn, p, moss.Model, moss)
		return
	}
	var cascade *cascadeVoiceOptions
	if provider == nil && cascadeStreaming {
		opts := s.effectiveASROptions()
		opts.OnlyFirstUploadPreview = source == "lx04"
		cascade = &cascadeVoiceOptions{
			asr: opts, streamPCM: source == "lx04" && r.URL.Query().Get("cascade_pcm") == "1" && s.tts != nil,
		}
	}
	s.runVoiceSession(ctx, conn, p, pet, provider, source, cascade)
}

func (s *Server) runVoiceSession(parent context.Context, conn *websocket.Conn, p curriculum.Profile, pet string, provider voice.LiveProvider, source string, cascade *cascadeVoiceOptions) {
	ctx, stop := context.WithCancel(parent)
	defer stop()
	sessionID := uuid.NewString()
	providerID, model := voiceUsageIdentity(provider)
	conn.SetReadLimit(1024)
	_ = conn.SetReadDeadline(time.Now().Add(55 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(55 * time.Second))
	})
	in := make(chan voiceFrame, 8)
	go func() {
		defer stop()
		for {
			kind, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			select {
			case in <- voiceFrame{kind, data}:
			case <-ctx.Done():
				return
			}
		}
	}()

	write := func(event voiceEvent) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(event) == nil
	}
	if !write(voiceEvent{Type: "ready"}) {
		return
	}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	results := make(chan voiceResult, 2)
	var cancelTurn context.CancelFunc = func() {}
	var input chan []byte
	stopTurn := func() {
		cancelTurn()
		if input != nil {
			close(input)
			input = nil
		}
	}
	defer stopTurn()
	quietFrames := voiceQuietFrames
	if source == "lx04" {
		quietFrames = voiceDeviceQuietFrames
	}
	offlineDeviceASR := source == "lx04" && cascade != nil && cascade.asr.RealtimeURL == ""
	emptyVAD := voiceVAD{quietLimit: quietFrames, trimTrailingQuiet: offlineDeviceASR}
	vad := emptyVAD
	var history []llm.ChatTurn
	var question, answer string
	turn, listening, muted, awaitingPlayback := 0, true, false, false
	finishInput := func() bool {
		if !listening || input == nil {
			return true
		}
		listening = false
		if !write(voiceEvent{Type: "processing"}) {
			return false
		}
		close(input)
		input = nil
		return true
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		case frame := <-in:
			if frame.kind == websocket.TextMessage {
				var control voiceEvent
				if json.Unmarshal(frame.data, &control) != nil {
					return
				}
				switch control.Type {
				case "end":
					return
				case "commit":
					if !finishInput() {
						return
					}
				case "mute", "unmute":
					muted = control.Type == "mute"
					if listening {
						stopTurn()
						turn++
						vad = emptyVAD
						if !write(voiceEvent{Type: "listening"}) {
							return
						}
					}
				case "interrupt":
					stopTurn()
					turn++
					awaitingPlayback, listening = false, true
					vad = emptyVAD
					if !write(voiceEvent{Type: "interrupted"}) {
						return
					}
				case "listen", "listen_without_history":
					if control.Type == "listen_without_history" && cascade == nil {
						return
					}
					if awaitingPlayback {
						if control.Type == "listen" && question != "" && answer != "" {
							history = append(history, llm.ChatTurn{Role: "user", Content: question}, llm.ChatTurn{Role: "assistant", Content: answer})
							if len(history) > 12 {
								history = append([]llm.ChatTurn(nil), history[len(history)-12:]...)
							}
						}
						awaitingPlayback, listening = false, true
						vad = emptyVAD
						if !write(voiceEvent{Type: "listening"}) {
							return
						}
					}
				default:
					return
				}
				continue
			}
			if frame.kind != websocket.BinaryMessage || len(frame.data) != voiceFrameBytes {
				return
			}
			if !listening || muted {
				continue
			}
			started, pcm, finished := vad.push(frame.data)
			if started {
				if !write(voiceEvent{Type: "speech_started"}) {
					return
				}
				turn++
				question, answer = "", ""
				var turnCtx context.Context
				turnCtx, cancelTurn = context.WithTimeout(ctx, 70*time.Second)
				input = make(chan []byte, voiceMaxFrames)
				record := store.VoiceTurnUsage{
					SessionID: sessionID, Turn: turn, Provider: providerID, Model: model, Source: source,
				}
				go s.runVoiceTurn(ctx, turnCtx, p, pet, history, provider, input, results, record, cascade)
			}
			if input != nil && pcm != nil {
				input <- pcm
			}
			if finished && !finishInput() {
				return
			}
		case result := <-results:
			if result.turn != turn {
				continue
			}
			if len(result.pcm) > 0 {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if conn.WriteMessage(websocket.BinaryMessage, result.pcm) != nil {
					return
				}
				continue
			}
			event := result.event
			switch event.Type {
			case "transcript":
				question = event.Text
			case "assistant_transcript":
				answer = event.Text
			case "reply":
				answer = event.Text
				stopTurn()
				awaitingPlayback = true
			case "stream_end":
				stopTurn()
				awaitingPlayback = true
			case "turn_error":
				stopTurn()
				turn++
				listening = true
				vad = emptyVAD
			}
			if !write(event) {
				return
			}
		}
	}
}

func (s *Server) runVoiceTurn(sessionCtx, ctx context.Context, p curriculum.Profile, pet string,
	history []llm.ChatTurn, provider voice.LiveProvider, input <-chan []byte, results chan<- voiceResult, record store.VoiceTurnUsage, cascade *cascadeVoiceOptions) {
	sendResult := func(event voiceEvent, pcm []byte) bool {
		select {
		case results <- voiceResult{turn: record.Turn, event: event, pcm: pcm}:
			return true
		case <-sessionCtx.Done():
			return false
		}
	}
	send := func(event voiceEvent) bool { return sendResult(event, nil) }
	if cascade != nil {
		var sendPCM func([]byte) bool
		if cascade.streamPCM {
			sendPCM = func(pcm []byte) bool {
				select {
				case <-ctx.Done():
					return false
				case results <- voiceResult{turn: record.Turn, pcm: pcm}:
					return true
				}
			}
		}
		s.runStreamingCascadeTurn(ctx, p, pet, history, cascade.asr, input, send, sendPCM)
		return
	}
	if provider != nil {
		started := time.Now()
		err := streamLiveVoice(ctx, provider, p, history, input, sendResult, &record.Usage)
		record.StartedMS, record.ElapsedMS = started.UnixMilli(), time.Since(started).Milliseconds()
		record.Status = voiceTurnStatus(ctx, err)
		if record.Provider != "" {
			record.Estimate = voice.EstimateCost(record.Provider, record.Model, record.Usage)
			// Disconnecting from the client also cancels the turn context.
			// Keep already observed usage on interrupted or timed-out calls.
			writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if err := s.store.RecordVoiceUsage(writeCtx, record); err != nil {
				log.Printf("record voice usage for %s: %v", record.Provider, err)
			}
		}
		if err == nil {
			send(voiceEvent{Type: "stream_end"})
		} else if sessionCtx.Err() == nil {
			message := "语音模型未完成本轮，请再试一次"
			switch {
			case record.Status == "timed_out":
				message = "本轮等待语音模型超时，请再试一次"
			case record.Status == "interrupted":
				message = "语音模型中断了本轮，请再说一次"
			case errors.Is(err, errVoiceNoAudio):
				message = "语音模型未返回音频，已保留收到的字幕"
			}
			send(voiceEvent{Type: "turn_error", Text: message})
		}
		return
	}
	var pcm []byte
collect:
	for {
		select {
		case <-ctx.Done():
			send(voiceEvent{Type: "turn_error", Text: "本轮语音处理已超时"})
			return
		case frame, ok := <-input:
			if !ok {
				break collect
			}
			pcm = append(pcm, frame...)
		}
	}
	text, err := s.asr.Transcribe(ctx, s.effectiveASROptions(), "speech.wav", asr.WAVFromPCM16(pcm))
	if err != nil {
		send(voiceEvent{Type: "turn_error", Text: "语音识别暂时不可用，请再试一次"})
		return
	}
	text = voiceTextLimit(text, 800)
	if text == "" {
		send(voiceEvent{Type: "turn_error", Text: "没有听清，请再说一次"})
		return
	}
	if !send(voiceEvent{Type: "transcript", Text: text}) {
		return
	}
	opts := s.llmOptionsForPurpose("voice_chat")
	answer, _, weatherHandled, err := s.answerWeather(ctx, opts, text, history)
	if !weatherHandled {
		client := s.llm
		if client == nil {
			client = llm.NewClient()
		}
		var lastCaption time.Time
		opts.OnText = func(update string) error {
			if time.Since(lastCaption) < 80*time.Millisecond {
				return nil
			}
			lastCaption = time.Now()
			if !send(voiceEvent{Type: "caption_partial", Text: truncateVoiceText(update, 400), Role: "assistant"}) {
				return context.Canceled
			}
			return nil
		}
		answer, err = client.AskWithHistoryForProfile(ctx, opts, p, "general", history, text)
	}
	answer = voiceTextLimit(answer, 400)
	if err != nil || answer == "" {
		message := "回复暂时不可用，请再试一次"
		if weatherHandled {
			message = "天气查询暂时无法完成，请稍后重试"
		}
		send(voiceEvent{Type: "turn_error", Text: message})
		return
	}
	send(voiceEvent{Type: "reply", Text: answer, AudioURL: s.ttsURL(answer, "zh") + "&pet=" + pet})
}

func streamLiveVoice(ctx context.Context, provider voice.LiveProvider, p curriculum.Profile, history []llm.ChatTurn,
	input <-chan []byte, send func(voiceEvent, []byte) bool, usage *voice.Usage) error {
	started := false
	var question, answer string
	instructions := llm.BuildSystemPromptForProfile(p, "general") + "用简短、自然的中文口语回答，一次讲清一个主要观点。"
	err := provider.Run(ctx, instructions, history, input, func(update voice.Event) error {
		if update.Usage != nil {
			usage.Merge(*update.Usage)
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if update.Role != "" {
			target, limit := &question, 800
			if update.Role == "assistant" {
				target, limit = &answer, 400
			}
			if update.Final || update.Snapshot {
				*target = truncateVoiceText(update.Text, limit)
			} else {
				*target = truncateVoiceText(*target+update.Text, limit)
			}
			if !send(voiceEvent{Type: "caption_partial", Text: *target, Role: update.Role}, nil) {
				return context.Canceled
			}
		}
		if len(update.PCM) > 0 && !started {
			started = true
			if !send(voiceEvent{Type: "stream_start"}, nil) {
				return context.Canceled
			}
		}
		for offset := 0; offset < len(update.PCM); offset += 1920 {
			end := min(offset+1920, len(update.PCM))
			if !send(voiceEvent{}, update.PCM[offset:end]) {
				return context.Canceled
			}
		}
		return nil
	})
	if question = strings.TrimSpace(question); question != "" {
		send(voiceEvent{Type: "transcript", Text: question}, nil)
	}
	if answer = strings.TrimSpace(answer); answer != "" {
		send(voiceEvent{Type: "assistant_transcript", Text: answer}, nil)
	}
	if err != nil {
		return err
	}
	if !started {
		return errVoiceNoAudio
	}
	return nil
}

var errVoiceNoAudio = errors.New("realtime model produced no audio")

func voiceUsageIdentity(provider voice.LiveProvider) (string, string) {
	switch p := provider.(type) {
	case voice.OpenAI:
		return "openai", p.Model
	case voice.Gemini:
		return "gemini", p.Model
	case voice.MOSS:
		return "moss", p.Model
	default:
		return "", ""
	}
}

func voiceTurnStatus(ctx context.Context, err error) string {
	switch {
	case err == nil:
		return "completed"
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		return "timed_out"
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, context.Canceled), errors.Is(err, voice.ErrInterrupted):
		return "interrupted"
	default:
		return "failed"
	}
}

func voiceTextLimit(value string, limit int) string {
	return truncateVoiceText(strings.TrimSpace(value), limit)
}

func truncateVoiceText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}

// voiceVAD counts samples in fixed frames and preserves the start of speech.
type voiceVAD struct {
	lead                                   [voiceLeadFrames][voiceFrameBytes]byte
	next, frames, candidate, quiet, spoken int
	noise                                  float64
	quietLimit                             int
	trimTrailingQuiet                      bool
	pendingQuiet                           []byte
}

func (v *voiceVAD) push(frame []byte) (started bool, pcm []byte, finished bool) {
	var energy float64
	for i := 0; i < len(frame); i += 2 {
		x := float64(int16(binary.LittleEndian.Uint16(frame[i:])))
		energy += x * x
	}
	rms := math.Sqrt(energy / (voiceFrameBytes / 2))
	threshold := math.Max(100, v.noise*1.8+16)
	if v.spoken == 0 {
		copy(v.lead[v.next][:], frame)
		v.next = (v.next + 1) % voiceLeadFrames
		v.frames = min(v.frames+1, voiceLeadFrames)
		if rms < threshold {
			v.candidate = 0
			v.noise = v.noise*.9 + rms*.1
			return false, nil, false
		}
		v.candidate++
		if v.candidate < voiceStartFrames {
			return false, nil, false
		}
		lead := make([]byte, 0, voiceLeadFrames*voiceFrameBytes)
		for i := 0; i < v.frames; i++ {
			lead = append(lead, v.lead[(v.next+voiceLeadFrames-v.frames+i)%voiceLeadFrames][:]...)
		}
		v.spoken = v.frames
		return true, lead, false
	}
	v.spoken++
	if rms < threshold*.7 {
		v.quiet++
	} else {
		v.quiet = 0
	}
	limit := v.quietLimit
	if limit == 0 {
		limit = voiceQuietFrames
	}
	finished = v.quiet >= limit || v.spoken >= voiceMaxFrames
	if v.trimTrailingQuiet && v.quiet > voiceUploadTailFrames {
		// Keep listening for the same pause. Only upload extra quiet frames
		// if speech resumes and they become part of the middle of the turn.
		if !finished {
			v.pendingQuiet = append(v.pendingQuiet, frame...)
		}
		return false, nil, finished
	}
	if len(v.pendingQuiet) != 0 {
		frame = append(v.pendingQuiet, frame...)
		v.pendingQuiet = nil
	}
	return false, frame, finished
}
