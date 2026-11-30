package voice

import "testing"

func TestEstimateVoiceTokenCosts(t *testing.T) {
	integer := func(n int64) *int64 { return &n }
	generation := &TokenUsage{
		Input: integer(40), Output: integer(24), Cached: integer(12),
		InputDetails:  map[string]int64{"text": 20, "audio": 20},
		CachedDetails: map[string]int64{"text": 12},
		OutputDetails: map[string]int64{"audio": 24},
	}
	transcription := &Transcription{
		Model: openAITranscriptionModel,
		Tokens: &TokenUsage{
			Input: integer(20), Output: integer(3),
		},
	}
	usage := Usage{Generation: generation, Transcription: transcription}
	estimate := EstimateCost("openai", "gpt-realtime", usage)
	if estimate.Partial || estimate.Currency != "USD" || value(estimate.AmountNanos) != 2252800 {
		t.Fatalf("incorrect audio, cached or transcription rate: %+v", estimate)
	}
	generation.CachedDetails = nil
	estimate = EstimateCost("openai", "gpt-realtime", usage)
	if !estimate.Partial || value(estimate.AmountNanos) != 40000 {
		t.Fatalf("missing cache breakdown should leave the ASR estimate only: %+v", estimate)
	}
	if estimate := EstimateCost("moss", "unknown", Usage{}); estimate.AmountNanos != nil {
		t.Fatalf("missing usage should not be priced: %+v", estimate)
	}

	generation.Cached = nil
	generation.Thinking = integer(10)
	estimate = EstimateCost("gemini", "models/gemini-3.1-flash-live-preview", Usage{Generation: generation})
	if !estimate.Partial || estimate.Currency != "USD" || value(estimate.AmountNanos) != 408000 {
		t.Fatalf("incorrect Gemini partial estimate: %+v", estimate)
	}
}
