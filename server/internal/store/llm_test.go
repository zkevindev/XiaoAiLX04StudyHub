package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/llm"
)

func newLLMStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.InitializeLLMSchema(); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestLLMProfilesAndAdditiveMigration(t *testing.T) {
	s := newLLMStore(t)
	before, _ := s.GetAllSettings()
	todos, _ := s.ListTodos(time.Now().Format("2006-01-02"))
	if err := s.InitializeLLMSchema(); err != nil {
		t.Fatal(err)
	}
	got, _ := s.ListLLMProfiles()
	if len(got) != 0 {
		t.Fatal("migration seeded or migrated configuration")
	}
	p, err := s.CreateLLMProfile(LLMProfile{Name: "通义", Provider: "qwen", BaseURL: "https://example.test/v1", Model: "qwen-plus", APIKey: "private-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID <= 0 || p.CreatedAt == "" || p.UpdatedAt == "" {
		t.Fatal(p)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "private-secret") || strings.Contains(string(raw), "api_key") {
		t.Fatal("credential serialized")
	}
	p.Name = "新配置"
	p.APIKey = "replacement"
	p2, err := s.UpdateLLMProfile(p)
	if err != nil || p2.ID != p.ID || p2.CreatedAt != p.CreatedAt || p2.APIKey != "replacement" {
		t.Fatalf("update %+v %v", p2, err)
	}
	fetched, err := s.GetLLMProfile(p.ID)
	if err != nil || fetched.Name != "新配置" || fetched.APIKey != "replacement" {
		t.Fatal(fetched, err)
	}
	if err = s.DeleteLLMProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetLLMProfile(p.ID); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if err = s.DeleteLLMProfile(p.ID); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	after, _ := s.GetAllSettings()
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(after)
	current, _ := s.ListTodos(time.Now().Format("2006-01-02"))
	if string(b) != string(a) || len(todos) != len(current) {
		t.Fatal("schema/profile operations changed legacy settings or tasks")
	}
}
func TestLLMUsageChinaCalendarAndUnknownAccounting(t *testing.T) {
	s := newLLMStore(t)
	china := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Now().In(china)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, china)
	// Insert yesterday just before UTC+8 midnight, then known-zero and unknown today.
	rows := []llm.Usage{
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "math_generate", Status: "success", TokensKnown: true, PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, CachedTokens: 4, StartedAt: midnight.Add(-time.Millisecond)},
		{ProfileID: 0, Provider: "deepseek", Model: "ds", Purpose: "chat", Status: "success", TokensKnown: true, StartedAt: midnight.Add(time.Millisecond)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-other", Purpose: "connection_test", Status: "error", StartedAt: midnight.Add(2 * time.Millisecond)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "chat", Status: "cancelled", TokensKnown: true, PromptTokens: 2, CompletionTokens: 1, TotalTokens: 3, StartedAt: midnight.Add(3 * time.Millisecond)},
	}
	for _, u := range rows {
		if err := s.RecordLLMUsage(u); err != nil {
			t.Fatal(err)
		}
	}
	today, err := s.SummarizeLLMUsage(1, now)
	if err != nil {
		t.Fatal(err)
	}
	if today.Timezone != "Asia/Shanghai" || today.From != now.Format("2006-01-02") || today.Totals.Calls != 3 || today.Totals.SuccessCalls != 1 || today.Totals.FailedCalls != 1 || today.Totals.CancelledCalls != 1 || today.Totals.UnknownUsageCalls != 1 || today.Totals.TotalTokens != 3 {
		t.Fatalf("today %+v", today)
	}
	week, err := s.SummarizeLLMUsage(7, now)
	if err != nil {
		t.Fatal(err)
	}
	if week.Totals.Calls != 4 || week.Totals.TotalTokens != 18 || week.Totals.CachedTokens != 4 || len(week.ByModel) != 3 || len(week.ByProfile) != 2 || len(week.ByPurpose) != 3 || len(week.Daily) != 2 {
		t.Fatalf("week %+v", week)
	}
	if week.Daily[0].Day != midnight.AddDate(0, 0, -1).Format("2006-01-02") || week.Daily[1].UnknownUsageCalls != 1 {
		t.Fatalf("daily %+v", week.Daily)
	}
	filtered, err := s.SummarizeLLMUsageByModel(7, now, "qwen-plus")
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Totals != week.Totals || len(filtered.ByModel) != 3 {
		t.Fatal("model trend filter changed the all-model summary")
	}
	if filtered.Model != "qwen-plus" || filtered.DailyTotals.Calls != 2 || filtered.DailyTotals.TotalTokens != 18 || len(filtered.Daily) != 2 {
		t.Fatalf("filtered model trend %+v", filtered)
	}
	other, err := s.SummarizeLLMUsageByModel(7, now, "qwen-other")
	if err != nil || other.DailyTotals.Calls != 1 || len(other.Daily) != 1 || other.Daily[0].FailedCalls != 1 {
		t.Fatalf("other model trend %+v, %v", other, err)
	}
	// Deleting an unused profile cannot erase its historical accounting.
	p, _ := s.CreateLLMProfile(LLMProfile{Name: "temporary"})
	s.DeleteLLMProfile(p.ID)
	after, _ := s.SummarizeLLMUsage(7, now)
	if after.Totals != week.Totals {
		t.Fatal("usage changed with profiles")
	}
}
func TestLLMUsageRetentionAndEmptyLists(t *testing.T) {
	s := newLLMStore(t)
	now := time.Now()
	u := llm.Usage{Status: "success", StartedAt: now.AddDate(0, 0, -95)}
	if err := s.RecordLLMUsage(u); err != nil {
		t.Fatal(err)
	}
	u.StartedAt = now
	if err := s.RecordLLMUsage(u); err != nil {
		t.Fatal(err)
	}
	var count int
	s.db.QueryRow(`SELECT COUNT(*) FROM llm_usage`).Scan(&count)
	if count != 1 {
		t.Fatal("expired accounting retained", count)
	}
	summary, err := s.SummarizeLLMUsage(500, now)
	if err != nil || summary.Days != 90 || summary.Totals.Calls != 1 {
		t.Fatal(summary, err)
	}
	empty, err := s.SummarizeLLMUsage(1, now.AddDate(0, 0, -10))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(empty)
	if strings.Contains(string(raw), ":null") {
		t.Fatal("nil summary lists", string(raw))
	}
	if err := s.RecordLLMUsage(llm.Usage{Status: "anything"}); err == nil {
		t.Fatal("invalidstatusaccepted")
	}
}

func TestLLMUsageSnapshotWithConcurrentWriter(t *testing.T) {
	s := newLLMStore(t)
	now := time.Now()
	const count = 60
	writerDone := make(chan error, 1)
	start := make(chan struct{})
	go func() {
		<-start
		for i := 0; i < count; i++ {
			status := []string{"success", "error", "cancelled"}[i%3]
			u := llm.Usage{ProfileID: int64(i % 4), Provider: "custom", Model: []string{"model-a", "model-b"}[i%2], Purpose: []string{"chat", "math_generate", "connection_test"}[i%3], Status: status, TokensKnown: i%2 == 0, PromptTokens: int64(i), CompletionTokens: 2, TotalTokens: int64(i + 2), CachedTokens: int64(i / 2), StartedAt: now}
			if err := s.RecordLLMUsage(u); err != nil {
				writerDone <- err
				return
			}
		}
		writerDone <- nil
	}()
	close(start)
	check := func(summary LLMUsageSummary) {
		t.Helper()
		for name, groups := range map[string][]LLMUsageGroup{"profile": summary.ByProfile, "model": summary.ByModel, "purpose": summary.ByPurpose, "daily": summary.Daily} {
			sum := LLMUsageTotals{}
			for _, g := range groups {
				sum.Calls += g.Calls
				sum.SuccessCalls += g.SuccessCalls
				sum.FailedCalls += g.FailedCalls
				sum.CancelledCalls += g.CancelledCalls
				sum.UnknownUsageCalls += g.UnknownUsageCalls
				sum.PromptTokens += g.PromptTokens
				sum.CompletionTokens += g.CompletionTokens
				sum.TotalTokens += g.TotalTokens
				sum.CachedTokens += g.CachedTokens
			}
			if sum != summary.Totals {
				t.Fatalf("inconsistent %s snapshot: groups=%+v total=%+v", name, sum, summary.Totals)
			}
		}
	}
	// Repeated real reads contend with writes on the one-connection SQLite pool.
	// This checks both coherent snapshots and release of the connection at commit.
	for i := 0; i < 30; i++ {
		summary, err := s.SummarizeLLMUsage(7, now)
		if err != nil {
			t.Fatal(err)
		}
		check(summary)
	}
	select {
	case err := <-writerDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writer blocked after summary transaction")
	}
	summary, err := s.SummarizeLLMUsage(7, now)
	if err != nil {
		t.Fatal(err)
	}
	check(summary)
	if summary.Totals.Calls != count {
		t.Fatalf("missing committed calls: %+v", summary.Totals)
	}
}

func TestLLMUsageLogsAreRequestMetadataOnly(t *testing.T) {
	s := newLLMStore(t)
	china := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Now().In(china)
	rows := []llm.Usage{
		{ProfileID: 0, Provider: "deepseek", Model: "deepseek-flash", Purpose: "chat", Status: "success", HTTPStatus: 200, DurationMS: 800, TokensKnown: true, PromptTokens: 10, CompletionTokens: 4, TotalTokens: 14, CachedTokens: 2, StartedAt: now.Add(-2 * time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "math_generate", Status: "error", HTTPStatus: 502, DurationMS: 1200, StartedAt: now.Add(-time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "chat", Status: "cancelled", DurationMS: 30, TokensKnown: true, PromptTokens: 1, CompletionTokens: 0, TotalTokens: 1, StartedAt: now},
	}
	for _, row := range rows {
		if err := s.RecordLLMUsage(row); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.ListLLMUsage(LLMUsageLogQuery{Days: 1, Now: now, Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 || page.Items[0].Status != "cancelled" || page.Items[0].Model != "qwen-plus" {
		t.Fatalf("first page %+v", page)
	}
	next, err := s.ListLLMUsage(LLMUsageLogQuery{Days: 1, Now: now, Page: 2, PageSize: 2})
	if err != nil || next.Total != 3 || len(next.Items) != 1 || next.Items[0].Model != "deepseek-flash" || !next.Items[0].TokensKnown || next.Items[0].CachedTokens != 2 {
		t.Fatalf("second page %+v %v", next, err)
	}
	failed, err := s.ListLLMUsage(LLMUsageLogQuery{Days: 1, Now: now, Status: "error", Model: "qwen-plus"})
	if err != nil || failed.Total != 1 || failed.Items[0].HTTPStatus != 502 || failed.Items[0].TokensKnown {
		t.Fatalf("filtered %+v %v", failed, err)
	}
	raw, _ := json.Marshal(page)
	if strings.Contains(string(raw), "null") || strings.Contains(string(raw), "prompt") && strings.Contains(string(raw), "孩子") {
		t.Fatal(string(raw))
	}
	if _, err := s.ListLLMUsage(LLMUsageLogQuery{Days: 1, Now: now, Status: "nope"}); err == nil {
		t.Fatal("invalid status accepted")
	}
}

func TestLLMAvailabilitySeparatesProbeLatency(t *testing.T) {
	s := newLLMStore(t)
	china := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Now().In(china)
	rows := []llm.Usage{
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "chat", Status: "success", DurationMS: 50, TokensKnown: true, TotalTokens: 4, StartedAt: now.Add(-4 * time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "chat", Status: "error", HTTPStatus: 502, DurationMS: 80, StartedAt: now.Add(-3 * time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "chat", Status: "cancelled", DurationMS: 10, StartedAt: now.Add(-2 * time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "connection_test", Status: "success", DurationMS: 100, HTTPStatus: 200, StartedAt: now.Add(-time.Minute)},
		{ProfileID: 7, Provider: "qwen", Model: "qwen-plus", Purpose: "connection_test", Status: "success", DurationMS: 300, HTTPStatus: 200, StartedAt: now},
		{ProfileID: 8, Provider: "kimi", Model: "kimi-k2.6", Purpose: "chat", Status: "cancelled", DurationMS: 5, StartedAt: now},
	}
	for _, row := range rows {
		if err := s.RecordLLMUsage(row); err != nil {
			t.Fatal(err)
		}
	}
	report, err := s.ListLLMAvailability(1, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Items == nil {
		t.Fatal("nil availability items")
	}
	var qwen, kimi LLMAvailabilityRow
	for _, item := range report.Items {
		switch item.Model {
		case "qwen-plus":
			qwen = item
		case "kimi-k2.6":
			kimi = item
		}
	}
	if qwen.Calls != 5 || qwen.SuccessCalls != 3 || qwen.FailedCalls != 1 || qwen.CancelledCalls != 1 || qwen.SuccessRate == nil || *qwen.SuccessRate != 0.75 {
		t.Fatalf("qwen availability %+v", qwen)
	}
	if qwen.ProbeCalls != 2 || qwen.ProbeSuccessCalls != 2 || qwen.AvgProbeMS != 200 || qwen.LastProbeMS != 300 || qwen.LastProbeAt == "" || qwen.LastSuccessAt == "" || qwen.LastFailureAt == "" {
		t.Fatalf("probe latency mixed with ordinary calls %+v", qwen)
	}
	if kimi.Calls != 1 || kimi.SuccessRate != nil || kimi.ProbeCalls != 0 {
		t.Fatalf("cancelled-only model %+v", kimi)
	}
	raw, _ := json.Marshal(report)
	if strings.Contains(string(raw), "null") {
		t.Fatal(string(raw))
	}
}
