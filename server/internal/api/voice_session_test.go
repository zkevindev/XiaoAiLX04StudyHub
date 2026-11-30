package api

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/voice"
	"github.com/xiaoailx04/studyhub/internal/weather"
)

func TestVoiceSessionAuthorizationAndConfiguration(t *testing.T) {
	s, _ := customServer(t)
	const route = "/api/v1/ws/voice"
	for _, tc := range []struct {
		auth, suffix string
		status       int
	}{{"", "", 401}, {"parent", "", 401}, {"device", "?school_grade=10", 400}, {"device", "", 503}} {
		result := customRequest(s, http.MethodGet, route+tc.suffix, "", tc.auth)
		if result.Code != tc.status {
			t.Fatalf("%s / %s: got %d, want %d", tc.auth, tc.suffix, result.Code, tc.status)
		}
	}
	s.cfg.VoiceProvider = "openai"
	s.cfg.VoiceOpenAIKey, s.cfg.VoiceOpenAIModel, s.cfg.VoiceOpenAIVoice = "test", "model", "marin"
	if p, err := s.liveVoiceProvider(""); err != nil {
		t.Fatal(err)
	} else if _, ok := p.(voice.OpenAI); !ok {
		t.Fatalf("got %T", p)
	}
	s.cfg.VoiceProvider = "gemini"
	s.cfg.VoiceGeminiKey, s.cfg.VoiceGeminiModel = "test", "models/test-live"
	if p, err := s.liveVoiceProvider(""); err != nil {
		t.Fatal(err)
	} else if _, ok := p.(voice.Gemini); !ok {
		t.Fatalf("got %T", p)
	}
	s.cfg.VoiceProvider = "moss"
	w := customRequest(s, http.MethodGet, route, "", "device")
	if w.Code != 503 {
		t.Fatalf("MOSS without credentials: got %d, want 503", w.Code)
	}
	s.cfg.VoiceMOSSKey, s.cfg.VoiceMOSSModel, s.cfg.VoiceMOSSVoice = "test", "moss-live-1.0", "fixture-voice"
	if p, err := s.liveVoiceProvider(""); err != nil {
		t.Fatal(err)
	} else if got, ok := p.(voice.MOSS); !ok || got.Model != "moss-live-1.0" || got.Voice != "fixture-voice" {
		t.Fatalf("got %T with unexpected MOSS configuration", p)
	}
}

func TestBrowserVoiceTrialSupportsCascade(t *testing.T) {
	s, _ := customServer(t)
	turns := []struct {
		question, facts, reply string
		day                    weather.Day
	}{
		{question: "为什么月亮有时是弯的？", reply: "因为我们每天看到的月亮亮面大小不同。"},
		{question: "杭州的天气。", facts: "杭州，当前晴朗，21 摄氏度。", reply: "杭州当前晴朗，气温 21 摄氏度。", day: weather.Current},
		{question: "明天呢？", facts: "杭州，明天多云，18 摄氏度。", reply: "杭州明天多云，气温 18 摄氏度。", day: weather.Tomorrow},
	}
	transcripts := make(chan string, len(turns))
	replies := make(map[string]struct{ facts, reply string }, len(turns))
	for _, turn := range turns {
		transcripts <- turn.question
		replies[turn.question] = struct{ facts, reply string }{turn.facts, turn.reply}
	}
	close(transcripts)
	weatherCalls := make(chan weather.Question, len(turns))
	s.weather = weatherAnswerFunc(func(_ context.Context, query weather.Question) (string, error) {
		weatherCalls <- query
		for _, turn := range turns {
			if turn.facts != "" && turn.day == query.Day && query.Place == "杭州" {
				return turn.facts, nil
			}
		}
		return "", weather.ErrUnknownPlace
	})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/audio/transcriptions" {
			audio, _, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			defer audio.Close()
			header := make([]byte, 4)
			if _, err := io.ReadFull(audio, header); err != nil || string(header) != "RIFF" {
				t.Errorf("expected WAV input: %q (%v)", header, err)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"text": <-transcripts})
			return
		}
		var body struct {
			Model    string         `json:"model"`
			Messages []llm.ChatTurn `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) < 2 || body.Model != "test-model" {
			t.Errorf("expected active model and transcribed question: %+v (%v)", body, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		question := body.Messages[len(body.Messages)-1].Content
		got, known := replies[question]
		if !known || (got.facts != "" && !strings.Contains(body.Messages[0].Content, got.facts)) {
			t.Errorf("model input did not contain the expected question and facts: %+v", body)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": got.reply}}}})
	}))
	defer upstream.Close()
	s.asr, s.cfg.ASRBaseURL = asr.NewClient(), upstream.URL+"/v1"
	profileID := llmFixture(t, s, upstream.URL+"/v1")
	res := customRequest(s, http.MethodPut, "/api/v1/admin/llm/active", llmBody(t, map[string]any{"profile_id": profileID}), "parent")
	if res.Code != http.StatusOK {
		t.Fatal(res.Body.String())
	}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/v1/admin/ws/voice?provider=cascade",
		http.Header{"Cookie": {"studyhub_admin=" + s.adminSessionToken()}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	read := func(want string) voiceEvent {
		t.Helper()
		var event voiceEvent
		if err := ws.ReadJSON(&event); err != nil || event.Type != want {
			t.Fatalf("wanted %q, got %+v (%v)", want, event, err)
		}
		return event
	}
	read("ready")
	frame := make([]byte, voiceFrameBytes)
	for i := 0; i < len(frame); i += 2 {
		binary.LittleEndian.PutUint16(frame[i:], 800)
	}
	for _, turn := range turns {
		for range voiceStartFrames {
			if err := ws.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				t.Fatal(err)
			}
		}
		read("speech_started")
		if err := ws.WriteJSON(voiceEvent{Type: "commit"}); err != nil {
			t.Fatal(err)
		}
		read("processing")
		if got := read("transcript").Text; got != turn.question {
			t.Fatalf("unexpected transcript: %q", got)
		}
		if got := read("reply"); got.Text != turn.reply || !strings.HasPrefix(got.AudioURL, "/api/v1/tts?") {
			t.Fatalf("unexpected text or TTS path: %+v", got)
		}
		if err := ws.WriteJSON(voiceEvent{Type: "listen"}); err != nil {
			t.Fatal(err)
		}
		read("listening")
	}
	if len(weatherCalls) != 2 {
		t.Fatalf("wanted two weather lookups, got %d", len(weatherCalls))
	}
	for _, turn := range turns[1:] {
		if got := <-weatherCalls; got.Place != "杭州" || got.Day != turn.day {
			t.Fatalf("unexpected city or forecast date: %+v", got)
		}
	}
}

type testVoiceProvider struct {
	turns     atomic.Int32
	histories chan []llm.ChatTurn
	cancelled chan struct{}
}

func (p *testVoiceProvider) Run(ctx context.Context, _ string, history []llm.ChatTurn, input <-chan []byte, emit func(voice.Event) error) error {
	first := p.turns.Add(1) == 1
	p.histories <- append([]llm.ChatTurn(nil), history...)
	count := 0
	for frame := range input {
		count += len(frame)
	}
	if count != (voiceStartFrames+voiceQuietFrames)*voiceFrameBytes && count != voiceStartFrames*voiceFrameBytes {
		return context.Canceled
	}
	for _, event := range []voice.Event{
		{Role: "user", Text: "你好"},
		{Role: "assistant", Text: "Hel", Snapshot: true},
		{Role: "assistant", Text: "Hello ", Snapshot: true},
		{Role: "assistant", Text: "there"},
		{PCM: []byte{0x13, 0, 0x14, 0}},
	} {
		if err := emit(event); err != nil {
			return err
		}
	}
	if first {
		<-ctx.Done()
		p.cancelled <- struct{}{}
		return ctx.Err()
	}
	return nil
}

func TestVoiceSessionStreamsAndCancels(t *testing.T) {
	s, _ := customServer(t)
	provider := &testVoiceProvider{histories: make(chan []llm.ChatTurn, 4), cancelled: make(chan struct{}, 1)}
	httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := voiceUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		s.runVoiceSession(r.Context(), conn, curriculum.ResolveProfile("", "", "", ""), "cat", provider, "web", nil)
	}))
	defer httpServer.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpServer.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(8 * time.Second))
	read := func(want string) voiceEvent {
		t.Helper()
		var event voiceEvent
		if err := ws.ReadJSON(&event); err != nil || event.Type != want {
			t.Fatalf("wanted %q, got %#v (%v)", want, event, err)
		}
		return event
	}
	control := func(kind string) {
		t.Helper()
		if err := ws.WriteJSON(voiceEvent{Type: kind}); err != nil {
			t.Fatal(err)
		}
	}
	say := func(manual bool) {
		t.Helper()
		loud := make([]byte, voiceFrameBytes)
		for i := 0; i < len(loud); i += 2 {
			binary.LittleEndian.PutUint16(loud[i:], 800)
		}
		quiet := make([]byte, voiceFrameBytes)
		frames := voiceStartFrames + voiceQuietFrames
		if manual {
			frames = voiceStartFrames
		}
		for i := 0; i < frames; i++ {
			frame := quiet
			if i < voiceStartFrames {
				frame = loud
			}
			if err := ws.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				t.Fatal(err)
			}
		}
		if manual {
			control("commit")
		}
	}
	beforeAudio := func() {
		t.Helper()
		read("speech_started")
		read("processing")
		read("caption_partial")
		read("caption_partial")
		read("caption_partial")
		if got := read("caption_partial").Text; got != "Hello there" {
			t.Fatalf("caption spacing: %q", got)
		}
		read("stream_start")
		kind, data, err := ws.ReadMessage()
		if kind != websocket.BinaryMessage || string(data) != "\x13\x00\x14\x00" || err != nil {
			t.Fatalf("bad PCM frame: %d %x %v", kind, data, err)
		}
	}
	read("ready")
	control("mute")
	read("listening")
	say(false) // Quiet at the transport level: even loud samples are ignored while muted.
	control("unmute")
	read("listening")
	say(false)
	beforeAudio()
	control("interrupt")
	read("interrupted")
	select {
	case <-time.After(2 * time.Second):
		t.Fatal("provider did not receive cancellation")
	case <-provider.cancelled:
	}
	say(true)
	beforeAudio()
	read("transcript")
	read("assistant_transcript")
	read("stream_end")
	control("listen")
	read("listening")
	say(false)
	beforeAudio()
	for i := 0; i < 3; i++ {
		history := <-provider.histories
		if i < 2 && len(history) != 0 {
			t.Fatalf("interrupted reply entered context: %#v", history)
		}
		if i == 2 && (len(history) != 2 || history[1].Content != "Hello there") {
			t.Fatalf("played reply missing from history: %#v", history)
		}
	}
	control("end")
}

func TestVoiceVADPreRollAndWAV(t *testing.T) {
	var vad voiceVAD
	quiet := make([]byte, voiceFrameBytes)
	loud := make([]byte, voiceFrameBytes)
	for i := 0; i < len(loud); i += 2 {
		binary.LittleEndian.PutUint16(loud[i:], 1200)
	}
	for i := 0; i < 25; i++ {
		if start, chunk, end := vad.push(quiet); start || end || chunk != nil {
			t.Fatal("silence opened a turn")
		}
	}
	for i := 0; i < voiceStartFrames-1; i++ {
		if start, _, _ := vad.push(loud); start {
			t.Fatal("speech started too early")
		}
	}
	start, data, end := vad.push(loud)
	if !start || end || len(data) != voiceFrameBytes*voiceLeadFrames || data[0] != 0 ||
		binary.LittleEndian.Uint16(data[(voiceLeadFrames-voiceStartFrames)*voiceFrameBytes:]) != 1200 {
		t.Fatal("pre-roll not preserved")
	}
	wav := asr.WAVFromPCM16(data)
	if string(wav[0:4]) != "RIFF" || string(wav[36:40]) != "data" ||
		binary.LittleEndian.Uint32(wav[24:]) != voiceSampleRate ||
		binary.LittleEndian.Uint32(wav[40:]) != uint32(len(data)) {
		t.Fatal("invalid WAV")
	}
}

func TestVoiceVADEndingKeepsShortPauses(t *testing.T) {
	quiet := make([]byte, voiceFrameBytes)
	loud := make([]byte, voiceFrameBytes)
	for i := 0; i < len(loud); i += 2 {
		binary.LittleEndian.PutUint16(loud[i:], 800)
	}
	for _, frames := range []int{voiceDeviceQuietFrames, voiceQuietFrames} {
		vad := voiceVAD{quietLimit: frames}
		for range voiceStartFrames {
			vad.push(loud)
		}
		for range 20 { // 400 ms between phrases is still part of the turn.
			if _, _, done := vad.push(quiet); done {
				t.Fatal("short mid-sentence pause closed the turn")
			}
		}
		vad.push(loud)
		for i := 1; i <= frames; i++ {
			if _, _, done := vad.push(quiet); done != (i == frames) {
				t.Fatalf("wrong end-of-turn timing at frame %d of %d", i, frames)
			}
		}
	}
}
