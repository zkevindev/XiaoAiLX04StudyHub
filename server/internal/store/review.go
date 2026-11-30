package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

const reviewTimeLayout = "2006-01-02 15:04:05"

type ReviewSummary struct {
	Active   int `json:"active"`
	Paused   int `json:"paused"`
	Mastered int `json:"mastered"`
	DueToday int `json:"due_today"`
}

func (s *Store) MigrateReviewPlans() error {
	if _, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS review_tasks (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    profile_id INTEGER NOT NULL,
    task_date  TEXT NOT NULL,
    todo_id    INTEGER NOT NULL,
    item_count INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    UNIQUE(profile_id, task_date)
);
CREATE INDEX IF NOT EXISTS idx_review_tasks_todo ON review_tasks(todo_id);
`); err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE mistakes ADD COLUMN review_todo_id INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE mistakes ADD COLUMN review_paused INTEGER NOT NULL DEFAULT 0`,
	} {
		_, _ = s.db.Exec(alter)
	}
	_, err := s.db.Exec(
		`UPDATE mistakes SET next_review_at=? WHERE reviewed=0 AND TRIM(next_review_at)=''`,
		time.Now().Format(reviewTimeLayout),
	)
	return err
}

func reviewProfileCondition(alias string, p curriculum.Profile) (string, []any) {
	if alias != "" {
		alias += "."
	}
	return fmt.Sprintf(` AND (%[1]sschool_grade=? OR (%[1]sschool_grade=-1 AND %[1]sgrade_level=?)) AND (%[1]ssemester='all' OR %[1]ssemester=? OR ?='all')`, alias), []any{p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester}
}

func (s *Store) EnsureReviewTaskForChild(profileID int64, p curriculum.Profile, date string, now time.Time) (*Todo, error) {
	if profileID <= 0 {
		profileID = 1
	}
	today := now.Format("2006-01-02")
	if date == "" {
		date = today
	}
	if date != today {
		return nil, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var todoID int64
	var totalAssigned, activeAssigned int
	existing := false
	err = tx.QueryRow(`SELECT todo_id,item_count FROM review_tasks WHERE profile_id=? AND task_date=?`, profileID, date).Scan(&todoID, &totalAssigned)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		existing = true
		var status string
		if err := tx.QueryRow(`SELECT status FROM todos WHERE id=?`, todoID).Scan(&status); err != nil {
			if err == sql.ErrNoRows {
				return nil, nil
			}
			return nil, err
		}
		if status != "pending" {
			return nil, nil
		}
		if err := tx.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE review_todo_id=? AND reviewed=0`, todoID).Scan(&activeAssigned); err != nil {
			return nil, err
		}
	}
	capacity := 6 - totalAssigned
	if existing && capacity <= 0 {
		if err := updateReviewTodoPayload(tx, todoID, date, activeAssigned); err != nil {
			return nil, err
		}
		return nil, tx.Commit()
	}
	condition, args := reviewProfileCondition("", p)
	query := `SELECT id FROM mistakes WHERE profile_id=? AND reviewed=0 AND review_paused=0 AND review_todo_id=0 AND next_review_at<>'' AND next_review_at<=?` + condition + ` ORDER BY next_review_at ASC, id ASC LIMIT ?`
	queryArgs := []any{profileID, now.Format(reviewTimeLayout)}
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, capacity)
	rows, err := tx.Query(query, queryArgs...)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, capacity)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if !existing && len(ids) == 0 {
		return nil, nil
	}
	createdAt := now.Format(time.RFC3339)
	if !existing {
		payload, _ := json.Marshal(map[string]any{"review_date": date, "count": len(ids), "daily_limit": 6})
		res, err := tx.Exec(`
			INSERT INTO todos(task_date,title,subject,action_type,action_payload,estimated_min,status,sort_order,announce_tts,profile_id)
			VALUES(?,?,?,?,?,?,'pending',-100,0,?)`,
			date, "今日错题复习", "general", "mistake_review", string(payload), reviewMinutes(len(ids)), profileID,
		)
		if err != nil {
			return nil, err
		}
		todoID, _ = res.LastInsertId()
	}
	if len(ids) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		updateArgs := []any{todoID}
		for _, id := range ids {
			updateArgs = append(updateArgs, id)
		}
		if _, err := tx.Exec(`UPDATE mistakes SET review_todo_id=? WHERE id IN (`+placeholders+`)`, updateArgs...); err != nil {
			return nil, err
		}
	}
	activeAssigned += len(ids)
	if existing {
		if _, err := tx.Exec(`UPDATE review_tasks SET item_count=item_count+? WHERE profile_id=? AND task_date=?`, len(ids), profileID, date); err != nil {
			return nil, err
		}
		if err := updateReviewTodoPayload(tx, todoID, date, activeAssigned); err != nil {
			return nil, err
		}
		return nil, tx.Commit()
	}
	if _, err := tx.Exec(`INSERT INTO review_tasks(profile_id,task_date,todo_id,item_count,created_at) VALUES(?,?,?,?,?)`, profileID, date, todoID, len(ids), createdAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	payload, _ := json.Marshal(map[string]any{"review_date": date, "count": len(ids), "daily_limit": 6})
	return &Todo{ID: todoID, TaskDate: date, Title: "今日错题复习", Subject: "general", ActionType: "mistake_review", ActionPayload: string(payload), EstimatedMin: reviewMinutes(len(ids)), Status: "pending", SortOrder: -100, AnnounceTTS: false, CreatedAt: createdAt}, nil
}

func reviewMinutes(count int) int {
	minutes := count * 2
	if minutes < 5 {
		minutes = 5
	}
	if minutes > 15 {
		minutes = 15
	}
	return minutes
}

func updateReviewTodoPayload(tx *sql.Tx, todoID int64, date string, count int) error {
	payload, _ := json.Marshal(map[string]any{"review_date": date, "count": count, "daily_limit": 6})
	_, err := tx.Exec(`UPDATE todos SET action_payload=?,estimated_min=? WHERE id=? AND action_type='mistake_review'`, string(payload), reviewMinutes(count), todoID)
	return err
}

const reviewMistakeColumns = `id,subject,grade_level,question,user_answer,correct_answer,ai_hint,reviewed,created_at,school_grade,semester,review_count,next_review_at,review_paused,review_todo_id`

func scanReviewMistake(row interface{ Scan(...any) error }) (Mistake, error) {
	var m Mistake
	var reviewed, paused int
	err := row.Scan(&m.ID, &m.Subject, &m.GradeLevel, &m.Question, &m.UserAnswer, &m.CorrectAnswer, &m.AIHint, &reviewed, &m.CreatedAt, &m.SchoolGrade, &m.Semester, &m.ReviewCount, &m.NextReviewAt, &paused, &m.ReviewTodoID)
	m.Reviewed = reviewed != 0
	m.ReviewPaused = paused != 0
	m.LegacyUnclassified = m.SchoolGrade < 0
	return m, err
}

func (s *Store) ListReviewTaskMistakes(profileID int64, p curriculum.Profile, todoID int64) ([]Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	condition, args := reviewProfileCondition("m", p)
	query := `SELECT m.` + strings.ReplaceAll(reviewMistakeColumns, ",", ",m.") + ` FROM mistakes m JOIN todos t ON t.id=m.review_todo_id WHERE m.profile_id=? AND m.review_todo_id=? AND m.reviewed=0 AND t.profile_id=? AND t.action_type='mistake_review'` + condition + ` ORDER BY m.id ASC`
	queryArgs := []any{profileID, todoID, profileID}
	queryArgs = append(queryArgs, args...)
	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Mistake, 0)
	for rows.Next() {
		m, err := scanReviewMistake(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ListReviewPlansForChild(profileID int64, limit int) ([]Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT `+reviewMistakeColumns+` FROM mistakes WHERE profile_id=? ORDER BY reviewed ASC, review_paused ASC, CASE WHEN reviewed=0 AND next_review_at<>'' THEN next_review_at ELSE created_at END ASC, id DESC LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Mistake, 0)
	for rows.Next() {
		m, err := scanReviewMistake(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ReviewSummaryForChild(profileID int64, now time.Time) ReviewSummary {
	if profileID <= 0 {
		profileID = 1
	}
	var out ReviewSummary
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE profile_id=? AND reviewed=0 AND review_paused=0`, profileID).Scan(&out.Active)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE profile_id=? AND reviewed=0 AND review_paused=1`, profileID).Scan(&out.Paused)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE profile_id=? AND reviewed=1`, profileID).Scan(&out.Mastered)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE profile_id=? AND reviewed=0 AND review_paused=0 AND next_review_at<>'' AND next_review_at<=?`, profileID, now.Format(reviewTimeLayout)).Scan(&out.DueToday)
	return out
}

func (s *Store) GetReviewPlanForChild(profileID, id int64) (Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	return scanReviewMistake(s.db.QueryRow(`SELECT `+reviewMistakeColumns+` FROM mistakes WHERE id=? AND profile_id=?`, id, profileID))
}

func (s *Store) UpdateReviewPlanForChild(profileID, id int64, action, dueDate string, now time.Time) (Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	m, err := s.GetReviewPlanForChild(profileID, id)
	if err != nil {
		return m, err
	}
	if m.Reviewed && action != "reset" {
		return m, fmt.Errorf("已掌握错题只能重新开始复习")
	}
	var query string
	var args []any
	switch action {
	case "tomorrow":
		query = `UPDATE mistakes SET review_paused=0,review_todo_id=0,next_review_at=? WHERE id=? AND profile_id=?`
		args = []any{now.AddDate(0, 0, 1).Format(reviewTimeLayout), id, profileID}
	case "pause":
		query = `UPDATE mistakes SET review_paused=1,review_todo_id=0 WHERE id=? AND profile_id=?`
		args = []any{id, profileID}
	case "resume":
		query = `UPDATE mistakes SET review_paused=0,review_todo_id=0,next_review_at=? WHERE id=? AND profile_id=?`
		args = []any{now.Format(reviewTimeLayout), id, profileID}
	case "reset":
		query = `UPDATE mistakes SET reviewed=0,review_count=0,review_paused=0,review_todo_id=0,next_review_at=? WHERE id=? AND profile_id=?`
		args = []any{now.AddDate(0, 0, 1).Format(reviewTimeLayout), id, profileID}
	case "due_date":
		parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dueDate), now.Location())
		if err != nil {
			return m, fmt.Errorf("复习日期格式应为 YYYY-MM-DD")
		}
		if parsed.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())) {
			return m, fmt.Errorf("复习日期不能早于今天")
		}
		query = `UPDATE mistakes SET review_paused=0,review_todo_id=0,next_review_at=? WHERE id=? AND profile_id=?`
		args = []any{parsed.Format(reviewTimeLayout), id, profileID}
	default:
		return m, fmt.Errorf("不支持的复习计划操作")
	}
	if _, err := s.db.Exec(query, args...); err != nil {
		return m, err
	}
	return s.GetReviewPlanForChild(profileID, id)
}

func (s *Store) advanceMistakeReview(id, profileID int64, p *curriculum.Profile, remembered bool, now time.Time) (reviewCount int, resolved bool, nextReviewAt string, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, false, "", err
	}
	defer tx.Rollback()
	query := `SELECT review_count FROM mistakes WHERE id=? AND reviewed=0`
	args := []any{id}
	if profileID > 0 {
		query += ` AND profile_id=?`
		args = append(args, profileID)
	}
	if p != nil {
		condition, profileArgs := reviewProfileCondition("", *p)
		query += condition
		args = append(args, profileArgs...)
	}
	var current int
	if err := tx.QueryRow(query, args...).Scan(&current); err != nil {
		return 0, false, "", err
	}
	if !remembered {
		nextReviewAt = now.AddDate(0, 0, 1).Format(reviewTimeLayout)
		_, err = tx.Exec(`UPDATE mistakes SET review_count=0,next_review_at=?,review_todo_id=0 WHERE id=?`, nextReviewAt, id)
		if err != nil {
			return 0, false, "", err
		}
		return 0, false, nextReviewAt, tx.Commit()
	}
	reviewCount = current + 1
	if reviewCount >= 3 {
		_, err = tx.Exec(`UPDATE mistakes SET reviewed=1,review_count=?,next_review_at='',review_paused=0,review_todo_id=0 WHERE id=?`, reviewCount, id)
		if err != nil {
			return 0, false, "", err
		}
		return reviewCount, true, "", tx.Commit()
	}
	interval := 3
	if reviewCount == 2 {
		interval = 7
	}
	nextReviewAt = now.AddDate(0, 0, interval).Format(reviewTimeLayout)
	_, err = tx.Exec(`UPDATE mistakes SET review_count=?,next_review_at=?,review_todo_id=0 WHERE id=?`, reviewCount, nextReviewAt, id)
	if err != nil {
		return 0, false, "", err
	}
	return reviewCount, false, nextReviewAt, tx.Commit()
}

func (s *Store) AdvanceMistakeReviewForChild(id, profileID int64, p curriculum.Profile, remembered bool, now time.Time) (int, bool, string, error) {
	if profileID <= 0 {
		profileID = 1
	}
	return s.advanceMistakeReview(id, profileID, &p, remembered, now)
}

func (s *Store) ResolveMistakeForChild(id, profileID int64, p curriculum.Profile) (bool, error) {
	if profileID <= 0 {
		profileID = 1
	}
	condition, args := reviewProfileCondition("", p)
	queryArgs := []any{id, profileID}
	queryArgs = append(queryArgs, args...)
	res, err := s.db.Exec(`UPDATE mistakes SET reviewed=1,next_review_at='',review_paused=0,review_todo_id=0 WHERE id=? AND profile_id=? AND reviewed=0`+condition, queryArgs...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) releaseReviewTodo(tx *sql.Tx, todoID int64, now time.Time) error {
	_, err := tx.Exec(`UPDATE mistakes SET review_todo_id=0,next_review_at=? WHERE review_todo_id=? AND reviewed=0`, now.AddDate(0, 0, 1).Format(reviewTimeLayout), todoID)
	return err
}
