package voice

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/llm"
)

type Gemini struct {
	Key, Model, Voice string
	endpoint          string // override for protocol tests
}

func (p Gemini) Run(ctx context.Context, instructions string, history []llm.ChatTurn, input <-chan []byte, emit func(Event) error) error {
	endpoint := p.endpoint
	if endpoint == "" {
		endpoint = "wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"
	}
	conn, err := dial(ctx, endpoint, http.Header{"X-Goog-Api-Key": {p.Key}})
	if err != nil {
		return err
	}
	defer conn.close()
	generation := map[string]any{"responseModalities": []string{"AUDIO"}}
	if p.Voice != "" {
		generation["speechConfig"] = map[string]any{"voiceConfig": map[string]any{
			"prebuiltVoiceConfig": map[string]string{"voiceName": p.Voice},
		}}
	}
	setup := map[string]any{
		"model": "models/" + strings.TrimPrefix(p.Model, "models/"), "generationConfig": generation,
		"systemInstruction":       geminiContent("", instructions),
		"inputAudioTranscription": struct{}{}, "outputAudioTranscription": struct{}{},
		"realtimeInputConfig": map[string]any{"automaticActivityDetection": map[string]bool{"disabled": true}},
	}
	if len(history) > 0 {
		setup["historyConfig"] = map[string]bool{"initialHistoryInClientContent": true}
	}
	if err := conn.write(map[string]any{"setup": setup}); err != nil {
		return err
	}
	for {
		var event struct {
			SetupComplete json.RawMessage
			Error         json.RawMessage
		}
		if err := conn.ReadJSON(&event); err != nil {
			return err
		}
		if len(event.Error) > 0 {
			return errors.New("Gemini Live setup failed")
		}
		if len(event.SetupComplete) > 0 {
			break
		}
	}
	if len(history) > 0 {
		turns := make([]map[string]any, 0, len(history))
		for _, item := range history {
			role := item.Role
			if role == "assistant" {
				role = "model"
			}
			turns = append(turns, geminiContent(role, item.Content))
		}
		if err := conn.write(map[string]any{"clientContent": map[string]any{"turns": turns, "turnComplete": true}}); err != nil {
			return err
		}
	}
	writeInput := func(key string, value any) error {
		return conn.write(map[string]any{"realtimeInput": map[string]any{key: value}})
	}
	if err := writeInput("activityStart", struct{}{}); err != nil {
		return err
	}
	if err := sendInput(ctx, input, func(frame []byte) error {
		return writeInput("audio", map[string]any{"data": frame, "mimeType": "audio/pcm;rate=16000"})
	}); err != nil {
		return err
	}
	if err := writeInput("activityEnd", struct{}{}); err != nil {
		return err
	}

	var done, heardTranscript, metered bool
	for {
		var event geminiEvent
		if err := conn.ReadJSON(&event); err != nil {
			if done {
				return nil
			}
			return err
		}
		var usage geminiUsage
		if json.Unmarshal(event.UsageMetadata, &usage) == nil &&
			(usage.Input != nil || usage.Output != nil || usage.Total != nil) {
			// Metadata describes the generation to date. Replace earlier snapshots.
			metered = usage.Input != nil && value(usage.Output) > 0
			report := usage.tokens()
			_ = emit(Event{Usage: &Usage{Generation: &report}})
		}
		if event.ServerContent.Interrupted {
			return ErrInterrupted
		}
		if len(event.Error) > 0 {
			return errors.New("Gemini Live response was not completed")
		}
		content := event.ServerContent
		heardTranscript = heardTranscript || content.InputTranscription.Text != ""
		if err := emitGeminiCaption(emit, "user", content.InputTranscription); err != nil {
			return err
		}
		if err := emitGeminiCaption(emit, "assistant", content.OutputTranscription); err != nil {
			return err
		}
		for _, part := range content.ModelTurn.Parts {
			mediaType, params, err := mime.ParseMediaType(part.InlineData.MimeType)
			if part.InlineData.Data == "" || mediaType != "audio/pcm" {
				continue
			}
			if err != nil || (params["rate"] != "" && params["rate"] != "24000") {
				return errors.New("unexpected Gemini output sample rate")
			}
			pcm, err := decodePCM(part.InlineData.Data)
			if err != nil {
				return err
			}
			if err := emit(Event{PCM: pcm}); err != nil {
				return err
			}
		}
		if content.TurnComplete && !done {
			done = true
			if !heardTranscript || !metered {
				_ = conn.SetReadDeadline(shortDeadline(ctx))
			}
		}
		if done && heardTranscript && metered {
			return nil
		}
	}
}

func geminiContent(role, text string) map[string]any {
	content := map[string]any{"parts": []map[string]string{{"text": text}}}
	if role != "" {
		content["role"] = role
	}
	return content
}

type geminiTranscript struct {
	Text string
}

func emitGeminiCaption(emit func(Event) error, role string, caption geminiTranscript) error {
	if caption.Text == "" {
		return nil
	}
	// The Live API sends transcript chunks, including the last chunk.
	return emit(Event{Role: role, Text: caption.Text})
}

type geminiEvent struct {
	Error, UsageMetadata json.RawMessage
	ServerContent        struct {
		InputTranscription, OutputTranscription geminiTranscript
		TurnComplete, Interrupted               bool
		ModelTurn                               struct {
			Parts []struct {
				InlineData struct{ Data, MimeType string }
			}
		}
	}
}

type geminiUsage struct {
	Input         *int64           `json:"promptTokenCount"`
	Output        *int64           `json:"responseTokenCount"`
	Cached        *int64           `json:"cachedContentTokenCount"`
	Total         *int64           `json:"totalTokenCount"`
	Thinking      *int64           `json:"thoughtsTokenCount"`
	ToolInput     *int64           `json:"toolUsePromptTokenCount"`
	InputDetails  []geminiModality `json:"promptTokensDetails"`
	OutputDetails []geminiModality `json:"responseTokensDetails"`
	CachedDetails []geminiModality `json:"cacheTokensDetails"`
}

type geminiModality struct {
	Modality   string
	TokenCount int64
}

func geminiModalities(details []geminiModality) map[string]int64 {
	if len(details) == 0 {
		return nil
	}
	result := make(map[string]int64, len(details))
	for _, detail := range details {
		result[strings.ToLower(detail.Modality)] += detail.TokenCount
	}
	return result
}

func (u geminiUsage) tokens() TokenUsage {
	return TokenUsage{
		Input: u.Input, Output: u.Output, Cached: u.Cached, Total: u.Total,
		Thinking: u.Thinking, ToolInput: u.ToolInput,
		InputDetails: geminiModalities(u.InputDetails), OutputDetails: geminiModalities(u.OutputDetails),
		CachedDetails: geminiModalities(u.CachedDetails),
	}
}
