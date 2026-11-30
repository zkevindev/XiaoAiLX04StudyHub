package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const CompletionHistoryDays = 15

var ErrBatchConflict = errors.New("batch request already used for different tasks")

type TodoCompletion struct {
	TodoID      int64  `json:"todo_id"`
	TaskDate    string `json:"task_date"`
	Title       string `json:"title"`
	Subject     string `json:"subject"`
	CompletedAt string `json:"completed_at"`
	Legacy      bool   `json:"legacy"`
}

// CompletionCutoff includes today and the preceding fourteen local calendar days.
func CompletionCutoff(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -CompletionHistoryDays+1)
}

func (s *Store) MigrateTodoHistory(now time.Time) error {
	_, err := s.db.Exec(`
 CREATE TABLE IF NOT EXISTS todo_completion_history (
  todo_id INTEGER PRIMARY KEY, task_date TEXT NOT NULL, title TEXT NOT NULL,
  subject TEXT NOT NULL, completed_at TEXT NOT NULL, completed_unix INTEGER NOT NULL,
  legacy INTEGER NOT NULL DEFAULT 0
 );
 CREATE INDEX IF NOT EXISTS idx_todo_completion_time ON todo_completion_history(completed_unix DESC);
 CREATE TABLE IF NOT EXISTS todo_batch_receipts (
  request_id TEXT PRIMARY KEY, digest TEXT NOT NULL, response_json TEXT NOT NULL,
  created_unix INTEGER NOT NULL
 );
 CREATE TABLE IF NOT EXISTS todo_completion_receipts (
  request_id TEXT PRIMARY KEY, todo_id INTEGER NOT NULL, client_unix INTEGER NOT NULL
 );`)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id,task_date,title,subject,completed_at FROM todos WHERE status='done' AND completed_at<>'' AND id NOT IN (SELECT todo_id FROM todo_completion_history)`)
	if err != nil {
		return err
	}
	var old []TodoCompletion
	for rows.Next() {
		var r TodoCompletion
		if err = rows.Scan(&r.TodoID, &r.TaskDate, &r.Title, &r.Subject, &r.CompletedAt); err != nil {
			rows.Close()
			return err
		}
		old = append(old, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	cutoff := CompletionCutoff(now)
	for _, r := range old {
		completed, parseErr := time.Parse(time.RFC3339, r.CompletedAt)
		legacy := 0
		if parseErr != nil {
			// Older releases stored only HH:mm. Keep the inference visible to parents.
			completed, parseErr = time.ParseInLocation("2006-01-02 15:04", r.TaskDate+" "+r.CompletedAt, now.Location())
			legacy = 1
		}
		if parseErr != nil || completed.Before(cutoff) || completed.After(now) {
			if _, err = tx.Exec(`UPDATE todos SET completed_at='' WHERE id=?`, r.TodoID); err != nil {
				return err
			}
			continue
		}
		_, err = tx.Exec(`INSERT INTO todo_completion_history(todo_id,task_date,title,subject,completed_at,completed_unix,legacy) VALUES(?,?,?,?,?,?,?)`, r.TodoID, r.TaskDate, r.Title, r.Subject, completed.Format(time.RFC3339), completed.Unix(), legacy)
		if err != nil {
			return err
		}
	}
	if err = pruneTodoHistory(tx, cutoff); err != nil {
		return err
	}
	return tx.Commit()
}

func pruneTodoHistory(tx *sql.Tx, cutoff time.Time) error {
	// Clear expired completion-time fields, retaining the task itself and its status.
	if _, err := tx.Exec(`UPDATE todos SET completed_at='' WHERE id IN (SELECT todo_id FROM todo_completion_history WHERE completed_unix<?)`, cutoff.Unix()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM todo_completion_history WHERE completed_unix<?`, cutoff.Unix()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM todo_completion_receipts WHERE client_unix<?`, cutoff.Unix()); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM todo_batch_receipts WHERE created_unix<?`, cutoff.Unix())
	return err
}

func (s *Store) PruneCompletionHistory(now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = pruneTodoHistory(tx, CompletionCutoff(now)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListTodoCompletions(now time.Time) ([]TodoCompletion, error) {
	if err := s.PruneCompletionHistory(now); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT todo_id,task_date,title,subject,completed_at,legacy FROM todo_completion_history WHERE completed_unix>=? AND completed_unix<=? ORDER BY completed_unix DESC,todo_id DESC`, CompletionCutoff(now).Unix(), now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TodoCompletion, 0)
	for rows.Next() {
		var r TodoCompletion
		var legacy int
		if err := rows.Scan(&r.TodoID, &r.TaskDate, &r.Title, &r.Subject, &r.CompletedAt, &legacy); err != nil {
			return nil, err
		}
		r.Legacy = legacy != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateTodoBatch atomically stores the whole list and its retry receipt.
func (s *Store) CreateTodoBatch(items []Todo, requestID, digest string) ([]Todo, bool, error) {
	return s.CreateTodoBatchForChild(1, items, requestID, digest)
}

func (s *Store) CreateTodoBatchForChild(profileID int64, items []Todo, requestID, digest string) ([]Todo, bool, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if len(items) == 0 {
		return nil, false, fmt.Errorf("empty task batch")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var oldDigest, raw string
	err = tx.QueryRow(`SELECT digest,response_json FROM todo_batch_receipts WHERE request_id=?`, requestID).Scan(&oldDigest, &raw)
	if err == nil {
		if oldDigest != digest {
			return nil, false, ErrBatchConflict
		}
		var prior []Todo
		if err = json.Unmarshal([]byte(raw), &prior); err != nil {
			return nil, false, err
		}
		return prior, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	var order int
	if err = tx.QueryRow(`SELECT COALESCE(MAX(sort_order),0) FROM todos WHERE task_date=? AND profile_id=?`, items[0].TaskDate, profileID).Scan(&order); err != nil {
		return nil, false, err
	}
	out := make([]Todo, 0, len(items))
	for _, item := range items {
		order++
		item.SortOrder = order
		item.Status = "pending"
		item.ActionType = "plain"
		item.ActionPayload = "{}"
		item.CompletedAt = ""
		ann := 0
		if item.AnnounceTTS {
			ann = 1
		}
		result, e := tx.Exec(`INSERT INTO todos(task_date,title,subject,action_type,action_payload,estimated_min,status,sort_order,announce_tts,profile_id) VALUES(?,?,?,?,?,?,?,?,?,?)`, item.TaskDate, item.Title, item.Subject, item.ActionType, item.ActionPayload, item.EstimatedMin, item.Status, item.SortOrder, ann, profileID)
		if e != nil {
			return nil, false, e
		}
		item.ID, err = result.LastInsertId()
		if err != nil {
			return nil, false, err
		}
		item.CreatedAt = time.Now().Format(time.RFC3339)
		out = append(out, item)
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, false, err
	}
	if _, err = tx.Exec(`INSERT INTO todo_batch_receipts(request_id,digest,response_json,created_unix) VALUES(?,?,?,?)`, requestID, digest, string(encoded), time.Now().Unix()); err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return out, false, nil
}
