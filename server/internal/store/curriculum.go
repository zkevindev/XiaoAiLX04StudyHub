package store

import (
	"fmt"
	"strconv"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

// MigrateCurriculumProfiles never relabels existing parent resources. Old rows
// remain unclassified until the parent explicitly chooses an actual school year.
func (s *Store) MigrateCurriculumProfiles() error {
	for _, table := range []string{"word_lists", "poems", "mistakes"} {
		rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			return err
		}
		columns := map[string]bool{}
		for rows.Next() {
			var cid, notnull, pk int
			var name, typ string
			var def any
			if err = rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
				rows.Close()
				return err
			}
			columns[name] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if !columns["school_grade"] {
			if _, err = s.db.Exec("ALTER TABLE " + table + " ADD COLUMN school_grade INTEGER NOT NULL DEFAULT -1"); err != nil {
				return err
			}
		}
		if !columns["semester"] {
			if _, err = s.db.Exec("ALTER TABLE " + table + " ADD COLUMN semester TEXT NOT NULL DEFAULT 'all'"); err != nil {
				return err
			}
		}
	}
	settings, err := s.GetAllSettings()
	if err != nil {
		return err
	}
	p := curriculum.ResolveProfile(settings["grade_level"], settings["grade_label"], settings["school_grade"], settings["semester"])
	return s.SetSettings(map[string]string{"school_grade": strconv.Itoa(p.SchoolGrade), "semester": p.Semester, "grade_level": p.LegacyLevel(), "grade_label": p.Label()})
}

func normalizeStoredProfile(phase string, year int, semester string) (int, string) {
	if year < 0 || year > 9 || (year == 0 && phase != "preschool") {
		return -1, "all"
	}
	if semester == "" {
		semester = "all"
	}
	return year, semester
}
func termMatches(resource, requested string) bool {
	return resource == "all" || requested == "all" || resource == requested
}
func (s *Store) ListWordListsForProfile(subject string, p curriculum.Profile) ([]WordList, error) {
	all, err := s.ListWordLists(subject, p.LegacyLevel())
	if err != nil {
		return nil, err
	}
	out := make([]WordList, 0)
	for _, item := range all {
		if item.IsActive && item.SchoolGrade == p.SchoolGrade && termMatches(item.Semester, p.Semester) {
			out = append(out, item)
		}
	}
	return out, nil
}
func (s *Store) ListPoemsForProfile(p curriculum.Profile) ([]Poem, error) {
	all, err := s.ListPoems(p.LegacyLevel())
	if err != nil {
		return nil, err
	}
	out := make([]Poem, 0)
	for _, item := range all {
		if item.SchoolGrade == p.SchoolGrade && termMatches(item.Semester, p.Semester) {
			out = append(out, item)
		}
	}
	return out, nil
}
func (s *Store) ListUnreviewedMistakesForProfile(p curriculum.Profile, limit int) ([]Mistake, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id,subject,grade_level,question,user_answer,correct_answer,ai_hint,reviewed,created_at,school_grade,semester FROM mistakes WHERE reviewed=0 AND (school_grade=? OR (school_grade=-1 AND grade_level=?)) AND (semester='all' OR semester=? OR ?='all') ORDER BY id DESC LIMIT ?`, p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester, limit)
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
func (s *Store) CountUnreviewedMistakesForProfile(p curriculum.Profile) int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM mistakes WHERE reviewed=0 AND (school_grade=? OR (school_grade=-1 AND grade_level=?)) AND (semester='all' OR semester=? OR ?='all')`, p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester).Scan(&n)
	return n
}
func ValidateResourceProfile(year int, semester string) error {
	if year == -1 {
		if semester == "all" || semester == "" {
			return nil
		}
		return fmt.Errorf("未细分年级的资源请选择全年基础")
	}
	_, err := curriculum.NewProfile(year, semester)
	return err
}

func (s *Store) ResolveMistakeForProfile(id int64, p curriculum.Profile) (bool, error) {
	result, err := s.db.Exec(`UPDATE mistakes SET reviewed=1,next_review_at='',review_todo_id=0,review_paused=0 WHERE id=? AND reviewed=0 AND (school_grade=? OR (school_grade=-1 AND grade_level=?)) AND (semester='all' OR semester=? OR ?='all')`, id, p.SchoolGrade, p.LegacyLevel(), p.Semester, p.Semester)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}
