package curriculum

import (
	"fmt"
	"strconv"
	"strings"
)

// Profile is the actual school year and semester. LegacyLevel is retained for
// old clients and broad visual themes, never as a substitute for school year.
type Profile struct {
	SchoolGrade int    `json:"school_grade"`
	Semester    string `json:"semester"`
}

func NewProfile(schoolGrade int, semester string) (Profile, error) {
	if schoolGrade < 0 || schoolGrade > 9 {
		return Profile{}, fmt.Errorf("请选择学龄前或小学一年级至初三")
	}
	if semester != "first" && semester != "second" && semester != "all" {
		return Profile{}, fmt.Errorf("请选择上学期、下学期或全年基础")
	}
	return Profile{SchoolGrade: schoolGrade, Semester: semester}, nil
}

func ResolveProfile(gradeLevel, gradeLabel, schoolGrade, semester string) Profile {
	year, err := strconv.Atoi(strings.TrimSpace(schoolGrade))
	if err != nil || year < 0 || year > 9 {
		var ok bool
		year, ok = yearFromLabel(gradeLabel)
		if !ok {
			switch strings.TrimSpace(gradeLevel) {
			case "preschool":
				year = 0
			case "primary_high":
				year = 4
			case "junior":
				year = 7
			default:
				year = 1
			}
		}
	}
	if semester != "first" && semester != "second" && semester != "all" {
		semester = "first"
	}
	return Profile{SchoolGrade: year, Semester: semester}
}

func (p Profile) LegacyLevel() string {
	switch {
	case p.SchoolGrade == 0:
		return "preschool"
	case p.SchoolGrade <= 3:
		return "primary_low"
	case p.SchoolGrade <= 6:
		return "primary_high"
	default:
		return "junior"
	}
}
func (p Profile) Label() string {
	labels := []string{"学龄前", "一年级", "二年级", "三年级", "四年级", "五年级", "六年级", "初一", "初二", "初三"}
	if p.SchoolGrade < 0 || p.SchoolGrade > 9 {
		return "一年级"
	}
	return labels[p.SchoolGrade]
}
func (p Profile) Key() string { return fmt.Sprintf("grade_%d_%s", p.SchoolGrade, p.Semester) }
func (p Profile) SemesterLabel() string {
	switch p.Semester {
	case "second":
		return "下学期"
	case "all":
		return "全年基础"
	default:
		return "上学期"
	}
}
func (p Profile) Description() string { return p.Label() + " · " + p.SemesterLabel() }

func yearFromLabel(label string) (int, bool) {
	label = strings.TrimSpace(label)
	if len(label) == 1 && label[0] >= '0' && label[0] <= '9' {
		return int(label[0] - '0'), true
	}
	if strings.Contains(label, "学前") || strings.Contains(label, "学龄前") || strings.Contains(label, "幼儿") {
		return 0, true
	}
	for word, n := range map[string]int{"初一": 7, "初二": 8, "初三": 9, "七年级": 7, "八年级": 8, "九年级": 9, "7年级": 7, "8年级": 8, "9年级": 9} {
		if strings.Contains(label, word) {
			return n, true
		}
	}
	for n, word := range []string{"一", "二", "三", "四", "五", "六"} {
		if strings.Contains(label, word+"年级") || strings.Contains(label, strconv.Itoa(n+1)+"年级") {
			return n + 1, true
		}
	}
	return 0, false
}
