package voice

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/llm"
)

type OpenAI struct {
	Key, Model, Voice string
	endpoint          string // override for protocol tests
}

const openAITranscriptionModel = "gpt-4o-mini-transcribe"

func (p OpenAI) Run(ctx context.Context, instructions string, history []llm.ChatTurn, input <-chan []byte, emit func(Event) error) error {
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "wss://api.openai.com/v1/realtime"
	}
	conn, err := dial(ctx, endpoint+"?model="+url.QueryEscape(p.Model), http.Header{
		"Authorization": {"Bearer " + p.Key},
	})
	if err != nil {
		return err
	}
	defer conn.close()
	format := map[string]any{"type": "audio/pcm", "rate": 24000}
	if err := conn.write(map[string]any{"type": "session.update", "session": map[string]any{
		"type": "realtime", "instructions": instructions, "output_modalities": []string{"audio"},
		"audio": map[string]any{
			"input": map[string]any{"format": format, "turn_detection": nil,
				"transcription": map[string]string{"model": openAITranscriptionModel}},
			"output": map[string]any{"format": format, "voice": p.Voice},
		},
	}}); err != nil {
		return err
	}
	for {
		event, err := readOpenAI(conn)
		if err != nil {
			return err
		}
		if event.Type == "session.updated" {
			break
		}
	}
	for _, item := range history {
		kind := "input_text"
		if item.Role == "assistant" {
			kind = "output_text"
		}
		if err := conn.write(map[string]any{"type": "conversation.item.create", "item": map[string]any{
			"type": "message", "role": item.Role, "content": []map[string]string{{"type": kind, "text": item.Content}},
		}}); err != nil {
			return err
		}
	}
	var resampler upsample16to24
	if err := sendInput(ctx, input, func(frame []byte) error {
		return conn.write(map[string]any{"type": "input_audio_buffer.append", "audio": resampler.convert(frame)})
	}); err != nil {
		return err
	}
	for _, kind := range []string{"input_audio_buffer.commit", "response.create"} {
		if err := conn.write(map[string]string{"type": kind}); err != nil {
			return err
		}
	}
	var transcriptDone, audioDone bool
	for {
		event, err := readOpenAI(conn)
		if err != nil {
			if audioDone {
				return nil
			}
			return err
		}
		var update Event
		switch event.Type {
		case "conversation.item.input_audio_transcription.delta":
			update = Event{Role: "user", Text: event.Delta}
		case "conversation.item.input_audio_transcription.completed":
			transcriptDone = true
			var usage openAIUsage
			if json.Unmarshal(event.Usage, &usage) == nil {
				report := &Transcription{Model: openAITranscriptionModel}
				switch usage.Type {
				case "tokens":
					tokens := usage.tokens(event.ItemID)
					report.Tokens = &tokens
				case "duration":
					report.Seconds = usage.Seconds
				}
				if report.Tokens != nil || report.Seconds != nil {
					_ = emit(Event{Usage: &Usage{Transcription: report}})
				}
			}
			update = Event{Role: "user", Text: event.Transcript, Final: true}
		case "conversation.item.input_audio_transcription.failed":
			transcriptDone = true
		case "response.output_audio_transcript.delta":
			update = Event{Role: "assistant", Text: event.Delta}
		case "response.output_audio_transcript.done":
			update = Event{Role: "assistant", Text: event.Transcript, Final: true}
		case "response.output_audio.delta":
			update = Event{PCM: event.Audio}
		case "response.done":
			var usage openAIUsage
			if json.Unmarshal(event.Response.Usage, &usage) == nil &&
				(usage.Input != nil || usage.Output != nil || usage.Total != nil) {
				report := usage.tokens(event.Response.ID)
				_ = emit(Event{Usage: &Usage{Generation: &report}})
			}
			if event.Response.Status == "cancelled" {
				return ErrInterrupted
			}
			if event.Response.Status != "completed" {
				return errors.New("OpenAI did not complete the response")
			}
			audioDone = true
			if !transcriptDone {
				// Input transcription is independent of the generation and may finish later.
				_ = conn.SetReadDeadline(shortDeadline(ctx))
			}
		}
		if update.Role != "" || len(update.PCM) > 0 {
			if err := emit(update); err != nil {
				return err
			}
		}
		if audioDone && transcriptDone {
			return nil
		}
	}
}

type openAIEvent struct {
	Type       string
	Delta      string
	Transcript string
	ItemID     string `json:"item_id"`
	Usage      json.RawMessage
	Response   struct {
		ID, Status string
		Usage      json.RawMessage
	}
	Audio []byte `json:"-"`
}

func readOpenAI(conn *connection) (openAIEvent, error) {
	var event openAIEvent
	if err := conn.ReadJSON(&event); err != nil {
		return openAIEvent{}, err
	}
	switch event.Type {
	case "error":
		return event, errors.New("OpenAI Realtime returned an error")
	case "response.output_audio.delta":
		audio, err := decodePCM(event.Delta)
		event.Audio = audio
		return event, err
	}
	return event, nil
}

type openAIUsage struct {
	Type         string
	Seconds      *float64
	Input        *int64 `json:"input_tokens"`
	Output       *int64 `json:"output_tokens"`
	Total        *int64 `json:"total_tokens"`
	InputDetails struct {
		Cached        *int64           `json:"cached_tokens"`
		CachedDetails map[string]int64 `json:"cached_tokens_details"`
		Text          *int64           `json:"text_tokens"`
		Audio         *int64           `json:"audio_tokens"`
		Image         *int64           `json:"image_tokens"`
	} `json:"input_token_details"`
	OutputDetails map[string]int64 `json:"output_token_details"`
}

func (u openAIUsage) tokens(id string) TokenUsage {
	var input map[string]int64
	for modality, count := range map[string]*int64{
		"text": u.InputDetails.Text, "audio": u.InputDetails.Audio, "image": u.InputDetails.Image,
	} {
		if count != nil {
			if input == nil {
				input = make(map[string]int64)
			}
			input[modality] = *count
		}
	}
	return TokenUsage{
		ID: id, Input: u.Input, Output: u.Output, Total: u.Total, Cached: u.InputDetails.Cached,
		InputDetails: input, OutputDetails: openAIModalities(u.OutputDetails),
		CachedDetails: openAIModalities(u.InputDetails.CachedDetails),
	}
}

func openAIModalities(details map[string]int64) map[string]int64 {
	if len(details) == 0 {
		return nil
	}
	result := make(map[string]int64, len(details))
	for name, count := range details {
		result[strings.TrimSuffix(name, "_tokens")] = count
	}
	return result
}

// Interpolates the 3:2 rate ratio and carries the previous sample across chunks.
type upsample16to24 struct{ previous int32 }

func (r *upsample16to24) convert(pcm []byte) []byte {
	out := make([]byte, len(pcm)*3/2)
	for i, j := 0, 0; i < len(pcm); i, j = i+4, j+6 {
		a := int32(int16(binary.LittleEndian.Uint16(pcm[i:])))
		b := int32(int16(binary.LittleEndian.Uint16(pcm[i+2:])))
		binary.LittleEndian.PutUint16(out[j:], uint16((r.previous+2*a)/3))
		binary.LittleEndian.PutUint16(out[j+2:], uint16((2*a+b)/3))
		binary.LittleEndian.PutUint16(out[j+4:], uint16(b))
		r.previous = b
	}
	return out
}
