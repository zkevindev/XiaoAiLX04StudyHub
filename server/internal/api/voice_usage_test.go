package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/voice"
)

type meteringFixture struct{}

func (meteringFixture) Run(_ context.Context, _ string, _ []llm.ChatTurn, _ <-chan []byte, emit func(voice.Event) error) error {
	if err := emit(voice.Event{Usage: &voice.Usage{Connection: &voice.ConnectionUsage{ID: "upstream", DurationMS: 12000}}}); err != nil {
		return err
	}
	return context.Canceled
}

func TestVoiceUsageRecordsInterruptAndFilters(t *testing.T) {
	s, st := customServer(t)
	sessionCtx, cancel := context.WithCancel(context.Background())
	cancel()
	s.runVoiceTurn(sessionCtx, sessionCtx, curriculum.Profile{}, "cat", nil, meteringFixture{}, nil, nil, store.VoiceTurnUsage{
		SessionID: "first", Turn: 1, Provider: "moss", Model: "moss-live-1.0", Source: "web",
	}, nil)
	for _, row := range []store.VoiceTurnUsage{
		{SessionID: "second", Turn: 1, Provider: "openai", Model: "gpt-realtime", Source: "lx04",
			Status: "failed", StartedMS: time.Now().UnixMilli()},
		{SessionID: "old", Turn: 1, Provider: "moss", Model: "moss-live-1.0", Source: "web",
			Status: "completed", StartedMS: time.Now().Add(-8 * 24 * time.Hour).UnixMilli()},
		{SessionID: "first", Turn: 1, Provider: "moss", Model: "moss-live-1.0", Source: "web",
			Status: "completed", StartedMS: time.Now().UnixMilli()},
	} {
		if err := st.RecordVoiceUsage(context.Background(), row); err != nil {
			t.Fatal(err)
		}
	}
	const route = "/api/v1/admin/voice/usage"
	for _, auth := range []string{"", "device"} {
		if res := customRequest(s, http.MethodGet, route, "", auth); res.Code != 401 {
			t.Fatalf("unauthorized response: %d", res.Code)
		}
	}
	query := func(params string) store.VoiceUsagePage {
		t.Helper()
		res := customRequest(s, http.MethodGet, route+params, "", "parent")
		var data store.VoiceUsagePage
		if err := json.Unmarshal(res.Body.Bytes(), &data); res.Code != 200 || err != nil {
			t.Fatalf("unexpected response %d: %s (%v)", res.Code, res.Body.String(), err)
		}
		return data
	}
	data := query("?provider=moss&source=web&page=2")
	if data.Count != 1 || data.Page != 1 || len(data.Turns) != 1 || len(data.Totals) != 1 {
		t.Fatalf("unexpected result: %+v", data)
	}
	row, totals := data.Turns[0], data.Totals[0]
	if row.Status != "interrupted" || row.Usage.Connection == nil || row.Usage.Connection.ID != "upstream" ||
		totals.ConnectionMS == nil || *totals.ConnectionMS != 12000 ||
		totals.Currency != "CNY" || totals.AmountNanos == nil || *totals.AmountNanos != 30000000 ||
		totals.CreditsNanos == nil || *totals.CreditsNanos != 600000000 {
		t.Fatalf("interrupted turn not accounted for: %+v / %+v", row, totals)
	}
	if data := query("?days=30&source=web"); data.Count != 2 || data.Totals[0].Incomplete != 1 {
		t.Fatalf("missing costs miscounted: %+v", data)
	}
	if data := query("?source=lx04"); data.Count != 1 || data.Totals[0].AmountNanos != nil || data.Totals[0].Incomplete != 1 {
		t.Fatalf("missing costs shown as zero: %+v", data)
	}
}
