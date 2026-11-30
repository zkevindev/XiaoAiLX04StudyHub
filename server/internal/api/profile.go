package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func validLegacyLevel(value string) bool {
	return value == "preschool" || value == "primary_low" || value == "primary_high" || value == "junior"
}
func (s *Server) currentProfile() curriculum.Profile {
	return curriculum.ResolveProfile(s.store.GetSetting("grade_level"), s.store.GetSetting("grade_label"), s.store.GetSetting("school_grade"), s.store.GetSetting("semester"))
}

// requestProfile uses the saved exact year for old clients in the same phase.
// An explicit different legacy phase retains its historical default year.
func (s *Server) requestProfile(phase, year, semester string) (curriculum.Profile, error) {
	phase = strings.TrimSpace(phase)
	year = strings.TrimSpace(year)
	semester = strings.TrimSpace(semester)
	if phase != "" && !validLegacyLevel(phase) {
		return curriculum.Profile{}, fmt.Errorf("请选择有效的年级")
	}
	base := s.currentProfile()
	if phase != "" && phase != base.LegacyLevel() {
		base = curriculum.ResolveProfile(phase, "", "", base.Semester)
	}
	if year != "" {
		n, err := strconv.Atoi(year)
		if err != nil {
			return curriculum.Profile{}, fmt.Errorf("school_grade 必须是0到9的整数")
		}
		base.SchoolGrade = n
	}
	if semester != "" {
		base.Semester = semester
	}
	p, err := curriculum.NewProfile(base.SchoolGrade, base.Semester)
	if err != nil {
		return p, err
	}
	if phase != "" && phase != p.LegacyLevel() {
		return p, fmt.Errorf("年级与学段不一致")
	}
	return p, nil
}
func (s *Server) queryProfile(r *http.Request) (curriculum.Profile, error) {
	q := r.URL.Query()
	phase := q.Get("grade_level")
	if phase == "" {
		phase = q.Get("grade")
	}
	if q.Has("school_grade") && strings.TrimSpace(q.Get("school_grade")) == "" {
		return curriculum.Profile{}, fmt.Errorf("school_grade 不能为空")
	}
	if q.Has("semester") && strings.TrimSpace(q.Get("semester")) == "" {
		return curriculum.Profile{}, fmt.Errorf("semester 不能为空")
	}
	return s.requestProfile(phase, q.Get("school_grade"), q.Get("semester"))
}
func profileFields(p curriculum.Profile) map[string]any {
	return map[string]any{"school_grade": p.SchoolGrade, "semester": p.Semester, "grade_level": p.LegacyLevel(), "grade_label": p.Label()}
}
func (s *Server) canonicalSettings(body map[string]string) error {
	old := s.currentProfile()
	phase, phaseSet := body["grade_level"]
	label, labelSet := body["grade_label"]
	year, yearSet := body["school_grade"]
	term, termSet := body["semester"]
	if !phaseSet && !labelSet && !yearSet && !termSet {
		return nil
	}
	if phaseSet && !validLegacyLevel(phase) {
		return fmt.Errorf("请选择有效的学段")
	}
	if !termSet {
		term = old.Semester
	}
	n := old.SchoolGrade
	if yearSet {
		v, err := strconv.Atoi(year)
		if err != nil {
			return fmt.Errorf("school_grade 必须是0到9的整数")
		}
		n = v
	} else if labelSet {
		p := curriculum.ResolveProfile(phase, label, "", term)
		if label != p.Label() && label != "小学"+p.Label() && label != "七年级" && label != "八年级" && label != "九年级" && label != strconv.Itoa(p.SchoolGrade) && !(p.SchoolGrade == 0 && (strings.Contains(label, "学前") || strings.Contains(label, "幼儿"))) {
			return fmt.Errorf("请选择有效的年级名称")
		}
		n = p.SchoolGrade
	} else if phaseSet && phase != old.LegacyLevel() {
		n = curriculum.ResolveProfile(phase, "", "", term).SchoolGrade
	}
	p, err := curriculum.NewProfile(n, term)
	if err != nil {
		return err
	}
	if phaseSet && phase != p.LegacyLevel() {
		return fmt.Errorf("school_grade 与 grade_level 不一致")
	}
	body["school_grade"] = strconv.Itoa(n)
	body["semester"] = p.Semester
	body["grade_level"] = p.LegacyLevel()
	body["grade_label"] = p.Label()
	return nil
}
func resourceProfile(phase string, year *int, term string, defaultPhase string) (string, int, string, error) {
	if phase == "" {
		phase = defaultPhase
	}
	if !validLegacyLevel(phase) {
		return "", 0, "", fmt.Errorf("请选择有效的学段")
	}
	n := -1
	if year != nil {
		n = *year
	}
	if term == "" {
		term = "all"
	}
	if err := store.ValidateResourceProfile(n, term); err != nil {
		return "", 0, "", err
	}
	if n >= 0 {
		p, _ := curriculum.NewProfile(n, term)
		phase = p.LegacyLevel()
	}
	return phase, n, term, nil
}
func (s *Server) handleChineseCurriculum(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	module := r.URL.Query().Get("module")
	if module == "" {
		module = "characters"
	}
	if module != "pinyin" && module != "characters" && module != "words" && module != "reading" {
		writeError(w, 400, "请选择拼音、识字、词语或阅读模块")
		return
	}
	out := profileFields(p)
	out["profile"] = p
	out["module"] = module
	out["items"] = curriculum.ChineseItems(p, module)
	out["coverage"] = "foundation"
	out["notice"] = curriculum.ContentNotice
	out["not_textbook_aligned"] = true
	writeJSON(w, 200, out)
}
func (s *Server) serveSubjectWordList(w http.ResponseWriter, r *http.Request, subject string) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if raw := r.URL.Query().Get("list_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, 404, "未找到指定词表")
			return
		}
		wl, err := s.store.GetWordList(id)
		if err != nil {
			writeError(w, 404, "未找到指定词表")
			return
		}
		if wl.Subject != subject {
			writeError(w, 400, "词表学科不匹配")
			return
		}
		if !wl.IsActive {
			writeError(w, 409, "该词表已停用")
			return
		}
		if wl.SchoolGrade >= 0 && (wl.SchoolGrade != p.SchoolGrade || (wl.Semester != "all" && p.Semester != "all" && wl.Semester != p.Semester)) {
			writeError(w, 409, "该词表不属于当前年级或学期")
			return
		}
		writeJSON(w, 200, wl)
		return
	}
	lists, err := s.store.ListWordListsForProfile(subject, p)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if len(lists) > 0 {
		writeJSON(w, 200, lists[0])
		return
	}
	items := curriculum.ChineseDefaultWords(p)
	if subject == "english" {
		items = curriculum.EnglishDefaultWords(p)
	}
	raw, _ := json.Marshal(items)
	out := profileFields(p)
	out["title"] = p.Label() + "基础词语"
	out["subject"] = subject
	out["items"] = json.RawMessage(raw)
	out["source"] = "builtin"
	out["coverage"] = "foundation"
	out["notice"] = curriculum.ContentNotice
	out["not_textbook_aligned"] = true
	out["legacy_unclassified"] = false
	out["is_active"] = true
	writeJSON(w, 200, out)
}
