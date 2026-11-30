package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/xiaoailx04/studyhub/internal/voice"
)

const voiceUsageSchema = `
CREATE TABLE IF NOT EXISTS voice_turn_usage (
    session_id    TEXT NOT NULL,
    turn          INTEGER NOT NULL,
    provider      TEXT NOT NULL,
    model         TEXT NOT NULL,
    source        TEXT NOT NULL,
    started_ms    INTEGER NOT NULL,
    elapsed_ms    INTEGER NOT NULL,
    status        TEXT NOT NULL,
    usage_json    TEXT NOT NULL,
    currency      TEXT NOT NULL,
    amount_nanos  INTEGER,
    credits_nanos INTEGER,
    partial       BOOLEAN NOT NULL,
    rate_version  TEXT NOT NULL,
    PRIMARY KEY (session_id, turn)
);
CREATE INDEX IF NOT EXISTS idx_voice_turn_usage_time ON voice_turn_usage(started_ms DESC);
`

type VoiceTurnUsage struct {
	SessionID string         `json:"session_id"`
	Turn      int            `json:"turn"`
	Provider  string         `json:"provider"`
	Model     string         `json:"model"`
	Source    string         `json:"source"`
	StartedMS int64          `json:"started_ms"`
	ElapsedMS int64          `json:"elapsed_ms"`
	Status    string         `json:"status"`
	Usage     voice.Usage    `json:"usage"`
	Estimate  voice.Estimate `json:"estimate"`
}

func (s *Store) RecordVoiceUsage(ctx context.Context, turn VoiceTurnUsage) error {
	usage, err := json.Marshal(turn.Usage)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO voice_turn_usage(session_id, turn, provider, model, source, started_ms, elapsed_ms, status,
                             usage_json, currency, amount_nanos, credits_nanos, partial, rate_version)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(session_id, turn) DO NOTHING`, turn.SessionID, turn.Turn, turn.Provider, turn.Model, turn.Source,
		turn.StartedMS, turn.ElapsedMS, turn.Status, string(usage), turn.Estimate.Currency,
		turn.Estimate.AmountNanos, turn.Estimate.CreditsNanos, turn.Estimate.Partial, turn.Estimate.RateVersion)
	return err
}

type VoiceUsageFilter struct {
	Since    time.Time
	Provider string
	Source   string
	Page     int
	Limit    int
}

type VoiceUsageTotals struct {
	Provider     string `json:"provider"`
	Turns        int    `json:"turns"`
	Completed    int    `json:"completed"`
	Incomplete   int    `json:"incomplete_estimates"`
	InputTokens  *int64 `json:"input_tokens,omitempty"`
	OutputTokens *int64 `json:"output_tokens,omitempty"`
	ConnectionMS *int64 `json:"connection_ms,omitempty"`
	Currency     string `json:"currency,omitempty"`
	AmountNanos  *int64 `json:"amount_nanos,omitempty"`
	CreditsNanos *int64 `json:"credits_nanos,omitempty"`
}

type VoiceUsagePage struct {
	Totals []VoiceUsageTotals `json:"totals"`
	Turns  []VoiceTurnUsage   `json:"turns"`
	Count  int                `json:"count"`
	Page   int                `json:"page"`
	Limit  int                `json:"limit"`
}

func (s *Store) QueryVoiceUsage(ctx context.Context, filter VoiceUsageFilter) (VoiceUsagePage, error) {
	result := VoiceUsagePage{
		Totals: []VoiceUsageTotals{}, Turns: []VoiceTurnUsage{}, Page: filter.Page, Limit: filter.Limit,
	}
	where := " WHERE started_ms >= ?"
	args := []any{filter.Since.UnixMilli()}
	if filter.Provider != "" {
		where += " AND provider = ?"
		args = append(args, filter.Provider)
	}
	if filter.Source != "" {
		where += " AND source = ?"
		args = append(args, filter.Source)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	totals, err := tx.QueryContext(ctx, `
SELECT provider, COUNT(*), SUM(status = 'completed'), SUM(amount_nanos IS NULL OR partial),
       SUM(json_extract(usage_json, '$.generation.input_tokens')),
       SUM(json_extract(usage_json, '$.generation.output_tokens')),
       SUM(json_extract(usage_json, '$.connection.duration_ms')),
       MAX(currency), SUM(amount_nanos), SUM(credits_nanos)
FROM voice_turn_usage`+where+` GROUP BY provider ORDER BY provider`, args...)
	if err != nil {
		return result, err
	}
	for totals.Next() {
		var item VoiceUsageTotals
		if err := totals.Scan(&item.Provider, &item.Turns, &item.Completed, &item.Incomplete, &item.InputTokens,
			&item.OutputTokens, &item.ConnectionMS, &item.Currency, &item.AmountNanos, &item.CreditsNanos); err != nil {
			totals.Close()
			return result, err
		}
		result.Count += item.Turns
		result.Totals = append(result.Totals, item)
	}
	if err := totals.Err(); err != nil {
		return result, err
	}

	lastPage := max(1, (result.Count+filter.Limit-1)/filter.Limit)
	result.Page = min(result.Page, lastPage)
	rows, err := tx.QueryContext(ctx, `
SELECT session_id, turn, provider, model, source, started_ms, elapsed_ms, status,
       usage_json, currency, amount_nanos, credits_nanos, partial, rate_version
FROM voice_turn_usage`+where+` ORDER BY started_ms DESC, session_id, turn DESC LIMIT ? OFFSET ?`,
		append(args, filter.Limit, (result.Page-1)*filter.Limit)...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item VoiceTurnUsage
		var usage string
		if err := rows.Scan(&item.SessionID, &item.Turn, &item.Provider, &item.Model, &item.Source, &item.StartedMS,
			&item.ElapsedMS, &item.Status, &usage, &item.Estimate.Currency, &item.Estimate.AmountNanos,
			&item.Estimate.CreditsNanos, &item.Estimate.Partial, &item.Estimate.RateVersion); err != nil {
			return result, err
		}
		if err := json.Unmarshal([]byte(usage), &item.Usage); err != nil {
			return result, err
		}
		result.Turns = append(result.Turns, item)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	return result, tx.Commit()
}
