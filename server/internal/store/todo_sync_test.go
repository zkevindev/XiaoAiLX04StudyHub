package store

import (
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestOfflineCompletionUsesActualTimeAndRetryDoesNotReopenParentDecision(t *testing.T) {
	s, now := historyStore(t), historyNow()
	todo := historyTodo(t, s, "2026-11-24", "离线完成的作业")
	at := now.Add(-25 * time.Hour)
	item, replay, err := s.CompleteTodoSynced(todo.ID, "offline-event-one", at, now)
	if err != nil || replay || item.Status != "done" || item.CompletedAt != at.Format("15:04") {
		t.Fatalf("first sync: %+v %v %v", item, replay, err)
	}
	got := completions(t, s, now)
	if len(got) != 1 || got[0].CompletedAt != at.Format(time.RFC3339) {
		t.Fatalf("used upload time instead of actual completion: %+v", got)
	}
	if _, replay, err = s.CompleteTodoSynced(todo.ID, "offline-event-one", at, now.Add(time.Minute)); err != nil || !replay {
		t.Fatalf("retry: %v %v", replay, err)
	}
	if _, err = s.UpdateTodo(todo.ID, map[string]any{"status": "pending"}); err != nil {
		t.Fatal(err)
	}
	item, replay, err = s.CompleteTodoSynced(todo.ID, "offline-event-one", at, now.Add(2*time.Minute))
	if err != nil || !replay || item.Status != "pending" || len(completions(t, s, now)) != 0 {
		t.Fatalf("lost-response retry overrode parent's reopen: %+v %v %v", item, replay, err)
	}
	if _, _, err = s.CompleteTodoSynced(todo.ID, "offline-event-one", at.Add(time.Second), now); !errors.Is(err, ErrCompletionConflict) {
		t.Fatalf("changed event accepted: %v", err)
	}
	item, replay, err = s.CompleteTodoSynced(todo.ID, "offline-event-two", now, now)
	if err != nil || replay || item.Status != "done" {
		t.Fatalf("new deliberate completion after redo: %+v %v %v", item, replay, err)
	}
}

func TestOfflineCompletionRetentionClockAndDeletion(t *testing.T) {
	s, now := historyStore(t), historyNow()
	todo := historyTodo(t, s, "2026-11-10", "补做旧任务")
	for _, tc := range []struct {
		name string
		at   time.Time
		want error
	}{
		{"expired", CompletionCutoff(now).Add(-time.Second), ErrCompletionTooOld},
		{"future clock", now.Add(5*time.Minute + time.Second), ErrCompletionClock},
	} {
		if _, _, err := s.CompleteTodoSynced(todo.ID, tc.name, tc.at, now); !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	if _, _, err := s.CompleteTodoSynced(todo.ID, "cutoff-event", CompletionCutoff(now), now); err != nil {
		t.Fatal(err)
	}
	if got := completions(t, s, now); len(got) != 1 || got[0].TaskDate != "2026-11-10" {
		t.Fatalf("retention incorrectly used task date: %+v", got)
	}
	if err := s.DeleteTodo(todo.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CompleteTodoSynced(todo.ID, "cutoff-event", CompletionCutoff(now), now); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted task resurrected: %v", err)
	}
	if err := s.PruneCompletionHistory(now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM todo_completion_receipts`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expired receipt retained: %d %v", count, err)
	}
}

func TestOfflineCompletionAndReceiptAreAtomic(t *testing.T) {
	s, now := historyStore(t), historyNow()
	todo := historyTodo(t, s, "2026-11-25", "打卡原子性")
	if _, err := s.db.Exec(`CREATE TRIGGER reject_receipt BEFORE INSERT ON todo_completion_receipts BEGIN SELECT RAISE(ABORT,'test receipt failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CompleteTodoSynced(todo.ID, "atomic-offline-event", now, now); err == nil {
		t.Fatal("expected receipt failure")
	}
	var status string
	if err := s.db.QueryRow(`SELECT status FROM todos WHERE id=?`, todo.ID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("partial completion: %q %v", status, err)
	}
	if got := completions(t, s, now); len(got) != 0 {
		t.Fatalf("history persisted without receipt: %+v", got)
	}
}

func TestConcurrentOfflineRetryCreatesOneReceiptAndHistory(t *testing.T) {
	s, now := historyStore(t), historyNow()
	todo := historyTodo(t, s, "2026-11-25", "重连并发重试")
	var group sync.WaitGroup
	errors := make(chan error, 12)
	for range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := s.CompleteTodoSynced(todo.ID, "concurrent-offline-event", now, now)
			errors <- err
		}()
	}
	group.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := completions(t, s, now); len(got) != 1 {
		t.Fatalf("duplicate history: %+v", got)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM todo_completion_receipts`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate receipts: %d %v", count, err)
	}
}
