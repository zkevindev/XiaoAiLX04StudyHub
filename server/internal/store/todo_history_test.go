package store

import (
	"errors"
	"testing"
	"time"
)

func historyStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.db.Exec(`DELETE FROM todos`); err != nil {
		t.Fatal(err)
	}
	return s
}

func historyNow() time.Time {
	return time.Date(2026, 11, 25, 20, 30, 45, 0, time.FixedZone("CST", 8*3600))
}

func historyTodo(t *testing.T, s *Store, date, title string) Todo {
	t.Helper()
	item, err := s.CreateTodo(Todo{TaskDate: date, Title: title, Subject: "general"})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func completions(t *testing.T, s *Store, now time.Time) []TodoCompletion {
	t.Helper()
	items, err := s.ListTodoCompletions(now)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestTodoCompletionFirstTimeUndoAndSnapshot(t *testing.T) {
	s, now := historyStore(t), historyNow()
	item := historyTodo(t, s, "2026-11-24", "完成练习册第 18 页")
	done, err := s.updateTodoAt(item.ID, map[string]any{"status": "done"}, now)
	if err != nil || done.CompletedAt != "20:30" {
		t.Fatalf("Android-compatible completion: %+v, %v", done, err)
	}
	if _, err = s.updateTodoAt(item.ID, map[string]any{"status": "done", "title": "更改后的标题"}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := completions(t, s, now.Add(time.Hour))
	if len(got) != 1 || got[0].CompletedAt != now.Format(time.RFC3339) || got[0].Legacy || got[0].Title != item.Title || got[0].TaskDate != item.TaskDate {
		t.Fatalf("duplicate completion must preserve the first snapshot: %+v", got)
	}
	if _, err = s.updateTodoAt(item.ID, map[string]any{"status": "pending"}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got = completions(t, s, now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("undo must remove the current completion: %+v", got)
	}
	redone := now.Add(2 * time.Hour)
	if _, err = s.updateTodoAt(item.ID, map[string]any{"status": "done"}, redone); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteTodo(item.ID); err != nil {
		t.Fatal(err)
	}
	got = completions(t, s, redone)
	if len(got) != 1 || got[0].Title != "更改后的标题" || got[0].CompletedAt != redone.Format(time.RFC3339) {
		t.Fatalf("deleting the task must retain its completion snapshot: %+v", got)
	}
}

func TestCompletionRetentionUsesCompletionDateAndFifteenCalendarDays(t *testing.T) {
	s, now := historyStore(t), historyNow()
	cutoff := CompletionCutoff(now)
	if cutoff.Format(time.RFC3339) != "2026-11-11T00:00:00+08:00" {
		t.Fatal(cutoff)
	}
	old := historyTodo(t, s, "2026-11-10", "过期完成记录")
	edge := historyTodo(t, s, "2026-11-11", "边界时间")
	late := historyTodo(t, s, "2026-01-01", "旧作业今天补做")
	pending := historyTodo(t, s, "2026-01-01", "未完成的旧作业")
	for _, tc := range []struct {
		id int64
		at time.Time
	}{{old.ID, cutoff.Add(-time.Second)}, {edge.ID, cutoff}, {late.ID, now}} {
		if _, err := s.updateTodoAt(tc.id, map[string]any{"status": "done"}, tc.at); err != nil {
			t.Fatal(err)
		}
	}
	got := completions(t, s, now)
	if len(got) != 2 || got[0].TodoID != late.ID || got[1].TodoID != edge.ID {
		t.Fatalf("retention/order must use actual completion time, inclusive cutoff: %+v", got)
	}
	var status, completed string
	if err := s.db.QueryRow(`SELECT status,completed_at FROM todos WHERE id=?`, old.ID).Scan(&status, &completed); err != nil || status != "done" || completed != "" {
		t.Fatalf("pruning must retain task status and clear expired time: %q %q %v", status, completed, err)
	}
	if err := s.db.QueryRow(`SELECT status FROM todos WHERE id=?`, pending.ID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("pending tasks must survive retention: %q %v", status, err)
	}
	if got = completions(t, s, now.AddDate(0, 0, 1)); len(got) != 1 || got[0].TodoID != late.ID {
		t.Fatalf("next day must discard the previous boundary day: %+v", got)
	}
}

func TestCompletionLegacyMigrationIsLabelledAndIdempotent(t *testing.T) {
	s, now := historyStore(t), historyNow()
	recent := historyTodo(t, s, "2026-11-24", "旧版近期记录")
	old := historyTodo(t, s, "2026-11-10", "旧版过期记录")
	invalid := historyTodo(t, s, "2026-11-24", "无效时间")
	for _, tc := range []struct {
		id int64
		at string
	}{{recent.ID, "18:20"}, {old.ID, "18:20"}, {invalid.ID, "invalid"}} {
		if _, err := s.db.Exec(`UPDATE todos SET status='done',completed_at=? WHERE id=?`, tc.at, tc.id); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := s.MigrateTodoHistory(now); err != nil {
			t.Fatal(err)
		}
	}
	got := completions(t, s, now)
	if len(got) != 1 || !got[0].Legacy || got[0].CompletedAt != "2026-11-24T18:20:00+08:00" {
		t.Fatalf("legacy time must be inferred explicitly once: %+v", got)
	}
	for _, id := range []int64{old.ID, invalid.ID} {
		var at string
		if err := s.db.QueryRow(`SELECT completed_at FROM todos WHERE id=?`, id).Scan(&at); err != nil || at != "" {
			t.Fatalf("expired/invalid legacy time: %q %v", at, err)
		}
	}
}

func TestCompletionWriteRollsBackIfHistoryFails(t *testing.T) {
	s, now := historyStore(t), historyNow()
	item := historyTodo(t, s, "2026-11-25", "原子打卡")
	if _, err := s.db.Exec(`CREATE TRIGGER reject_history BEFORE INSERT ON todo_completion_history BEGIN SELECT RAISE(ABORT,'test history failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.updateTodoAt(item.ID, map[string]any{"status": "done"}, now); err == nil {
		t.Fatal("expected history write failure")
	}
	var status, at string
	if err := s.db.QueryRow(`SELECT status,completed_at FROM todos WHERE id=?`, item.ID).Scan(&status, &at); err != nil || status != "pending" || at != "" {
		t.Fatalf("partial completion committed: %q %q %v", status, at, err)
	}
}

func TestTodoBatchRetryConflictAndAppendOrder(t *testing.T) {
	s := historyStore(t)
	first := historyTodo(t, s, "2026-11-25", "已有作业")
	if _, err := s.UpdateTodo(first.ID, map[string]any{"sort_order": float64(7)}); err != nil {
		t.Fatal(err)
	}
	items := []Todo{{TaskDate: first.TaskDate, Title: "跳绳 100 次", Subject: "general", EstimatedMin: 5}, {TaskDate: first.TaskDate, Title: "整理书包", Subject: "general", EstimatedMin: 5}}
	created, replay, err := s.CreateTodoBatch(items, "batch-request-one", "digest-one")
	if err != nil || replay || len(created) != 2 || created[0].SortOrder != 8 || created[1].SortOrder != 9 || created[0].ActionType != "plain" {
		t.Fatalf("create: %+v %v %v", created, replay, err)
	}
	prior, replay, err := s.CreateTodoBatch(items, "batch-request-one", "digest-one")
	if err != nil || !replay || len(prior) != 2 || prior[0].ID != created[0].ID || prior[1].ID != created[1].ID {
		t.Fatalf("retry: %+v %v %v", prior, replay, err)
	}
	if _, _, err = s.CreateTodoBatch(items, "batch-request-one", "changed"); !errors.Is(err, ErrBatchConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	all, err := s.ListTodos(first.TaskDate)
	if err != nil || len(all) != 3 {
		t.Fatalf("retry/conflict inserted extra tasks: %+v %v", all, err)
	}
}

func TestTodoBatchRollsBackAllItemsAndReceipt(t *testing.T) {
	s := historyStore(t)
	if _, err := s.db.Exec(`CREATE TRIGGER reject_batch BEFORE INSERT ON todos WHEN NEW.title='FAIL' BEGIN SELECT RAISE(ABORT,'test batch failure'); END`); err != nil {
		t.Fatal(err)
	}
	items := []Todo{{TaskDate: "2026-11-25", Title: "first"}, {TaskDate: "2026-11-25", Title: "FAIL"}}
	if _, _, err := s.CreateTodoBatch(items, "atomic-request", "atomic-digest"); err == nil {
		t.Fatal("expected failure")
	}
	all, err := s.ListTodos("2026-11-25")
	if err != nil || len(all) != 0 {
		t.Fatalf("partial batch: %+v %v", all, err)
	}
	items[1].Title = "second"
	created, replay, err := s.CreateTodoBatch(items, "atomic-request", "atomic-digest")
	if err != nil || replay || len(created) != 2 {
		t.Fatalf("failed batch must not leave a retry receipt: %+v %v %v", created, replay, err)
	}
}
