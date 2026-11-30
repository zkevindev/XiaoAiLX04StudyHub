package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

type ChildProfile struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SchoolGrade int    `json:"school_grade"`
	Semester    string `json:"semester"`
	GradeLevel  string `json:"grade_level"`
	GradeLabel  string `json:"grade_label"`
	PetKind     string `json:"pet_kind"`
	IsDefault   bool   `json:"is_default"`
	CreatedAt   string `json:"created_at"`
}

func (c ChildProfile) CurriculumProfile() curriculum.Profile {
	return curriculum.ResolveProfile(c.GradeLevel, c.GradeLabel, strconv.Itoa(c.SchoolGrade), c.Semester)
}

func (s *Store) initChildProfilesSchema() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS child_profiles (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT NOT NULL,
    school_grade INTEGER NOT NULL DEFAULT 1,
    semester     TEXT NOT NULL DEFAULT 'first',
    grade_level  TEXT NOT NULL DEFAULT 'primary_low',
    grade_label  TEXT NOT NULL DEFAULT '一年级',
    pet_kind     TEXT NOT NULL DEFAULT 'cat',
    is_default   INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL DEFAULT ''
);`)
	if err != nil {
		return err
	}
	for _, alter := range []string{
		`ALTER TABLE todos ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE star_logs ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE rewards ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE mistakes ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE devices ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1`,
	} {
		_, _ = s.db.Exec(alter)
	}
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM child_profiles WHERE id = 1`).Scan(&cnt); err == nil && cnt == 0 {
		settings, _ := s.GetAllSettings()
		p := curriculum.ResolveProfile(settings["grade_level"], settings["grade_label"], settings["school_grade"], settings["semester"])
		pet := settings["pet_kind"]
		if pet == "" {
			pet = "cat"
		}
		_, _ = s.db.Exec(
			`INSERT INTO child_profiles(id, name, school_grade, semester, grade_level, grade_label, pet_kind, is_default, created_at) VALUES(1, '默认宝贝', ?, ?, ?, ?, ?, 1, ?)`,
			p.SchoolGrade, p.Semester, p.LegacyLevel(), p.Label(), pet, time.Now().Format("2006-01-02 15:04:05"),
		)
	}
	return nil
}

func (s *Store) SyncDefaultChildProfileFromSettings() {
	settings, err := s.GetAllSettings()
	if err != nil {
		return
	}
	p := curriculum.ResolveProfile(settings["grade_level"], settings["grade_label"], settings["school_grade"], settings["semester"])
	pet := settings["pet_kind"]
	if pet == "" {
		pet = "cat"
	}
	_, _ = s.db.Exec(
		`UPDATE child_profiles SET school_grade=?, semester=?, grade_level=?, grade_label=?, pet_kind=? WHERE id=1`,
		p.SchoolGrade, p.Semester, p.LegacyLevel(), p.Label(), pet,
	)
}

func (s *Store) ListChildProfiles() ([]ChildProfile, error) {
	rows, err := s.db.Query(`SELECT id, name, school_grade, semester, grade_level, grade_label, pet_kind, is_default, created_at FROM child_profiles ORDER BY is_default DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChildProfile, 0)
	for rows.Next() {
		var c ChildProfile
		var def int
		if err := rows.Scan(&c.ID, &c.Name, &c.SchoolGrade, &c.Semester, &c.GradeLevel, &c.GradeLabel, &c.PetKind, &def, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.IsDefault = def != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetChildProfile(id int64) (ChildProfile, error) {
	if id <= 0 {
		id = 1
	}
	var c ChildProfile
	var def int
	err := s.db.QueryRow(`SELECT id, name, school_grade, semester, grade_level, grade_label, pet_kind, is_default, created_at FROM child_profiles WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.SchoolGrade, &c.Semester, &c.GradeLevel, &c.GradeLabel, &c.PetKind, &def, &c.CreatedAt)
	c.IsDefault = def != 0
	return c, err
}

func (s *Store) CreateChildProfile(c ChildProfile) (ChildProfile, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return c, fmt.Errorf("孩子档案名称不能为空")
	}
	p, err := curriculum.NewProfile(c.SchoolGrade, c.Semester)
	if err != nil {
		p = curriculum.ResolveProfile(c.GradeLevel, c.GradeLabel, strconv.Itoa(c.SchoolGrade), c.Semester)
	}
	if c.PetKind == "" {
		c.PetKind = "cat"
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := s.db.Exec(
		`INSERT INTO child_profiles(name, school_grade, semester, grade_level, grade_label, pet_kind, is_default, created_at) VALUES(?, ?, ?, ?, ?, ?, 0, ?)`,
		c.Name, p.SchoolGrade, p.Semester, p.LegacyLevel(), p.Label(), c.PetKind, now,
	)
	if err != nil {
		return c, err
	}
	id, _ := res.LastInsertId()
	return s.GetChildProfile(id)
}

func (s *Store) UpdateChildProfile(c ChildProfile) (ChildProfile, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return c, fmt.Errorf("孩子档案名称不能为空")
	}
	p, err := curriculum.NewProfile(c.SchoolGrade, c.Semester)
	if err != nil {
		p = curriculum.ResolveProfile(c.GradeLevel, c.GradeLabel, strconv.Itoa(c.SchoolGrade), c.Semester)
	}
	if c.PetKind == "" {
		c.PetKind = "cat"
	}
	res, err := s.db.Exec(
		`UPDATE child_profiles SET name=?, school_grade=?, semester=?, grade_level=?, grade_label=?, pet_kind=? WHERE id=?`,
		c.Name, p.SchoolGrade, p.Semester, p.LegacyLevel(), p.Label(), c.PetKind, c.ID,
	)
	if err != nil {
		return c, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return c, sql.ErrNoRows
	}
	if c.ID == 1 {
		_ = s.SetSettings(map[string]string{
			"school_grade": strconv.Itoa(p.SchoolGrade),
			"semester":     p.Semester,
			"grade_level":  p.LegacyLevel(),
			"grade_label":  p.Label(),
			"pet_kind":     c.PetKind,
		})
	}
	return s.GetChildProfile(c.ID)
}

func (s *Store) DeleteChildProfile(id int64) error {
	if id <= 1 {
		return fmt.Errorf("默认孩子档案不能删除")
	}
	_, _ = s.db.Exec(`UPDATE devices SET profile_id = 1 WHERE profile_id = ?`, id)
	_, err := s.db.Exec(`DELETE FROM child_profiles WHERE id = ?`, id)
	return err
}

func (s *Store) SetDeviceProfile(deviceID string, profileID int64) (Device, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if _, err := s.GetChildProfile(profileID); err != nil {
		return Device{}, fmt.Errorf("目标孩子档案不存在")
	}
	res, err := s.db.Exec(`UPDATE devices SET profile_id = ? WHERE device_id = ?`, profileID, deviceID)
	if err != nil {
		return Device{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Device{}, sql.ErrNoRows
	}
	return s.GetDevice(deviceID)
}

func (s *Store) GetDeviceProfileID(deviceID string) int64 {
	if strings.TrimSpace(deviceID) == "" {
		return 1
	}
	var pid int64
	if err := s.db.QueryRow(`SELECT profile_id FROM devices WHERE device_id = ?`, deviceID).Scan(&pid); err == nil && pid > 0 {
		return pid
	}
	return 1
}

// --- Child-Scoped Todos, Stars, Rewards, Mistakes & Completions ---

func (s *Store) ListTodosForChild(profileID int64, date string) ([]Todo, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	rows, err := s.db.Query(`
		SELECT id, task_date, title, subject, action_type, action_payload, estimated_min, status, sort_order, announce_tts, completed_at, created_at
		FROM todos WHERE task_date = ? AND profile_id = ? ORDER BY sort_order ASC, id ASC`, date, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Todo, 0)
	for rows.Next() {
		var t Todo
		var ann int
		if err := rows.Scan(&t.ID, &t.TaskDate, &t.Title, &t.Subject, &t.ActionType, &t.ActionPayload, &t.EstimatedMin, &t.Status, &t.SortOrder, &ann, &t.CompletedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.AnnounceTTS = ann != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTodoForChild(profileID int64, t Todo) (Todo, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if t.TaskDate == "" {
		t.TaskDate = time.Now().Format("2006-01-02")
	}
	if t.Subject == "" {
		t.Subject = "general"
	}
	if t.ActionType == "" {
		t.ActionType = "plain"
	}
	if t.ActionPayload == "" {
		t.ActionPayload = "{}"
	}
	if t.EstimatedMin <= 0 {
		t.EstimatedMin = 15
	}
	t.Status = "pending"
	ann := 0
	if t.AnnounceTTS {
		ann = 1
	}
	res, err := s.db.Exec(`
		INSERT INTO todos(task_date, title, subject, action_type, action_payload, estimated_min, status, sort_order, announce_tts, profile_id)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.TaskDate, t.Title, t.Subject, t.ActionType, t.ActionPayload, t.EstimatedMin, t.Status, t.SortOrder, ann, profileID,
	)
	if err != nil {
		return t, err
	}
	t.ID, _ = res.LastInsertId()
	t.CreatedAt = time.Now().Format(time.RFC3339)
	return t, nil
}

func (s *Store) GetTodoProfileID(todoID int64) int64 {
	var pid int64
	if err := s.db.QueryRow(`SELECT profile_id FROM todos WHERE id = ?`, todoID).Scan(&pid); err == nil && pid > 0 {
		return pid
	}
	return 1
}

func (s *Store) ApplyTemplateForChild(profileID, templateID int64, taskDate string) ([]Todo, error) {
	var raw string
	if err := s.db.QueryRow(`SELECT items_json FROM todo_templates WHERE id = ?`, templateID).Scan(&raw); err != nil {
		return nil, fmt.Errorf("template %d not found: %w", templateID, err)
	}
	var items []TemplateItem
	if err := unmarshalJSON(raw, &items); err != nil {
		return nil, err
	}
	created := make([]Todo, 0, len(items))
	for i, it := range items {
		t, err := s.CreateTodoForChild(profileID, Todo{
			TaskDate:      taskDate,
			Title:         it.Title,
			Subject:       it.Subject,
			ActionType:    it.ActionType,
			ActionPayload: it.ActionPayload,
			EstimatedMin:  it.EstimatedMin,
			SortOrder:     i + 1,
			AnnounceTTS:   false,
		})
		if err != nil {
			return created, err
		}
		created = append(created, t)
	}
	return created, nil
}

func (s *Store) ListTodoCompletionsForChild(profileID int64, now time.Time) ([]TodoCompletion, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if err := s.PruneCompletionHistory(now); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`
		SELECT h.todo_id, h.task_date, h.title, h.subject, h.completed_at, h.legacy
		FROM todo_completion_history h
		LEFT JOIN todos t ON t.id = h.todo_id
		WHERE h.completed_unix >= ? AND h.completed_unix <= ?
		  AND COALESCE(t.profile_id, 1) = ?
		ORDER BY h.completed_unix DESC, h.todo_id DESC`,
		CompletionCutoff(now).Unix(), now.Unix(), profileID)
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

func (s *Store) AwardStarsForChild(profileID int64, delta int, reason, refKey string) (bool, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if delta == 0 {
		return false, nil
	}
	if refKey != "" {
		scopedKey := refKey
		if profileID > 1 {
			scopedKey = fmt.Sprintf("p%d:%s", profileID, refKey)
		}
		res, err := s.db.Exec(
			`INSERT OR IGNORE INTO star_logs(delta, reason, ref_key, profile_id) VALUES(?, ?, ?, ?)`,
			delta, reason, scopedKey, profileID,
		)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		return n > 0, nil
	}
	_, err := s.db.Exec(`INSERT INTO star_logs(delta, reason, ref_key, profile_id) VALUES(?, ?, '', ?)`, delta, reason, profileID)
	return err == nil, err
}

func (s *Store) GetStarSummaryForChild(profileID int64) (StarSummary, error) {
	if profileID <= 0 {
		profileID = 1
	}
	var sum StarSummary
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(delta), 0) FROM star_logs WHERE profile_id = ?`, profileID).Scan(&sum.TotalStars)
	if sum.TotalStars < 0 {
		sum.TotalStars = 0
	}
	today := time.Now().Format("2006-01-02")
	_ = s.db.QueryRow(
		`SELECT COALESCE(SUM(delta), 0) FROM star_logs WHERE profile_id = ? AND delta > 0 AND date(created_at, 'localtime') = ?`,
		profileID, today,
	).Scan(&sum.TodayStars)

	rows, err := s.db.Query(`SELECT DISTINCT task_date FROM todos WHERE profile_id = ? AND status = 'done' ORDER BY task_date DESC LIMIT 60`, profileID)
	if err == nil {
		defer rows.Close()
		doneDates := make(map[string]bool)
		for rows.Next() {
			var d string
			if rows.Scan(&d) == nil {
				doneDates[d] = true
			}
		}
		cur := time.Now()
		if !doneDates[cur.Format("2006-01-02")] {
			cur = cur.AddDate(0, 0, -1)
		}
		for doneDates[cur.Format("2006-01-02")] {
			sum.StreakDays++
			cur = cur.AddDate(0, 0, -1)
		}
	}

	sum.Badges = make([]string, 0)
	if sum.TotalStars >= 1 {
		sum.Badges = append(sum.Badges, "初次打卡")
	}
	if sum.StreakDays >= 3 {
		sum.Badges = append(sum.Badges, "连签3天")
	}
	if sum.StreakDays >= 7 {
		sum.Badges = append(sum.Badges, "自律一周")
	}
	if sum.TotalStars >= 10 {
		sum.Badges = append(sum.Badges, "十星小达人")
	}
	if sum.TotalStars >= 30 {
		sum.Badges = append(sum.Badges, "学习小博士")
	}
	if sum.TodayStars >= 3 {
		sum.Badges = append(sum.Badges, "今日勤奋星")
	}

	rewards, _ := s.ListRewardsForChild(profileID)
	sum.Rewards = rewards

	logs := make([]StarLog, 0)
	lrows, err := s.db.Query(`SELECT id, delta, reason, datetime(created_at, 'localtime') FROM star_logs WHERE profile_id = ? ORDER BY id DESC LIMIT 20`, profileID)
	if err == nil {
		defer lrows.Close()
		for lrows.Next() {
			var l StarLog
			if lrows.Scan(&l.ID, &l.Delta, &l.Reason, &l.CreatedAt) == nil {
				logs = append(logs, l)
			}
		}
	}
	sum.RecentLogs = logs
	return sum, nil
}

func (s *Store) ListRewardsForChild(profileID int64) ([]Reward, error) {
	if profileID <= 0 {
		profileID = 1
	}
	rows, err := s.db.Query(`SELECT id, title, star_cost, redeemed_count, created_at FROM rewards WHERE profile_id = ? ORDER BY star_cost ASC, id ASC`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Reward, 0)
	for rows.Next() {
		var r Reward
		if err := rows.Scan(&r.ID, &r.Title, &r.StarCost, &r.RedeemedCount, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateRewardForChild(profileID int64, title string, cost int) (Reward, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if cost < 1 {
		cost = 5
	}
	res, err := s.db.Exec(`INSERT INTO rewards(title, star_cost, profile_id) VALUES(?, ?, ?)`, title, cost, profileID)
	if err != nil {
		return Reward{}, err
	}
	id, _ := res.LastInsertId()
	return Reward{ID: id, Title: title, StarCost: cost, CreatedAt: time.Now().Format(time.RFC3339)}, nil
}

func (s *Store) RedeemRewardForChild(profileID, id int64) (Reward, error) {
	if profileID <= 0 {
		profileID = 1
	}
	var r Reward
	var rowPID int64
	err := s.db.QueryRow(`SELECT id, title, star_cost, redeemed_count, created_at, profile_id FROM rewards WHERE id = ?`, id).
		Scan(&r.ID, &r.Title, &r.StarCost, &r.RedeemedCount, &r.CreatedAt, &rowPID)
	if err != nil {
		return r, err
	}
	if rowPID > 0 {
		profileID = rowPID
	}
	var total int
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(delta), 0) FROM star_logs WHERE profile_id = ?`, profileID).Scan(&total)
	if total < r.StarCost {
		return r, fmt.Errorf("星星还不够哦（当前 %d 颗，需要 %d 颗）", total, r.StarCost)
	}
	if _, err := s.db.Exec(`INSERT INTO star_logs(delta, reason, ref_key, profile_id) VALUES(?, ?, '', ?)`, -r.StarCost, "兑换心愿："+r.Title, profileID); err != nil {
		return r, err
	}
	if _, err := s.db.Exec(`UPDATE rewards SET redeemed_count = redeemed_count + 1 WHERE id = ?`, id); err != nil {
		return r, err
	}
	r.RedeemedCount++
	return r, nil
}

func (s *Store) AddMistakeForChild(profileID int64, m Mistake) (Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	m.SchoolGrade, m.Semester = normalizeStoredProfile(m.GradeLevel, m.SchoolGrade, m.Semester)
	m.LegacyUnclassified = m.SchoolGrade < 0
	m.NextReviewAt = time.Now().AddDate(0, 0, 1).Format(reviewTimeLayout)
	res, err := s.db.Exec(
		`INSERT INTO mistakes(subject, grade_level, question, user_answer, correct_answer, ai_hint, school_grade, semester, profile_id, next_review_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Subject, m.GradeLevel, m.Question, m.UserAnswer, m.CorrectAnswer, m.AIHint, m.SchoolGrade, m.Semester, profileID, m.NextReviewAt,
	)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	m.CreatedAt = time.Now().Format(time.RFC3339)
	return m, nil
}

func (s *Store) ListUnreviewedMistakesForChild(profileID int64, p curriculum.Profile, limit int) ([]Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id,subject,grade_level,question,user_answer,correct_answer,ai_hint,reviewed,created_at,school_grade,semester
		 FROM mistakes
		 WHERE profile_id=? AND reviewed=0 AND (school_grade=? OR (school_grade=-1 AND grade_level=?)) AND (semester='all' OR semester=? OR ?='all')
		 ORDER BY id DESC LIMIT ?`,
		profileID, p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Mistake, 0)
	for rows.Next() {
		var m Mistake
		var rev int
		if err := rows.Scan(&m.ID, &m.Subject, &m.GradeLevel, &m.Question, &m.UserAnswer, &m.CorrectAnswer, &m.AIHint, &rev, &m.CreatedAt, &m.SchoolGrade, &m.Semester); err != nil {
			return nil, err
		}
		m.Reviewed = rev != 0
		m.LegacyUnclassified = m.SchoolGrade < 0
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) CountUnreviewedMistakesForChild(profileID int64, p curriculum.Profile) int {
	if profileID <= 0 {
		profileID = 1
	}
	var n int
	_ = s.db.QueryRow(
		`SELECT COUNT(*) FROM mistakes WHERE profile_id=? AND reviewed=0 AND (school_grade=? OR (school_grade=-1 AND grade_level=?)) AND (semester='all' OR semester=? OR ?='all')`,
		profileID, p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester,
	).Scan(&n)
	return n
}

func (s *Store) ListMistakesForChild(profileID int64, limit int) ([]Mistake, error) {
	if profileID <= 0 {
		profileID = 1
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(
		`SELECT id, subject, grade_level, question, user_answer, correct_answer, ai_hint, reviewed, created_at, school_grade, semester
		 FROM mistakes WHERE profile_id = ? ORDER BY id DESC LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Mistake, 0)
	for rows.Next() {
		var m Mistake
		var rev int
		if err := rows.Scan(&m.ID, &m.Subject, &m.GradeLevel, &m.Question, &m.UserAnswer, &m.CorrectAnswer, &m.AIHint, &rev, &m.CreatedAt, &m.SchoolGrade, &m.Semester); err != nil {
			return nil, err
		}
		m.Reviewed = rev != 0
		m.LegacyUnclassified = m.SchoolGrade < 0
		out = append(out, m)
	}
	return out, rows.Err()
}
