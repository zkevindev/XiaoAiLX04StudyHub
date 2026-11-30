package store

import (
	"time"
)

type Poem struct {
	ID                 int64  `json:"id"`
	Title              string `json:"title"`
	Author             string `json:"author"`
	GradeLevel         string `json:"grade_level"`
	SchoolGrade        int    `json:"school_grade"`
	Semester           string `json:"semester"`
	LegacyUnclassified bool   `json:"legacy_unclassified"`
	Content            string `json:"content"`
	CreatedAt          string `json:"created_at"`
}

type ParentMessage struct {
	ID        int64  `json:"id"`
	Sender    string `json:"sender"`
	Content   string `json:"content"`
	ReplyText string `json:"reply_text"`
	RepliedAt string `json:"replied_at"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) MigrateV13() error {
	schema := `
CREATE TABLE IF NOT EXISTS poems (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    title       TEXT NOT NULL,
    author      TEXT NOT NULL DEFAULT '',
    grade_level TEXT NOT NULL DEFAULT 'primary_low',
    content     TEXT NOT NULL,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS parent_messages (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    sender     TEXT NOT NULL DEFAULT '爸爸妈妈',
    content    TEXT NOT NULL,
    reply_text TEXT NOT NULL DEFAULT '',
    replied_at TEXT NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	defaults := map[string]string{
		"night_mode_enabled": "true",
		"night_mode_start":   "21:30",
		"night_mode_end":     "06:30",
		"eye_care_minutes":   "20",
		"pet_idle_seconds":   "60",
		"pet_kind":           "cat",
	}
	for k, v := range defaults {
		_, _ = s.db.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v)
	}

	var pCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM poems`).Scan(&pCount); err == nil && pCount == 0 {
		seedPoems := []struct{ title, author, grade, content string }{
			{"咏鹅", "唐·骆宾王", "primary_low", "鹅，鹅，鹅，\n曲项向天歌。\n白毛浮绿水，\n红掌拨清波。"},
			{"静夜思", "唐·李白", "primary_low", "床前明月光，\n疑是地上霜。\n举头望明月，\n低头思故乡。"},
			{"春晓", "唐·孟浩然", "primary_low", "春眠不觉晓，\n处处闻啼鸟。\n夜来风雨声，\n花落知多少。"},
			{"悯农", "唐·李绅", "primary_low", "锄禾日当午，\n汗滴禾下土。\n谁知盘中餐，\n粒粒皆辛苦。"},
			{"画", "唐·王维", "primary_low", "远看山有色，\n近听水无声。\n春去花还在，\n人来鸟不惊。"},
			{"江南", "汉乐府", "primary_low", "江南可采莲，\n莲叶何田田。\n鱼戏莲叶间。\n鱼戏莲叶东，鱼戏莲叶西，\n鱼戏莲叶南，鱼戏莲叶北。"},
			{"古朗月行", "唐·李白", "primary_low", "小时不识月，\n呼作白玉盘。\n又疑瑶台镜，\n飞在青云端。"},
			{"赠汪伦", "唐·李白", "primary_low", "李白乘舟将欲行，\n忽闻岸上踏歌声。\n桃花潭水深千尺，\n不及汪伦送我情。"},
		}
		for _, p := range seedPoems {
			_, _ = s.db.Exec(
				`INSERT INTO poems(title, author, grade_level, content) VALUES(?, ?, ?, ?)`,
				p.title, p.author, p.grade, p.content,
			)
		}
	}
	for _, alter := range []string{
		`ALTER TABLE mistakes ADD COLUMN review_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE mistakes ADD COLUMN next_review_at TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = s.db.Exec(alter)
	}
	return nil
}

func (s *Store) ListPoems(grade string) ([]Poem, error) {
	q := `SELECT id, title, author, grade_level, content, created_at, school_grade, semester FROM poems`
	args := []any{}
	if grade != "" {
		q += ` WHERE grade_level = ?`
		args = append(args, grade)
	}
	q += ` ORDER BY id ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Poem, 0)
	for rows.Next() {
		var p Poem
		if err := rows.Scan(&p.ID, &p.Title, &p.Author, &p.GradeLevel, &p.Content, &p.CreatedAt, &p.SchoolGrade, &p.Semester); err != nil {
			return nil, err
		}
		p.LegacyUnclassified = p.SchoolGrade < 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPoem(id int64) (Poem, error) {
	var p Poem
	err := s.db.QueryRow(`SELECT id, title, author, grade_level, content, created_at, school_grade, semester FROM poems WHERE id = ?`, id).
		Scan(&p.ID, &p.Title, &p.Author, &p.GradeLevel, &p.Content, &p.CreatedAt, &p.SchoolGrade, &p.Semester)
	p.LegacyUnclassified = p.SchoolGrade < 0
	return p, err
}

func (s *Store) CreatePoem(p Poem) (Poem, error) {
	if p.GradeLevel == "" {
		p.GradeLevel = "primary_low"
	}
	p.SchoolGrade, p.Semester = normalizeStoredProfile(p.GradeLevel, p.SchoolGrade, p.Semester)
	p.LegacyUnclassified = p.SchoolGrade < 0
	res, err := s.db.Exec(
		`INSERT INTO poems(title, author, grade_level, content, school_grade, semester) VALUES(?, ?, ?, ?, ?, ?)`,
		p.Title, p.Author, p.GradeLevel, p.Content, p.SchoolGrade, p.Semester,
	)
	if err != nil {
		return p, err
	}
	p.ID, _ = res.LastInsertId()
	p.CreatedAt = time.Now().Format(time.RFC3339)
	return p, nil
}

func (s *Store) DeletePoem(id int64) error {
	_, err := s.db.Exec(`DELETE FROM poems WHERE id = ?`, id)
	return err
}

// --- Unreviewed Mistakes ---

func (s *Store) ListUnreviewedMistakes(limit int) ([]Mistake, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(
		`SELECT id, subject, grade_level, question, user_answer, correct_answer, ai_hint, reviewed, created_at, school_grade, semester
		 FROM mistakes WHERE reviewed = 0 ORDER BY id DESC LIMIT ?`, limit)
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

func (s *Store) CountUnreviewedMistakes() int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE reviewed = 0`).Scan(&n)
	return n
}

func (s *Store) ResolveMistake(id int64) error {
	_, err := s.db.Exec(`UPDATE mistakes SET reviewed = 1, review_count = review_count + 1, next_review_at = '', review_todo_id = 0, review_paused = 0 WHERE id = ?`, id)
	return err
}

// AdvanceMistakeReview retains the legacy store API while using the shared 1/3/7-day schedule.
func (s *Store) AdvanceMistakeReview(id int64, remembered bool) (reviewCount int, resolved bool, nextReviewAt string, err error) {
	return s.advanceMistakeReview(id, 0, nil, remembered, time.Now())
}

// --- Parent Messages ---

func (s *Store) CreateParentMessage(sender, content string) (ParentMessage, error) {
	if sender == "" {
		sender = "爸爸妈妈"
	}
	res, err := s.db.Exec(`INSERT INTO parent_messages(sender, content) VALUES(?, ?)`, sender, content)
	if err != nil {
		return ParentMessage{}, err
	}
	id, _ := res.LastInsertId()
	return ParentMessage{
		ID:        id,
		Sender:    sender,
		Content:   content,
		CreatedAt: time.Now().Format("15:04"),
	}, nil
}

func (s *Store) ListParentMessages(limit int) ([]ParentMessage, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(
		`SELECT id, sender, content, reply_text, replied_at, datetime(created_at, 'localtime')
		 FROM parent_messages ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParentMessage, 0)
	for rows.Next() {
		var m ParentMessage
		if err := rows.Scan(&m.ID, &m.Sender, &m.Content, &m.ReplyText, &m.RepliedAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ReplyParentMessage(id int64, reply string) error {
	_, err := s.db.Exec(
		`UPDATE parent_messages SET reply_text = ?, replied_at = ? WHERE id = ?`,
		reply, time.Now().Format("15:04"), id,
	)
	return err
}
