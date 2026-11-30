package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Todo struct {
	ID            int64  `json:"id"`
	TaskDate      string `json:"task_date"`
	Title         string `json:"title"`
	Subject       string `json:"subject"`        // general | english | chinese | math | focus | music
	ActionType    string `json:"action_type"`    // plain | english_words | chinese_dictation | math_quiz | mistake_review | focus_timer | music
	ActionPayload string `json:"action_payload"` // JSON string
	EstimatedMin  int    `json:"estimated_min"`
	Status        string `json:"status"` // pending | done
	SortOrder     int    `json:"sort_order"`
	AnnounceTTS   bool   `json:"announce_tts"`
	CompletedAt   string `json:"completed_at,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type TodoTemplate struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Items     json.RawMessage `json:"items"`
	CreatedAt string          `json:"created_at"`
}

type TemplateItem struct {
	Title         string `json:"title"`
	Subject       string `json:"subject"`
	ActionType    string `json:"action_type"`
	ActionPayload string `json:"action_payload"`
	EstimatedMin  int    `json:"estimated_min"`
}

type WordList struct {
	ID                 int64           `json:"id"`
	Subject            string          `json:"subject"` // english | chinese
	Title              string          `json:"title"`
	GradeLevel         string          `json:"grade_level"` // legacy phase
	SchoolGrade        int             `json:"school_grade"`
	Semester           string          `json:"semester"`
	LegacyUnclassified bool            `json:"legacy_unclassified"`
	Items              json.RawMessage `json:"items"`
	IsActive           bool            `json:"is_active"`
	CreatedAt          string          `json:"created_at"`
}

type Mistake struct {
	ID                 int64  `json:"id"`
	Subject            string `json:"subject"`
	GradeLevel         string `json:"grade_level"`
	SchoolGrade        int    `json:"school_grade"`
	Semester           string `json:"semester"`
	LegacyUnclassified bool   `json:"legacy_unclassified"`
	Question           string `json:"question"`
	UserAnswer         string `json:"user_answer"`
	CorrectAnswer      string `json:"correct_answer"`
	AIHint             string `json:"ai_hint"`
	Reviewed           bool   `json:"reviewed"`
	ReviewCount        int    `json:"review_count"`
	NextReviewAt       string `json:"next_review_at,omitempty"`
	ReviewPaused       bool   `json:"review_paused"`
	ReviewTodoID       int64  `json:"review_todo_id"`
	CreatedAt          string `json:"created_at"`
}

type ChatLog struct {
	ID            int64  `json:"id"`
	GradeLevel    string `json:"grade_level"`
	Subject       string `json:"subject"`
	UserText      string `json:"user_text"`
	AssistantText string `json:"assistant_text"`
	CreatedAt     string `json:"created_at"`
}

type StarLog struct {
	ID        int64  `json:"id"`
	Delta     int    `json:"delta"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
}

type Reward struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	StarCost      int    `json:"star_cost"`
	RedeemedCount int    `json:"redeemed_count"`
	CreatedAt     string `json:"created_at"`
}

type StarSummary struct {
	TotalStars int       `json:"total_stars"`
	TodayStars int       `json:"today_stars"`
	StreakDays int       `json:"streak_days"`
	Badges     []string  `json:"badges"`
	Rewards    []Reward  `json:"rewards"`
	RecentLogs []StarLog `json:"recent_logs"`
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "studyhub.db")
	info, statErr := os.Stat(dbPath)
	if statErr != nil && !os.IsNotExist(statErr) {
		return nil, statErr
	}
	newDatabase := os.IsNotExist(statErr) || (statErr == nil && info.Size() == 0)
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.seedIfEmpty(newDatabase); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateV13(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateStories(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateTodoHistory(time.Now()); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateCurriculumProfiles(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateReviewPlans(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.MigrateTextbooks(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS admin_credentials (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    password_hash TEXT NOT NULL,
    recovery_hash TEXT NOT NULL,
    session_key   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS todos (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    task_date       TEXT NOT NULL,
    title           TEXT NOT NULL,
    subject         TEXT NOT NULL DEFAULT 'general',
    action_type     TEXT NOT NULL DEFAULT 'plain',
    action_payload  TEXT NOT NULL DEFAULT '{}',
    estimated_min   INTEGER NOT NULL DEFAULT 15,
    status          TEXT NOT NULL DEFAULT 'pending',
    sort_order      INTEGER NOT NULL DEFAULT 0,
    announce_tts    INTEGER NOT NULL DEFAULT 1,
    completed_at    TEXT DEFAULT '',
    created_at      DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_todos_date ON todos(task_date, sort_order);

CREATE TABLE IF NOT EXISTS todo_templates (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL,
    items_json TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS word_lists (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    subject     TEXT NOT NULL,
    title       TEXT NOT NULL,
    grade_level TEXT NOT NULL,
    items_json  TEXT NOT NULL,
    is_active   INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS mistakes (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    subject        TEXT NOT NULL,
    grade_level    TEXT NOT NULL,
    question       TEXT NOT NULL,
    user_answer    TEXT DEFAULT '',
    correct_answer TEXT DEFAULT '',
    ai_hint        TEXT DEFAULT '',
    reviewed       INTEGER NOT NULL DEFAULT 0,
    created_at     DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS chat_logs (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    grade_level    TEXT NOT NULL,
    subject        TEXT NOT NULL DEFAULT 'general',
    user_text      TEXT NOT NULL,
    assistant_text TEXT NOT NULL,
    created_at     DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS star_logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    delta      INTEGER NOT NULL,
    reason     TEXT NOT NULL,
    ref_key    TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_star_logs_ref ON star_logs(ref_key) WHERE ref_key <> '';

CREATE TABLE IF NOT EXISTS rewards (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    title          TEXT NOT NULL,
    star_cost      INTEGER NOT NULL DEFAULT 10,
    redeemed_count INTEGER NOT NULL DEFAULT 0,
    created_at     DATETIME DEFAULT CURRENT_TIMESTAMP
);
`
	_, err := s.db.Exec(schema + voiceUsageSchema)
	if err != nil {
		return err
	}
	if err := s.initDevicesSchema(); err != nil {
		return err
	}
	if err := s.initSchedulesSchema(); err != nil {
		return err
	}
	return s.initChildProfilesSchema()
}

func unmarshalJSON(raw string, dst any) error {
	return json.Unmarshal([]byte(raw), dst)
}

func (s *Store) seedIfEmpty(newDatabase bool) error {
	defaults := map[string]string{
		"grade_level":         "primary_low",
		"grade_label":         "二年级",
		"wake_word":           "小智老师",
		"wake_word_pinyin":    "x iǎo zh ì l ǎo sh ī",
		"wake_word_enabled":   "false",
		"deepseek_api_key":    "",
		"deepseek_base_url":   "https://api.deepseek.com/v1",
		"deepseek_model":      "deepseek-chat",
		"tts_voice_zh":        "zh-CN-XiaoxiaoNeural",
		"tts_voice_en":        "en-US-AriaNeural",
		"tts_rate":            "+0%",
		"asr_base_url":        "",
		"asr_api_key":         "",
		"asr_model":           "whisper-1",
		"announce_new_todo":   "true",
		"music_require_todos": "false",
	}
	for k, v := range defaults {
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return err
		}
	}

	var wlCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM word_lists`).Scan(&wlCount); err != nil {
		return err
	}
	if wlCount == 0 {
		seedLists := []struct {
			subject, title, grade, items string
		}{
			{
				"english", "小学低年级 · 自然科学启蒙", "primary_low",
				`[
					{"word":"butterfly","phonetic":"/ˈbʌtərflaɪ/","meaning":"n. 蝴蝶","example":"Look at the butterfly in the garden."},
					{"word":"rainbow","phonetic":"/ˈreɪnboʊ/","meaning":"n. 彩虹","example":"A bright rainbow appeared after the rain."},
					{"word":"morning","phonetic":"/ˈmɔːrnɪŋ/","meaning":"n. 早晨","example":"Good morning, let us start reading."},
					{"word":"sunshine","phonetic":"/ˈsʌnʃaɪn/","meaning":"n. 阳光","example":"Plants need warm sunshine to grow."},
					{"word":"library","phonetic":"/ˈlaɪbreri/","meaning":"n. 图书馆","example":"We read picture books in the library."},
					{"word":"elephant","phonetic":"/ˈelɪfənt/","meaning":"n. 大象","example":"The elephant has a long trunk."}
				]`,
			},
			{
				"english", "小学高年级 · 核心进阶词汇", "primary_high",
				`[
					{"word":"curiosity","phonetic":"/ˌkjʊriˈɑːsəti/","meaning":"n. 好奇心","example":"Curiosity helps us discover how the world works."},
					{"word":"adventure","phonetic":"/ədˈventʃər/","meaning":"n. 冒险；奇遇","example":"Reading a great book is like going on an adventure."},
					{"word":"practice","phonetic":"/ˈpræktɪs/","meaning":"v./n. 练习","example":"Daily practice makes your English much better."},
					{"word":"discover","phonetic":"/dɪˈskʌvər/","meaning":"v. 发现","example":"Scientists discover new stars every year."},
					{"word":"confident","phonetic":"/ˈkɑːnfɪdənt/","meaning":"adj. 自信的","example":"Speak loudly and be confident."}
				]`,
			},
			{
				"english", "初中 · 高频阅读词表", "junior",
				`[
					{"word":"sustainable","phonetic":"/səˈsteɪnəbl/","meaning":"adj. 可持续的","example":"Solar power is a sustainable energy source."},
					{"word":"perspective","phonetic":"/pərˈspektɪv/","meaning":"n. 视角；观点","example":"Try looking at the math problem from a new perspective."},
					{"word":"efficient","phonetic":"/ɪˈfɪʃnt/","meaning":"adj. 高效的","example":"Making a daily checklist is an efficient study habit."},
					{"word":"perseverance","phonetic":"/ˌpɜːrsəˈvɪrəns/","meaning":"n. 毅力；坚持不懈","example":"Success comes from patience and perseverance."}
				]`,
			},
			{
				"chinese", "小学低年级 · 春日生字听写", "primary_low",
				`[
					{"word":"春暖花开","pinyin":"chūn nuǎn huā kāi","note":"形容春天气候温暖，百花盛开"},
					{"word":"柳绿花红","pinyin":"liǔ lǜ huā hóng","note":"形容春天花木繁盛的美丽景象"},
					{"word":"认真","pinyin":"rèn zhēn","note":"态度端正，一丝不苟"},
					{"word":"温暖","pinyin":"wēn nuǎn","note":"暖和，使人感到舒适"},
					{"word":"勇敢","pinyin":"yǒng gǎn","note":"不怕困难和危险"},
					{"word":"仔细","pinyin":"zǐ xì","note":"细心，不马虎"}
				]`,
			},
			{
				"chinese", "小学高年级 · 易错成语听写", "primary_high",
				`[
					{"word":"勤能补拙","pinyin":"qín néng bǔ zhuō","note":"勤奋能够弥补自身的不足"},
					{"word":"循序渐进","pinyin":"xún xù jiàn jìn","note":"按照一定的步骤逐渐深入"},
					{"word":"专心致志","pinyin":"zhuān xīn zhì zhì","note":"把心思全放在上面，形容非常专注"},
					{"word":"融会贯通","pinyin":"róng huì guàn tōng","note":"把各方面的知识融合起来彻底理解"}
				]`,
			},
			{
				"chinese", "初中 · 经典名句与易错词", "junior",
				`[
					{"word":"不以物喜","pinyin":"bù yǐ wù xǐ","note":"《岳阳楼记》：不因外物好坏而喜悦"},
					{"word":"温故知新","pinyin":"wēn gù zhī xīn","note":"《论语》：温习旧知识能获得新体会"},
					{"word":"锲而不舍","pinyin":"qiè ér bù shě","note":"坚持不懈地雕刻，比喻有恒心"},
					{"word":"相得益彰","pinyin":"xiāng dé yì zhāng","note":"互相配合，双方的长处更能显现"}
				]`,
			},
		}
		for _, sl := range seedLists {
			if _, err := s.db.Exec(
				`INSERT INTO word_lists(subject, title, grade_level, items_json, is_active) VALUES(?, ?, ?, ?, 1)`,
				sl.subject, sl.title, sl.grade, sl.items,
			); err != nil {
				return err
			}
		}
	}

	var tplCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM todo_templates`).Scan(&tplCount); err != nil {
		return err
	}
	if tplCount == 0 {
		tpl := `[
			{"title":"英语：跟读今日词卡 6 个","subject":"english","action_type":"english_words","action_payload":"{}","estimated_min":10},
			{"title":"语文：生字词听写报幕","subject":"chinese","action_type":"chinese_dictation","action_payload":"{}","estimated_min":10},
			{"title":"数学：每日口算 10 题","subject":"math","action_type":"math_quiz","action_payload":"{\"count\":10}","estimated_min":10},
			{"title":"纸质课外阅读 20 分钟","subject":"focus","action_type":"focus_timer","action_payload":"{\"minutes\":20}","estimated_min":20}
		]`
		if _, err := s.db.Exec(`INSERT INTO todo_templates(name, items_json) VALUES(?, ?)`, "工作日标准学习清单", tpl); err != nil {
			return err
		}
	}

	// Examples are a first-run introduction, never an automatic daily dispatch.
	// An existing family may intentionally leave today empty or remove all tasks.
	if newDatabase {
		today := time.Now().Format("2006-01-02")
		var todoCount int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM todos WHERE task_date = ?`, today).Scan(&todoCount); err != nil {
			return err
		}
		if todoCount == 0 {
			_, _ = s.ApplyTemplate(1, today)
		}
	}

	var rwCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM rewards`).Scan(&rwCount); err == nil && rwCount == 0 {
		seedRewards := []struct {
			title string
			cost  int
		}{
			{"额外听 30 分钟喜欢的歌", 5},
			{"挑一本喜欢的新绘本", 15},
			{"周末去公园或游乐场玩", 20},
		}
		for _, r := range seedRewards {
			_, _ = s.db.Exec(`INSERT INTO rewards(title, star_cost) VALUES(?, ?)`, r.title, r.cost)
		}
	}
	return nil
}

// --- Settings ---

func (s *Store) GetAllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) GetSetting(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *Store) SetSettings(kv map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range kv {
		if _, err := tx.Exec(
			`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)
			 ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP`,
			k, v,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Todos ---

func (s *Store) ListTodos(taskDate string) ([]Todo, error) {
	if taskDate == "" {
		taskDate = time.Now().Format("2006-01-02")
	}
	rows, err := s.db.Query(`
		SELECT id, task_date, title, subject, action_type, action_payload, estimated_min, status, sort_order, announce_tts, completed_at, created_at
		FROM todos WHERE task_date = ? ORDER BY sort_order ASC, id ASC`, taskDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]Todo, 0)
	for rows.Next() {
		var t Todo
		var ann int
		if err := rows.Scan(&t.ID, &t.TaskDate, &t.Title, &t.Subject, &t.ActionType, &t.ActionPayload, &t.EstimatedMin, &t.Status, &t.SortOrder, &ann, &t.CompletedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.AnnounceTTS = ann != 0
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *Store) CreateTodo(t Todo) (Todo, error) {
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
	if t.Status == "" {
		t.Status = "pending"
	}
	ann := 0
	if t.AnnounceTTS {
		ann = 1
	}
	res, err := s.db.Exec(`
		INSERT INTO todos(task_date, title, subject, action_type, action_payload, estimated_min, status, sort_order, announce_tts)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.TaskDate, t.Title, t.Subject, t.ActionType, t.ActionPayload, t.EstimatedMin, t.Status, t.SortOrder, ann,
	)
	if err != nil {
		return t, err
	}
	t.ID, _ = res.LastInsertId()
	t.CreatedAt = time.Now().Format(time.RFC3339)
	return t, nil
}

func (s *Store) UpdateTodo(id int64, patch map[string]any) (Todo, error) {
	return s.updateTodoAt(id, patch, time.Now())
}

func (s *Store) updateTodoAt(id int64, patch map[string]any, now time.Time) (Todo, error) {
	var t Todo
	tx, err := s.db.Begin()
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	var ann int
	err = tx.QueryRow(`
		SELECT id, task_date, title, subject, action_type, action_payload, estimated_min, status, sort_order, announce_tts, completed_at, created_at
		FROM todos WHERE id = ?`, id).Scan(
		&t.ID, &t.TaskDate, &t.Title, &t.Subject, &t.ActionType, &t.ActionPayload, &t.EstimatedMin, &t.Status, &t.SortOrder, &ann, &t.CompletedAt, &t.CreatedAt,
	)
	if err != nil {
		return t, err
	}
	t.AnnounceTTS = ann != 0
	wasDone := t.Status == "done"

	if v, ok := patch["title"].(string); ok && v != "" {
		t.Title = v
	}
	if v, ok := patch["subject"].(string); ok && v != "" {
		t.Subject = v
	}
	if v, ok := patch["action_type"].(string); ok && v != "" {
		t.ActionType = v
	}
	if v, ok := patch["action_payload"].(string); ok && v != "" {
		t.ActionPayload = v
	}
	if v, ok := patch["estimated_min"].(float64); ok && v > 0 {
		t.EstimatedMin = int(v)
	}
	if v, ok := patch["status"].(string); ok && (v == "pending" || v == "done") {
		t.Status = v
		if v == "done" && !wasDone {
			t.CompletedAt = now.Format("15:04")
		} else if v == "pending" {
			t.CompletedAt = ""
		}
	}
	if v, ok := patch["sort_order"].(float64); ok {
		t.SortOrder = int(v)
	}

	_, err = tx.Exec(`
		UPDATE todos SET title=?, subject=?, action_type=?, action_payload=?, estimated_min=?, status=?, sort_order=?, completed_at=?
		WHERE id=?`,
		t.Title, t.Subject, t.ActionType, t.ActionPayload, t.EstimatedMin, t.Status, t.SortOrder, t.CompletedAt, id,
	)
	if err != nil {
		return t, err
	}
	if t.Status == "pending" {
		_, err = tx.Exec(`DELETE FROM todo_completion_history WHERE todo_id=?`, id)
	} else if !wasDone {
		_, err = tx.Exec(`INSERT INTO todo_completion_history(todo_id,task_date,title,subject,completed_at,completed_unix,legacy)
            VALUES(?,?,?,?,?,?,0) ON CONFLICT(todo_id) DO UPDATE SET
            task_date=excluded.task_date,title=excluded.title,subject=excluded.subject,
            completed_at=excluded.completed_at,completed_unix=excluded.completed_unix,legacy=0`,
			id, t.TaskDate, t.Title, t.Subject, now.Format(time.RFC3339), now.Unix())
	}
	if err != nil {
		return t, err
	}
	if t.ActionType == "mistake_review" && t.Status == "done" {
		if err := s.releaseReviewTodo(tx, id, now); err != nil {
			return t, err
		}
	}
	return t, tx.Commit()
}

func (s *Store) DeleteTodo(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.releaseReviewTodo(tx, id, time.Now()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM todos WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Templates ---

func (s *Store) ListTemplates() ([]TodoTemplate, error) {
	rows, err := s.db.Query(`SELECT id, name, items_json, created_at FROM todo_templates ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TodoTemplate, 0)
	for rows.Next() {
		var tp TodoTemplate
		var raw string
		if err := rows.Scan(&tp.ID, &tp.Name, &raw, &tp.CreatedAt); err != nil {
			return nil, err
		}
		tp.Items = json.RawMessage(raw)
		out = append(out, tp)
	}
	return out, rows.Err()
}

func (s *Store) CreateTemplate(name string, items json.RawMessage) (TodoTemplate, error) {
	res, err := s.db.Exec(`INSERT INTO todo_templates(name, items_json) VALUES(?, ?)`, name, string(items))
	if err != nil {
		return TodoTemplate{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetTemplate(id)
}

func (s *Store) DeleteTemplate(id int64) error {
	_, err := s.db.Exec(`DELETE FROM todo_templates WHERE id = ?`, id)
	return err
}

func (s *Store) ApplyTemplate(templateID int64, taskDate string) ([]Todo, error) {
	var raw string
	if err := s.db.QueryRow(`SELECT items_json FROM todo_templates WHERE id = ?`, templateID).Scan(&raw); err != nil {
		return nil, fmt.Errorf("template %d not found: %w", templateID, err)
	}
	var items []TemplateItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, err
	}
	created := make([]Todo, 0, len(items))
	for i, it := range items {
		t, err := s.CreateTodo(Todo{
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
			return nil, err
		}
		created = append(created, t)
	}
	return created, nil
}

// --- WordLists ---

func (s *Store) ListWordLists(subject, grade string) ([]WordList, error) {
	q := `SELECT id, subject, title, grade_level, items_json, is_active, created_at, school_grade, semester FROM word_lists WHERE 1=1`
	args := []any{}
	if subject != "" {
		q += ` AND subject = ?`
		args = append(args, subject)
	}
	if grade != "" {
		q += ` AND grade_level = ?`
		args = append(args, grade)
	}
	q += ` ORDER BY id DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WordList, 0)
	for rows.Next() {
		var w WordList
		var raw string
		var act int
		if err := rows.Scan(&w.ID, &w.Subject, &w.Title, &w.GradeLevel, &raw, &act, &w.CreatedAt, &w.SchoolGrade, &w.Semester); err != nil {
			return nil, err
		}
		w.Items = json.RawMessage(raw)
		w.IsActive = act != 0
		w.LegacyUnclassified = w.SchoolGrade < 0
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) GetWordList(id int64) (WordList, error) {
	var w WordList
	var raw string
	var act int
	err := s.db.QueryRow(`SELECT id, subject, title, grade_level, items_json, is_active, created_at, school_grade, semester FROM word_lists WHERE id = ?`, id).
		Scan(&w.ID, &w.Subject, &w.Title, &w.GradeLevel, &raw, &act, &w.CreatedAt, &w.SchoolGrade, &w.Semester)
	if err != nil {
		return w, err
	}
	w.Items = json.RawMessage(raw)
	w.IsActive = act != 0
	w.LegacyUnclassified = w.SchoolGrade < 0
	return w, nil
}

func (s *Store) CreateWordList(w WordList) (WordList, error) {
	act := 0
	if w.IsActive {
		act = 1
	}
	w.SchoolGrade, w.Semester = normalizeStoredProfile(w.GradeLevel, w.SchoolGrade, w.Semester)
	w.LegacyUnclassified = w.SchoolGrade < 0
	res, err := s.db.Exec(
		`INSERT INTO word_lists(subject, title, grade_level, items_json, is_active, school_grade, semester) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		w.Subject, w.Title, w.GradeLevel, string(w.Items), act, w.SchoolGrade, w.Semester,
	)
	if err != nil {
		return w, err
	}
	w.ID, _ = res.LastInsertId()
	w.CreatedAt = time.Now().Format(time.RFC3339)
	return w, nil
}

func (s *Store) UpdateWordList(w WordList) (WordList, error) {
	act := 0
	if w.IsActive {
		act = 1
	}
	w.SchoolGrade, w.Semester = normalizeStoredProfile(w.GradeLevel, w.SchoolGrade, w.Semester)
	w.LegacyUnclassified = w.SchoolGrade < 0
	res, err := s.db.Exec(
		`UPDATE word_lists SET subject = ?, title = ?, grade_level = ?, items_json = ?, is_active = ?, school_grade = ?, semester = ? WHERE id = ?`,
		w.Subject, w.Title, w.GradeLevel, string(w.Items), act, w.SchoolGrade, w.Semester, w.ID,
	)
	if err != nil {
		return w, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return w, sql.ErrNoRows
	}
	return s.GetWordList(w.ID)
}

func (s *Store) DeleteWordList(id int64) error {
	_, err := s.db.Exec(`DELETE FROM word_lists WHERE id = ?`, id)
	return err
}

// --- Mistakes & ChatLogs ---

func (s *Store) AddMistake(m Mistake) (Mistake, error) {
	m.SchoolGrade, m.Semester = normalizeStoredProfile(m.GradeLevel, m.SchoolGrade, m.Semester)
	m.LegacyUnclassified = m.SchoolGrade < 0
	m.NextReviewAt = time.Now().AddDate(0, 0, 1).Format(reviewTimeLayout)
	res, err := s.db.Exec(
		`INSERT INTO mistakes(subject, grade_level, question, user_answer, correct_answer, ai_hint, school_grade, semester, next_review_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Subject, m.GradeLevel, m.Question, m.UserAnswer, m.CorrectAnswer, m.AIHint, m.SchoolGrade, m.Semester, m.NextReviewAt,
	)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	m.CreatedAt = time.Now().Format(time.RFC3339)
	return m, nil
}

func (s *Store) ListMistakes(limit int) ([]Mistake, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, subject, grade_level, question, user_answer, correct_answer, ai_hint, reviewed, created_at, school_grade, semester FROM mistakes ORDER BY id DESC LIMIT ?`, limit)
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

func (s *Store) AddChatLog(c ChatLog) error {
	_, err := s.db.Exec(
		`INSERT INTO chat_logs(grade_level, subject, user_text, assistant_text) VALUES(?, ?, ?, ?)`,
		c.GradeLevel, c.Subject, c.UserText, c.AssistantText,
	)
	return err
}

func (s *Store) ListChatLogs(limit int) ([]ChatLog, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id, grade_level, subject, user_text, assistant_text, created_at FROM chat_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChatLog, 0)
	for rows.Next() {
		var c ChatLog
		if err := rows.Scan(&c.ID, &c.GradeLevel, &c.Subject, &c.UserText, &c.AssistantText, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
