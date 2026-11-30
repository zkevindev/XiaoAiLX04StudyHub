package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
)

// LLMProfile contains a server-only credential. The credential is never serialized.
type LLMProfile struct {
	ID                   int64  `json:"id"`
	Name                 string `json:"name"`
	Provider             string `json:"provider"`
	BaseURL              string `json:"base_url"`
	Model                string `json:"model"`
	APIKey               string `json:"-"`
	BalanceURL           string `json:"balance_url"`
	BalanceTotalPath     string `json:"balance_total_path"`
	BalanceUsedPath      string `json:"balance_used_path"`
	BalanceRemainingPath string `json:"balance_remaining_path"`
	BalanceUnit          string `json:"balance_unit"`
	CreatedAt            string `json:"created_at"`
	UpdatedAt            string `json:"updated_at"`
}

// InitializeLLMSchema is additive and intentionally does not create a provider,
// choose a model, or copy the legacy credential. Profile zero is resolved by API.
func (s *Store) InitializeLLMSchema() error {
	_, err := s.db.Exec(`
 CREATE TABLE IF NOT EXISTS llm_profiles (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL, provider TEXT NOT NULL, base_url TEXT NOT NULL,
  model TEXT NOT NULL, api_key TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
 );
 CREATE TABLE IF NOT EXISTS llm_usage (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  started_at_ms INTEGER NOT NULL,
  profile_id INTEGER NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL,
  purpose TEXT NOT NULL, status TEXT NOT NULL, http_status INTEGER NOT NULL,
  duration_ms INTEGER NOT NULL, tokens_known INTEGER NOT NULL,
  prompt_tokens INTEGER NOT NULL, completion_tokens INTEGER NOT NULL,
  total_tokens INTEGER NOT NULL, cached_tokens INTEGER NOT NULL
 );
 CREATE INDEX IF NOT EXISTS idx_llm_usage_started ON llm_usage(started_at_ms);
 `)
	if err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE llm_profiles ADD COLUMN balance_url TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE llm_profiles ADD COLUMN balance_total_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE llm_profiles ADD COLUMN balance_used_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE llm_profiles ADD COLUMN balance_remaining_path TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE llm_profiles ADD COLUMN balance_unit TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = s.db.Exec(alter)
	}
	return nil
}

const llmProfileFields = `id,name,provider,base_url,model,api_key,balance_url,balance_total_path,balance_used_path,balance_remaining_path,balance_unit,created_at,updated_at`

func scanLLMProfile(row interface{ Scan(...any) error }) (p LLMProfile, err error) {
	err = row.Scan(&p.ID, &p.Name, &p.Provider, &p.BaseURL, &p.Model, &p.APIKey, &p.BalanceURL, &p.BalanceTotalPath, &p.BalanceUsedPath, &p.BalanceRemainingPath, &p.BalanceUnit, &p.CreatedAt, &p.UpdatedAt)
	return
}
func (s *Store) ListLLMProfiles() ([]LLMProfile, error) {
	rows, err := s.db.Query(`SELECT ` + llmProfileFields + ` FROM llm_profiles ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LLMProfile, 0)
	for rows.Next() {
		p, err := scanLLMProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) GetLLMProfile(id int64) (LLMProfile, error) {
	return scanLLMProfile(s.db.QueryRow(`SELECT `+llmProfileFields+` FROM llm_profiles WHERE id=?`, id))
}
func (s *Store) CreateLLMProfile(p LLMProfile) (LLMProfile, error) {
	return scanLLMProfile(s.db.QueryRow(`INSERT INTO llm_profiles(name,provider,base_url,model,api_key,balance_url,balance_total_path,balance_used_path,balance_remaining_path,balance_unit) VALUES(?,?,?,?,?,?,?,?,?,?) RETURNING `+llmProfileFields, p.Name, p.Provider, p.BaseURL, p.Model, p.APIKey, p.BalanceURL, p.BalanceTotalPath, p.BalanceUsedPath, p.BalanceRemainingPath, p.BalanceUnit))
}
func (s *Store) UpdateLLMProfile(p LLMProfile) (LLMProfile, error) {
	return scanLLMProfile(s.db.QueryRow(`UPDATE llm_profiles SET name=?,provider=?,base_url=?,model=?,api_key=?,balance_url=?,balance_total_path=?,balance_used_path=?,balance_remaining_path=?,balance_unit=?,updated_at=CURRENT_TIMESTAMP WHERE id=? RETURNING `+llmProfileFields, p.Name, p.Provider, p.BaseURL, p.Model, p.APIKey, p.BalanceURL, p.BalanceTotalPath, p.BalanceUsedPath, p.BalanceRemainingPath, p.BalanceUnit, p.ID))
}
func (s *Store) DeleteLLMProfile(id int64) error {
	res, err := s.db.Exec(`DELETE FROM llm_profiles WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// RecordLLMUsage stores only request metadata and provider-reported counts.
// It never receives the prompt, generated content, key, URL or upstream error.
func (s *Store) RecordLLMUsage(u llm.Usage) error {
	if u.StartedAt.IsZero() {
		u.StartedAt = time.Now()
	}
	if u.Status != "success" && u.Status != "error" && u.Status != "cancelled" {
		return fmt.Errorf("invalid LLM usage status")
	}
	if u.PromptTokens < 0 || u.CompletionTokens < 0 || u.TotalTokens < 0 || u.CachedTokens < 0 || u.DurationMS < 0 {
		return fmt.Errorf("invalid LLM usage counts")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO llm_usage(started_at_ms,profile_id,provider,model,purpose,status,http_status,duration_ms,tokens_known,prompt_tokens,completion_tokens,total_tokens,cached_tokens) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, u.StartedAt.UnixMilli(), u.ProfileID, u.Provider, u.Model, u.Purpose, u.Status, u.HTTPStatus, u.DurationMS, u.TokensKnown, u.PromptTokens, u.CompletionTokens, u.TotalTokens, u.CachedTokens)
	if err != nil {
		return err
	}
	// Keep at least ninety complete China calendar days, matching the widest query.
	china := time.FixedZone("Asia/Shanghai", 8*60*60)
	now := time.Now().In(china)
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, china).AddDate(0, 0, -89)
	if _, err = tx.Exec(`DELETE FROM llm_usage WHERE started_at_ms < ?`, cutoff.UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

type LLMUsageTotals struct {
	Calls             int64 `json:"calls"`
	SuccessCalls      int64 `json:"success_calls"`
	FailedCalls       int64 `json:"failed_calls"`
	CancelledCalls    int64 `json:"cancelled_calls"`
	UnknownUsageCalls int64 `json:"unknown_usage_calls"`
	PromptTokens      int64 `json:"prompt_tokens"`
	CompletionTokens  int64 `json:"completion_tokens"`
	TotalTokens       int64 `json:"total_tokens"`
	CachedTokens      int64 `json:"cached_tokens"`
}
type LLMUsageGroup struct {
	LLMUsageTotals
	ProfileID int64  `json:"profile_id"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	Purpose   string `json:"purpose,omitempty"`
	Day       string `json:"day,omitempty"`
}
type LLMUsageSummary struct {
	Days           int             `json:"days"`
	Timezone       string          `json:"timezone"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	Totals         LLMUsageTotals  `json:"totals"`
	ByProfile      []LLMUsageGroup `json:"by_profile"`
	ByModel        []LLMUsageGroup `json:"by_model"`
	ByPurpose      []LLMUsageGroup `json:"by_purpose"`
	Daily          []LLMUsageGroup `json:"daily"`
	Model          string          `json:"model,omitempty"`
	DailyTotals    LLMUsageTotals  `json:"daily_totals"`
	DurationMS     int64           `json:"duration_ms"`
	ElapsedMinutes float64         `json:"elapsed_minutes"`
	AvgRPM         float64         `json:"avg_rpm"`
	AvgTPM         float64         `json:"avg_tpm"`
	AvgDurationMS  int64           `json:"avg_duration_ms"`
}

const llmTotalsSQL = `COUNT(*),COALESCE(SUM(status='success'),0),COALESCE(SUM(status='error'),0),COALESCE(SUM(status='cancelled'),0),COALESCE(SUM(tokens_known=0),0),COALESCE(SUM(prompt_tokens),0),COALESCE(SUM(completion_tokens),0),COALESCE(SUM(total_tokens),0),COALESCE(SUM(cached_tokens),0)`

func usageScanTargets(t *LLMUsageTotals) []any {
	return []any{&t.Calls, &t.SuccessCalls, &t.FailedCalls, &t.CancelledCalls, &t.UnknownUsageCalls, &t.PromptTokens, &t.CompletionTokens, &t.TotalTokens, &t.CachedTokens}
}
func (s *Store) SummarizeLLMUsage(days int, now time.Time) (LLMUsageSummary, error) {
	return s.summarizeLLMUsage(days, now, "")
}

func (s *Store) SummarizeLLMUsageByModel(days int, now time.Time, model string) (LLMUsageSummary, error) {
	return s.summarizeLLMUsage(days, now, model)
}

func (s *Store) summarizeLLMUsage(days int, now time.Time, model string) (LLMUsageSummary, error) {
	if days < 1 {
		days = 1
	}
	if days > 90 {
		days = 90
	}
	if now.IsZero() {
		now = time.Now()
	}
	china := time.FixedZone("Asia/Shanghai", 8*60*60)
	today := now.In(china)
	end := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, china).AddDate(0, 0, 1)
	start := end.AddDate(0, 0, -days)
	out := LLMUsageSummary{Days: days, Timezone: "Asia/Shanghai", From: start.Format("2006-01-02"), To: today.Format("2006-01-02"), ByProfile: []LLMUsageGroup{}, ByModel: []LLMUsageGroup{}, ByPurpose: []LLMUsageGroup{}, Daily: []LLMUsageGroup{}}
	// All projections share one snapshot. New requests may finish while the
	// dashboard loads; totals and every breakdown must describe the same set.
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	where := ` WHERE started_at_ms>=? AND started_at_ms<? `
	if err := tx.QueryRow(`SELECT `+llmTotalsSQL+` FROM llm_usage`+where, start.UnixMilli(), end.UnixMilli()).Scan(usageScanTargets(&out.Totals)...); err != nil {
		return out, err
	}
	if err := tx.QueryRow(`SELECT COALESCE(SUM(duration_ms),0) FROM llm_usage`+where, start.UnixMilli(), end.UnixMilli()).Scan(&out.DurationMS); err != nil {
		return out, err
	}
	minutes := end.Sub(start).Minutes()
	if days == 1 {
		elapsed := today.Sub(start)
		if elapsed < time.Minute {
			elapsed = time.Minute
		}
		minutes = elapsed.Minutes()
	}
	if minutes < 1 {
		minutes = 1
	}
	out.ElapsedMinutes = minutes
	if out.Totals.Calls > 0 {
		out.AvgRPM = float64(out.Totals.Calls) / minutes
		out.AvgTPM = float64(out.Totals.TotalTokens) / minutes
		out.AvgDurationMS = out.DurationMS / out.Totals.Calls
	}
	if model != "" {
		out.Model = model
		if err := tx.QueryRow(`SELECT `+llmTotalsSQL+` FROM llm_usage`+where+` AND model=?`, start.UnixMilli(), end.UnixMilli(), model).Scan(usageScanTargets(&out.DailyTotals)...); err != nil {
			return out, err
		}
	}
	// Query groups separately so grouping never changes the authoritative totals.
	for _, kind := range []string{"profile", "model", "purpose", "day"} {
		dim, group := `profile_id,provider`, `profile_id,provider`
		switch kind {
		case "model":
			dim = `profile_id,provider,model`
			group = dim
		case "purpose":
			dim = `purpose`
			group = dim
		case "day":
			dim = `strftime('%Y-%m-%d',started_at_ms/1000,'unixepoch','+8 hours')`
			group = dim
		}
		queryWhere := where
		queryArgs := []any{start.UnixMilli(), end.UnixMilli()}
		if kind == "day" && model != "" {
			queryWhere += ` AND model=?`
			queryArgs = append(queryArgs, model)
		}
		rows, err := tx.Query(`SELECT `+dim+`,`+llmTotalsSQL+` FROM llm_usage`+queryWhere+` GROUP BY `+group+` ORDER BY `+group, queryArgs...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			g := LLMUsageGroup{}
			var dest []any
			switch kind {
			case "profile":
				dest = []any{&g.ProfileID, &g.Provider}
			case "model":
				dest = []any{&g.ProfileID, &g.Provider, &g.Model}
			case "purpose":
				dest = []any{&g.Purpose}
			case "day":
				dest = []any{&g.Day}
			}
			if err = rows.Scan(append(dest, usageScanTargets(&g.LLMUsageTotals)...)...); err != nil {
				rows.Close()
				return out, err
			}
			switch kind {
			case "profile":
				out.ByProfile = append(out.ByProfile, g)
			case "model":
				out.ByModel = append(out.ByModel, g)
			case "purpose":
				out.ByPurpose = append(out.ByPurpose, g)
			case "day":
				out.Daily = append(out.Daily, g)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

type LLMUsageLog struct {
	ID               int64  `json:"id"`
	StartedAt        string `json:"started_at"`
	ProfileID        int64  `json:"profile_id"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	Purpose          string `json:"purpose"`
	Status           string `json:"status"`
	HTTPStatus       int    `json:"http_status"`
	DurationMS       int64  `json:"duration_ms"`
	TokensKnown      bool   `json:"tokens_known"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	TotalTokens      int64  `json:"total_tokens"`
	CachedTokens     int64  `json:"cached_tokens"`
}

type LLMUsageLogQuery struct {
	Days     int
	Now      time.Time
	Model    string
	Purpose  string
	Status   string
	Page     int
	PageSize int
}

type LLMUsageLogs struct {
	Days     int           `json:"days"`
	Timezone string        `json:"timezone"`
	From     string        `json:"from"`
	To       string        `json:"to"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Items    []LLMUsageLog `json:"items"`
}

func (s *Store) ListLLMUsage(q LLMUsageLogQuery) (LLMUsageLogs, error) {
	days := q.Days
	if days < 1 {
		days = 1
	}
	if days > 90 {
		days = 90
	}
	now := q.Now
	if now.IsZero() {
		now = time.Now()
	}
	page, size := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	if size > 50 {
		size = 50
	}
	china := time.FixedZone("Asia/Shanghai", 8*60*60)
	today := now.In(china)
	end := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, china).AddDate(0, 0, 1)
	start := end.AddDate(0, 0, -days)
	out := LLMUsageLogs{Days: days, Timezone: "Asia/Shanghai", From: start.Format("2006-01-02"), To: today.Format("2006-01-02"), Page: page, PageSize: size, Items: []LLMUsageLog{}}
	if q.Status != "" && q.Status != "success" && q.Status != "error" && q.Status != "cancelled" {
		return out, fmt.Errorf("invalid usage status filter")
	}
	where := ` WHERE started_at_ms>=? AND started_at_ms<?`
	args := []any{start.UnixMilli(), end.UnixMilli()}
	if q.Model != "" {
		where += ` AND model=?`
		args = append(args, q.Model)
	}
	if q.Purpose != "" {
		where += ` AND purpose=?`
		args = append(args, q.Purpose)
	}
	if q.Status != "" {
		where += ` AND status=?`
		args = append(args, q.Status)
	}
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow(`SELECT COUNT(*) FROM llm_usage`+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := tx.Query(`SELECT id,started_at_ms,profile_id,provider,model,purpose,status,http_status,duration_ms,tokens_known,prompt_tokens,completion_tokens,total_tokens,cached_tokens FROM llm_usage`+where+` ORDER BY started_at_ms DESC, id DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item LLMUsageLog
		var started int64
		var known int
		if err := rows.Scan(&item.ID, &started, &item.ProfileID, &item.Provider, &item.Model, &item.Purpose, &item.Status, &item.HTTPStatus, &item.DurationMS, &known, &item.PromptTokens, &item.CompletionTokens, &item.TotalTokens, &item.CachedTokens); err != nil {
			return out, err
		}
		item.StartedAt = time.UnixMilli(started).In(china).Format(time.RFC3339)
		item.TokensKnown = known != 0
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

type LLMAvailabilityRow struct {
	ProfileID         int64    `json:"profile_id"`
	Provider          string   `json:"provider"`
	Model             string   `json:"model"`
	Calls             int64    `json:"calls"`
	SuccessCalls      int64    `json:"success_calls"`
	FailedCalls       int64    `json:"failed_calls"`
	CancelledCalls    int64    `json:"cancelled_calls"`
	SuccessRate       *float64 `json:"success_rate,omitempty"`
	LastSuccessAt     string   `json:"last_success_at,omitempty"`
	LastFailureAt     string   `json:"last_failure_at,omitempty"`
	ProbeCalls        int64    `json:"probe_calls"`
	ProbeSuccessCalls int64    `json:"probe_success_calls"`
	AvgProbeMS        int64    `json:"avg_probe_ms"`
	LastProbeMS       int64    `json:"last_probe_ms"`
	LastProbeAt       string   `json:"last_probe_at,omitempty"`
}

type LLMAvailability struct {
	Days     int                  `json:"days"`
	Timezone string               `json:"timezone"`
	From     string               `json:"from"`
	To       string               `json:"to"`
	Items    []LLMAvailabilityRow `json:"items"`
}

func (s *Store) ListLLMAvailability(days int, now time.Time) (LLMAvailability, error) {
	if days < 1 {
		days = 1
	}
	if days > 90 {
		days = 90
	}
	if now.IsZero() {
		now = time.Now()
	}
	china := time.FixedZone("Asia/Shanghai", 8*60*60)
	today := now.In(china)
	end := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, china).AddDate(0, 0, 1)
	start := end.AddDate(0, 0, -days)
	out := LLMAvailability{Days: days, Timezone: "Asia/Shanghai", From: start.Format("2006-01-02"), To: today.Format("2006-01-02"), Items: []LLMAvailabilityRow{}}
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT profile_id,provider,model,COUNT(*),COALESCE(SUM(status='success'),0),COALESCE(SUM(status='error'),0),COALESCE(SUM(status='cancelled'),0),COALESCE(MAX(CASE WHEN status='success' THEN started_at_ms END),0),COALESCE(MAX(CASE WHEN status='error' THEN started_at_ms END),0),COALESCE(SUM(purpose='connection_test'),0),COALESCE(SUM(purpose='connection_test' AND status='success'),0),COALESCE(SUM(CASE WHEN purpose='connection_test' THEN duration_ms ELSE 0 END),0) FROM llm_usage WHERE started_at_ms>=? AND started_at_ms<? GROUP BY profile_id,provider,model ORDER BY profile_id,model`, start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return out, err
	}
	stamp := func(ms int64) string {
		if ms <= 0 {
			return ""
		}
		return time.UnixMilli(ms).In(china).Format(time.RFC3339)
	}
	for rows.Next() {
		var row LLMAvailabilityRow
		var successMS, failureMS, probeDuration int64
		if err := rows.Scan(&row.ProfileID, &row.Provider, &row.Model, &row.Calls, &row.SuccessCalls, &row.FailedCalls, &row.CancelledCalls, &successMS, &failureMS, &row.ProbeCalls, &row.ProbeSuccessCalls, &probeDuration); err != nil {
			rows.Close()
			return out, err
		}
		known := row.SuccessCalls + row.FailedCalls
		if known > 0 {
			rate := float64(row.SuccessCalls) / float64(known)
			row.SuccessRate = &rate
		}
		if row.ProbeCalls > 0 {
			row.AvgProbeMS = probeDuration / row.ProbeCalls
		}
		row.LastSuccessAt = stamp(successMS)
		row.LastFailureAt = stamp(failureMS)
		out.Items = append(out.Items, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	probes, err := tx.Query(`SELECT profile_id,provider,model,duration_ms,started_at_ms FROM (SELECT profile_id,provider,model,duration_ms,started_at_ms,ROW_NUMBER() OVER (PARTITION BY profile_id,provider,model ORDER BY started_at_ms DESC, id DESC) AS rn FROM llm_usage WHERE purpose='connection_test' AND started_at_ms>=? AND started_at_ms<?) WHERE rn=1`, start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return out, err
	}
	defer probes.Close()
	type probeKey struct {
		id       int64
		provider string
		model    string
	}
	latest := map[probeKey]struct {
		ms int64
		at int64
	}{}
	for probes.Next() {
		var key probeKey
		var duration, at int64
		if err := probes.Scan(&key.id, &key.provider, &key.model, &duration, &at); err != nil {
			return out, err
		}
		latest[key] = struct {
			ms int64
			at int64
		}{duration, at}
	}
	if err := probes.Err(); err != nil {
		return out, err
	}
	for i := range out.Items {
		item := &out.Items[i]
		if probe, ok := latest[probeKey{item.ProfileID, item.Provider, item.Model}]; ok {
			item.LastProbeMS = probe.ms
			item.LastProbeAt = stamp(probe.at)
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}
