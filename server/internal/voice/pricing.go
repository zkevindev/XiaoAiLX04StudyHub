package voice

import (
	"math"
	"strings"
)

type Estimate struct {
	Currency     string `json:"currency,omitempty"`
	AmountNanos  *int64 `json:"amount_nanos,omitempty"`
	CreditsNanos *int64 `json:"credits_nanos,omitempty"`
	Partial      bool   `json:"partial"`
	RateVersion  string `json:"rate_version,omitempty"`
}

const rateVersion = "2026-11-27"

type tokenRates struct {
	input, output, cached map[string]int64
}

// Rates are nanodollars per token. Each entry names a model with a verified
// public rate card so an unknown alias cannot silently inherit a price.
func openAIRates(model string) (tokenRates, bool) {
	rates := tokenRates{
		input:  map[string]int64{"text": 4000, "audio": 32000, "image": 5000},
		output: map[string]int64{"text": 16000, "audio": 64000},
		cached: map[string]int64{"text": 400, "audio": 400, "image": 500},
	}
	switch model {
	case "gpt-realtime", "gpt-realtime-2025-08-28", "gpt-realtime-1.5":
		return rates, true
	case "gpt-realtime-2", "gpt-realtime-2.1":
		rates.output["text"] = 24000
		return rates, true
	case "gpt-realtime-2.1-mini":
		return tokenRates{
			input:  map[string]int64{"text": 600, "audio": 10000, "image": 800},
			output: map[string]int64{"text": 2400, "audio": 20000},
			cached: map[string]int64{"text": 60, "audio": 300, "image": 80},
		}, true
	default:
		return tokenRates{}, false
	}
}

func geminiRates(model string) (tokenRates, bool) {
	rates := tokenRates{
		input:  map[string]int64{"text": 750, "audio": 3000, "image": 1000, "video": 1000},
		output: map[string]int64{"text": 4500, "audio": 12000},
	}
	switch strings.TrimPrefix(model, "models/") {
	case "gemini-3.8-live", "gemini-3.8-live-extended-thinking", "gemini-3.1-flash-live-preview":
		return rates, true
	case "gemini-2.5-flash-native-audio-preview-12-2025":
		rates.input = map[string]int64{"text": 500, "audio": 3000, "video": 3000}
		rates.output["text"] = 2000
		return rates, true
	default:
		return tokenRates{}, false
	}
}

func EstimateCost(provider, model string, usage Usage) Estimate {
	switch provider {
	case "moss":
		if usage.Connection != nil && (model == "moss-live-1.0" || model == "moss-live-1.0-2026-11-02") {
			amount := usage.Connection.DurationMS * 2500   // CNY 0.15 per minute
			credits := usage.Connection.DurationMS * 50000 // 3 credits per minute
			return Estimate{Currency: "CNY", AmountNanos: &amount, CreditsNanos: &credits, RateVersion: rateVersion}
		}
	case "openai":
		rates, known := openAIRates(model)
		modelCost, modelOK := tokenCost(usage.Generation, rates, known)
		transcriptCost, transcriptOK := openAITranscriptionCost(usage.Transcription)
		if modelOK || transcriptOK {
			amount := modelCost + transcriptCost
			return Estimate{Currency: "USD", AmountNanos: &amount, Partial: !modelOK || !transcriptOK, RateVersion: rateVersion}
		}
	case "gemini":
		rates, known := geminiRates(model)
		if amount, ok := tokenCost(usage.Generation, rates, known); ok {
			// Both transcriptions are enabled. The Live API does not document
			// how the billed caption tokens are attributed in usageMetadata.
			return Estimate{Currency: "USD", AmountNanos: &amount, Partial: true, RateVersion: rateVersion}
		}
	}
	return Estimate{}
}

func tokenCost(usage *TokenUsage, rates tokenRates, priced bool) (int64, bool) {
	if usage == nil || !priced || value(usage.ToolInput) != 0 ||
		!detailMatches(usage.InputDetails, usage.Input) || !detailMatches(usage.OutputDetails, usage.Output) {
		return 0, false
	}
	if value(usage.Cached) != 0 || len(usage.CachedDetails) > 0 {
		if !detailMatches(usage.CachedDetails, usage.Cached) {
			return 0, false
		}
	}
	for modality, cached := range usage.CachedDetails {
		if cached > usage.InputDetails[modality] || (cached > 0 && rates.cached[modality] == 0) {
			return 0, false
		}
	}
	var cost int64
	for modality, count := range usage.InputDetails {
		if count > 0 && rates.input[modality] == 0 {
			return 0, false
		}
		cached := usage.CachedDetails[modality]
		cost += (count-cached)*rates.input[modality] + cached*rates.cached[modality]
	}
	for modality, count := range usage.OutputDetails {
		if count > 0 && rates.output[modality] == 0 {
			return 0, false
		}
		cost += count * rates.output[modality]
	}
	if usage.Thinking != nil {
		// Gemini reports thinking separately from its response candidates.
		thinking := *usage.Thinking
		if !validTokenCount(thinking) || (thinking > 0 && rates.output["text"] == 0) {
			return 0, false
		}
		cost += thinking * rates.output["text"]
	}
	return cost, true
}

func openAITranscriptionCost(usage *Transcription) (int64, bool) {
	if usage == nil || usage.Model != openAITranscriptionModel {
		return 0, false
	}
	if t := usage.Tokens; t != nil && t.Input != nil && t.Output != nil &&
		validTokenCount(*t.Input) && validTokenCount(*t.Output) {
		return *t.Input*1250 + *t.Output*5000, true
	}
	if s := usage.Seconds; s != nil && *s >= 0 && *s <= 3600 {
		return int64(math.Round(*s * 50000)), true // USD 0.003 per minute
	}
	return 0, false
}

func value(count *int64) int64 {
	if count == nil {
		return 0
	}
	return *count
}

func validTokenCount(count int64) bool { return count >= 0 && count <= 1_000_000_000 }

func detailMatches(details map[string]int64, total *int64) bool {
	if total == nil || !validTokenCount(*total) {
		return false
	}
	remaining := *total
	for _, count := range details {
		if count < 0 || count > remaining {
			return false
		}
		remaining -= count
	}
	return remaining == 0
}
