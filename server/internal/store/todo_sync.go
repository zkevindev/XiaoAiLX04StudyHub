package store

import (
	"database/sql"
	"errors"
	"time"
)

var (
	ErrCompletionTooOld   = errors.New("completion is outside the fifteen-day retention window")
	ErrCompletionClock    = errors.New("completion time is too far in the future")
	ErrCompletionConflict = errors.New("completion request already used for another event")
)

// CompleteTodoSynced keeps the first completion and records an event receipt in the
// same transaction. Retrying a lost response must never undo a parent's later reopen.
func (s *Store) CompleteTodoSynced(id int64, requestID string, at, now time.Time) (Todo, bool, error) {
	var item Todo
	if at.Before(CompletionCutoff(now)) {
		return item, false, ErrCompletionTooOld
	}
	if at.After(now.Add(5 * time.Minute)) {
		return item, false, ErrCompletionClock
	}
	tx, err := s.db.Begin()
	if err != nil {
		return item, false, err
	}
	defer tx.Rollback()
	var priorID, priorAt int64
	err = tx.QueryRow(`SELECT todo_id,client_unix FROM todo_completion_receipts WHERE request_id=?`, requestID).Scan(&priorID, &priorAt)
	replayed := err == nil
	if replayed && (priorID != id || priorAt != at.Unix()) {
		return item, false, ErrCompletionConflict
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return item, false, err
	}
	var announce int
	err = tx.QueryRow(`SELECT id,task_date,title,subject,action_type,action_payload,estimated_min,status,sort_order,announce_tts,completed_at,created_at FROM todos WHERE id=?`, id).Scan(
		&item.ID, &item.TaskDate, &item.Title, &item.Subject, &item.ActionType, &item.ActionPayload, &item.EstimatedMin, &item.Status, &item.SortOrder, &announce, &item.CompletedAt, &item.CreatedAt)
	if err != nil {
		return item, false, err
	}
	item.AnnounceTTS = announce != 0
	if replayed {
		return item, true, nil
	}
	if item.Status != "done" {
		completed := at.In(now.Location())
		if completed.After(now) {
			completed = now
		}
		item.Status, item.CompletedAt = "done", completed.Format("15:04")
		if _, err = tx.Exec(`UPDATE todos SET status='done',completed_at=? WHERE id=?`, item.CompletedAt, id); err != nil {
			return item, false, err
		}
		if _, err = tx.Exec(`INSERT INTO todo_completion_history(todo_id,task_date,title,subject,completed_at,completed_unix,legacy)
		 VALUES(?,?,?,?,?,?,0) ON CONFLICT(todo_id) DO UPDATE SET task_date=excluded.task_date,title=excluded.title,subject=excluded.subject,completed_at=excluded.completed_at,completed_unix=excluded.completed_unix,legacy=0`,
			id, item.TaskDate, item.Title, item.Subject, completed.Format(time.RFC3339), completed.Unix()); err != nil {
			return item, false, err
		}
	}
	if _, err = tx.Exec(`INSERT INTO todo_completion_receipts(request_id,todo_id,client_unix) VALUES(?,?,?)`, requestID, id, at.Unix()); err != nil {
		return item, false, err
	}
	return item, false, tx.Commit()
}
