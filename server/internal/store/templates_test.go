package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
)

func TestTemplateUpdatePreservesIdentityDispatchAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	original := json.RawMessage(`[{"title":"原有专注任务","subject":"focus","action_type":"focus_timer","action_payload":"{\"minutes\":20,\"legacy_focus\":{\"theme\":\"阅读\"}}","estimated_min":20}]`)
	template, err := s.CreateTemplate("原模板", original)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.ApplyTemplate(template.ID, "2026-12-01")
	if err != nil || len(first) != 1 {
		t.Fatalf("first apply %+v %v", first, err)
	}
	beforeTemplates, err := s.ListTemplates()
	if err != nil {
		t.Fatal(err)
	}
	changed := json.RawMessage(`[{"title":"新的数学任务","subject":"math","action_type":"math_quiz","action_payload":"{\"count\":8,\"difficulty\":\"hard\",\"extension\":{\"keep\":true}}","estimated_min":10}]`)
	updated, err := s.UpdateTemplate(template.ID, "更新后的模板", changed)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != template.ID || updated.CreatedAt != template.CreatedAt || updated.Name != "更新后的模板" || string(updated.Items) != string(changed) {
		t.Fatalf("identity changed: old=%+v updated=%+v", template, updated)
	}
	afterTemplates, _ := s.ListTemplates()
	if len(afterTemplates) != len(beforeTemplates) {
		t.Fatal("update created duplicate template")
	}
	oldDay, _ := s.ListTodos("2026-12-01")
	if len(oldDay) != 1 || oldDay[0].ID != first[0].ID || oldDay[0].Title != "原有专注任务" || oldDay[0].ActionPayload != `{"minutes":20,"legacy_focus":{"theme":"阅读"}}` {
		t.Fatalf("previous dispatch mutated %+v", oldDay)
	}
	nextDay, err := s.ApplyTemplate(template.ID, "2026-12-02")
	if err != nil || len(nextDay) != 1 || nextDay[0].Title != "新的数学任务" || nextDay[0].ActionType != "math_quiz" || nextDay[0].ActionPayload != `{"count":8,"difficulty":"hard","extension":{"keep":true}}` {
		t.Fatalf("new definition not applied %+v %v", nextDay, err)
	}
	if _, err = s.UpdateTemplate(999999, "missing", changed); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing update: %v", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	persisted, err := s.GetTemplate(template.ID)
	if err != nil || persisted.CreatedAt != template.CreatedAt || persisted.Name != updated.Name || string(persisted.Items) != string(changed) {
		t.Fatalf("lost on reopen %+v %v", persisted, err)
	}
	oldDay, _ = s.ListTodos("2026-12-01")
	if len(oldDay) != 1 || oldDay[0].Title != "原有专注任务" {
		t.Fatal("reopen changed old tasks")
	}
}
