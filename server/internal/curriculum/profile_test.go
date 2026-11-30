package curriculum

import "testing"

func TestResolveLegacyProfile(t *testing.T) {
	for _, tc := range []struct {
		phase, label string
		year         int
	}{{"primary_low", "小学一年级", 1}, {"primary_low", "三年级", 3}, {"primary_high", "五年级", 5}, {"junior", "初二", 8}, {"junior", "九年级", 9}, {"preschool", "学龄前", 0}, {"primary_high", "旧自定义标题", 4}, {"junior", "", 7}, {"primary_low", "", 1}, {"primary_low", "5", 5}, {"primary_low", "学前启蒙", 0}, {"junior", "0", 0}} {
		p := ResolveProfile(tc.phase, tc.label, "", "")
		if p.SchoolGrade != tc.year || p.Semester != "first" {
			t.Fatalf("%+v -> %+v", tc, p)
		}
	}
	p := ResolveProfile("primary_low", "一年级", "6", "second")
	if p.SchoolGrade != 6 || p.LegacyLevel() != "primary_high" || p.Label() != "六年级" {
		t.Fatalf("explicit year must control labels %+v", p)
	}
}
func TestNewProfileStrictAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for grade := 0; grade <= 9; grade++ {
		for _, term := range []string{"first", "second", "all"} {
			p, err := NewProfile(grade, term)
			if err != nil || p.Label() == "" || seen[p.Key()] {
				t.Fatalf("profile %+v %v", p, err)
			}
			seen[p.Key()] = true
		}
	}
	for _, grade := range []int{-1, 10} {
		if _, err := NewProfile(grade, "first"); err == nil {
			t.Fatal("accepted invalid year")
		}
	}
	for _, term := range []string{"", "winter", "First"} {
		if _, err := NewProfile(1, term); err == nil {
			t.Fatal("accepted invalid semester")
		}
	}
}
