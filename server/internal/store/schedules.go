package store

import (
	"database/sql"
	"strings"
	"time"
)

type StudySchedule struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	TimeOfDay string `json:"time_of_day"` // HH:MM
	Weekdays  string `json:"weekdays"`    // e.g. "1,2,3,4,5" or "1,2,3,4,5,6,0" (0=Sun)
	Message   string `json:"message"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) initSchedulesSchema() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS study_schedules (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    title       TEXT NOT NULL,
    time_of_day TEXT NOT NULL,
    weekdays    TEXT NOT NULL DEFAULT '1,2,3,4,5,6,0',
    message     TEXT NOT NULL DEFAULT '',
    enabled     INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME DEFAULT CURRENT_TIMESTAMP
);`)
	return err
}

func (s *Store) ListSchedules() ([]StudySchedule, error) {
	rows, err := s.db.Query(`
SELECT id, title, time_of_day, weekdays, message, enabled, created_at
FROM study_schedules ORDER BY time_of_day ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StudySchedule, 0)
	for rows.Next() {
		var sc StudySchedule
		var en int
		if err := rows.Scan(&sc.ID, &sc.Title, &sc.TimeOfDay, &sc.Weekdays, &sc.Message, &en, &sc.CreatedAt); err != nil {
			return nil, err
		}
		sc.Enabled = en != 0
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) CreateSchedule(sc StudySchedule) (StudySchedule, error) {
	sc.Title = strings.TrimSpace(sc.Title)
	sc.TimeOfDay = strings.TrimSpace(sc.TimeOfDay)
	sc.Weekdays = strings.TrimSpace(sc.Weekdays)
	if sc.Weekdays == "" {
		sc.Weekdays = "1,2,3,4,5,6,0"
	}
	sc.Message = strings.TrimSpace(sc.Message)
	en := 0
	if sc.Enabled {
		en = 1
	}
	res, err := s.db.Exec(
		`INSERT INTO study_schedules(title, time_of_day, weekdays, message, enabled) VALUES(?, ?, ?, ?, ?)`,
		sc.Title, sc.TimeOfDay, sc.Weekdays, sc.Message, en,
	)
	if err != nil {
		return sc, err
	}
	sc.ID, _ = res.LastInsertId()
	sc.CreatedAt = time.Now().Format(time.RFC3339)
	return sc, nil
}

func (s *Store) UpdateSchedule(sc StudySchedule) (StudySchedule, error) {
	en := 0
	if sc.Enabled {
		en = 1
	}
	if strings.TrimSpace(sc.Weekdays) == "" {
		sc.Weekdays = "1,2,3,4,5,6,0"
	}
	res, err := s.db.Exec(
		`UPDATE study_schedules SET title = ?, time_of_day = ?, weekdays = ?, message = ?, enabled = ? WHERE id = ?`,
		strings.TrimSpace(sc.Title), strings.TrimSpace(sc.TimeOfDay), strings.TrimSpace(sc.Weekdays), strings.TrimSpace(sc.Message), en, sc.ID,
	)
	if err != nil {
		return sc, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sc, sql.ErrNoRows
	}
	return sc, nil
}

func (s *Store) DeleteSchedule(id int64) error {
	_, err := s.db.Exec(`DELETE FROM study_schedules WHERE id = ?`, id)
	return err
}
