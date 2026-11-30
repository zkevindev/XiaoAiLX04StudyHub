package voice

type Usage struct {
	Generation    *TokenUsage      `json:"generation,omitempty"`
	Transcription *Transcription   `json:"transcription,omitempty"`
	Connection    *ConnectionUsage `json:"connection,omitempty"`
}

func (u *Usage) Merge(update Usage) {
	if update.Generation != nil {
		u.Generation = update.Generation
	}
	if update.Transcription != nil {
		u.Transcription = update.Transcription
	}
	if update.Connection != nil {
		u.Connection = update.Connection
	}
}

type TokenUsage struct {
	ID            string           `json:"upstream_id,omitempty"`
	Input         *int64           `json:"input_tokens,omitempty"`
	Output        *int64           `json:"output_tokens,omitempty"`
	Cached        *int64           `json:"cached_tokens,omitempty"`
	Total         *int64           `json:"total_tokens,omitempty"`
	Thinking      *int64           `json:"thinking_tokens,omitempty"`
	ToolInput     *int64           `json:"tool_input_tokens,omitempty"`
	InputDetails  map[string]int64 `json:"input_details,omitempty"`
	OutputDetails map[string]int64 `json:"output_details,omitempty"`
	CachedDetails map[string]int64 `json:"cached_details,omitempty"`
}

type Transcription struct {
	Model   string      `json:"model"`
	Tokens  *TokenUsage `json:"tokens,omitempty"`
	Seconds *float64    `json:"seconds,omitempty"`
}

type ConnectionUsage struct {
	ID         string `json:"upstream_id"`
	DurationMS int64  `json:"duration_ms"`
}
