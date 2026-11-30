package curriculum

import (
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestActualGradeMathQuizProperties(t *testing.T) {
	digits := regexp.MustCompile(`\d+`)
	for year := 0; year <= 9; year++ {
		for _, term := range []string{"first", "second", "all"} {
			for _, diff := range []string{"easy", "standard", "hard"} {
				p := Profile{year, term}
				qs := GenerateMathQuizForProfile(p, 30, diff)
				if len(qs) != 30 {
					t.Fatalf("%v %s got %d questions", p, diff, len(qs))
				}
				seen := map[string]bool{}
				for _, q := range qs {
					if seen[q.Expression] {
						t.Fatalf("duplicate: %v %s %s", p, diff, q.Expression)
					}
					seen[q.Expression] = true
					options := map[string]bool{}
					for _, v := range q.Options {
						options[v] = true
					}
					if len(q.Options) != 3 || len(options) != 3 || !options[q.Answer] {
						t.Fatalf("bad answer choices: %+v", q)
					}
					if year <= 1 {
						limit := 10
						if year == 0 && diff == "easy" {
							limit = 5
						}
						if year == 1 {
							limit = 20
							if term == "first" && diff == "easy" {
								limit = 10
							}
							if term != "first" && diff != "easy" {
								limit = 100
							}
						}
						if strings.ContainsAny(q.Expression, "×÷x^/²") {
							t.Fatalf("early arithmetic crossed year: %v %s", p, q.Expression)
						}
						for _, word := range append(digits.FindAllString(q.Expression, -1), q.Answer) {
							v, e := strconv.Atoi(word)
							if e != nil || v < 0 || v > limit {
								t.Fatalf("early arithmetic out of range: %v %s %+v", p, diff, q)
							}
						}
					}
					if year == 2 && term == "first" && strings.Contains(q.Expression, "÷") {
						t.Fatalf("division in 二上: %+v", q)
					}
					if year == 3 && term == "first" && strings.Contains(q.Expression, "×") {
						v := digits.FindAllString(q.Expression, -1)
						a, _ := strconv.Atoi(v[0])
						b, _ := strconv.Atoi(v[1])
						if (a > 999 || b > 9) && (b > 999 || a > 9) {
							t.Fatalf("三上 crossed multiplication: %+v", q)
						}
					}
					if year == 8 && strings.Contains(q.Expression, "解方程") {
						t.Fatalf("初二 reused equation-only bank")
					}
					if year == 9 && !strings.Contains(q.Expression, "x²") {
						t.Fatalf("初三 missing quadratic: %+v", q)
					}
				}
			}
		}
	}
}

func TestProfileMathDifficultyProgression(t *testing.T) {
	digits := regexp.MustCompile(`\d+`)
	for _, term := range []string{"first", "second", "all"} {
		for _, diff := range []string{"easy", "standard", "hard"} {
			for _, q := range GenerateMathQuizForProfile(Profile{0, term}, 30, diff) {
				words := digits.FindAllString(q.Expression, -1)
				total, _ := strconv.Atoi(words[0])
				if strings.Contains(q.Expression, "+") {
					second, _ := strconv.Atoi(words[1])
					total += second
				}
				want := map[string][2]int{"easy": {0, 5}, "standard": {6, 8}, "hard": {9, 10}}[diff]
				if total < want[0] || total > want[1] {
					t.Fatalf("preschool %s range %v: %s", diff, want, q.Expression)
				}
			}
			for i, q := range GenerateMathQuizForProfile(Profile{2, term}, 30, diff) {
				words := digits.FindAllString(q.Expression, -1)
				a, _ := strconv.Atoi(words[0])
				b, _ := strconv.Atoi(words[1])
				mixed := strings.Contains(q.Expression, "+") && strings.Contains(q.Expression, "-")
				if diff == "hard" && i%3 == 0 && !mixed {
					t.Fatalf("%s challenge question %d should be two-step: %s", term, i+1, q.Expression)
				}
				switch {
				case strings.ContainsAny(q.Expression, "×÷"):
					if strings.Contains(q.Expression, "÷") {
						a, _ = strconv.Atoi(q.Answer)
					}
					if diff == "easy" && max(a, b) > 5 || diff == "standard" && max(a, b) < 6 || diff == "hard" && min(a, b) < 6 {
						t.Fatalf("%s %s multiplication/division tier: %s", term, diff, q.Expression)
					}
				default:
					if strings.Contains(q.Expression, "+") {
						a += b
					}
					if diff == "easy" && a > 20 || diff == "standard" && a <= 20 || diff == "hard" && a < 50 {
						t.Fatalf("%s %s addition/subtraction tier: %s", term, diff, q.Expression)
					}
				}
			}
		}
	}
	for _, p := range []Profile{{1, "first"}, {1, "second"}, {3, "first"}, {4, "first"}} {
		secondOperator := '-'
		if p.SchoolGrade == 4 {
			secondOperator = '×'
		}
		for i, q := range GenerateMathQuizForProfile(p, 30, "hard") {
			if i%3 == 0 && (!strings.ContainsRune(q.Expression, '+') || !strings.ContainsRune(q.Expression, secondOperator)) {
				t.Fatalf("%v challenge question %d should be two-step: %s", p, i+1, q.Expression)
			}
		}
	}
	for _, q := range GenerateMathQuizForProfile(Profile{9, "all"}, 30, "hard") {
		if !strings.HasPrefix(q.Answer, "-") || strings.Count(q.Answer, "-") != 1 {
			t.Fatalf("challenge quadratic should mix signs: %s", q.Answer)
		}
	}
}

func TestProfileMathRejectsAdvancedOrMalformedAI(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	cases := []struct {
		p    Profile
		diff string
		s    MathQuestionSpec
	}{
		{Profile{1, "first"}, "hard", MathQuestionSpec{Kind: "mul", A: 2, B: 3}},
		{Profile{1, "second"}, "easy", MathQuestionSpec{Kind: "div", B: 2, X: 3}},
		{Profile{1, "first"}, "hard", MathQuestionSpec{Kind: "add", A: 20, B: 1}},
		{Profile{1, "second"}, "hard", MathQuestionSpec{Kind: "add", A: 100, B: 1}},
		{Profile{1, "first"}, "hard", MathQuestionSpec{Kind: "add_sub", A: 19, B: 3, C: 3}},
		{Profile{2, "first"}, "standard", MathQuestionSpec{Kind: "div", B: 3, X: 3}},
		{Profile{2, "first"}, "easy", MathQuestionSpec{Kind: "mul", A: 6, B: 3}},
		{Profile{2, "first"}, "easy", MathQuestionSpec{Kind: "add", A: 17, B: 5}},
		{Profile{2, "second"}, "easy", MathQuestionSpec{Kind: "div", B: 3, X: 6}},
		{Profile{2, "second"}, "hard", MathQuestionSpec{Kind: "mul", A: 12, B: 3}},
		{Profile{3, "first"}, "hard", MathQuestionSpec{Kind: "mul", A: 22, B: 22}},
		{Profile{4, "first"}, "standard", MathQuestionSpec{Kind: "decimal_add", A: 12, B: 13}},
		{Profile{5, "first"}, "standard", MathQuestionSpec{Kind: "fraction_add", A: 1, B: 2, C: 3}},
		{Profile{5, "second"}, "standard", MathQuestionSpec{Kind: "decimal_div", A: 12, B: 0}},
		{Profile{6, "first"}, "standard", MathQuestionSpec{Kind: "fraction_div", A: 1, B: 2, C: 0, X: 3}},
		{Profile{7, "first"}, "standard", MathQuestionSpec{Kind: "quadratic", A: 2, B: 3}},
		{Profile{8, "first"}, "standard", MathQuestionSpec{Kind: "equation", A: 2, B: 3, X: 5}},
		{Profile{9, "first"}, "standard", MathQuestionSpec{Kind: "quadratic", A: 3, B: 3}},
		{Profile{9, "first"}, "standard", MathQuestionSpec{Kind: "quadratic", A: -3, B: 3}},
		{Profile{1, "first"}, "standard", MathQuestionSpec{Kind: "add", A: int(^uint(0) >> 1), B: 1}},
	}
	for _, c := range cases {
		if _, e := mathQuestionForProfile(r, c.s, c.p, c.diff); e == nil {
			t.Fatalf("accepted %v %s %+v", c.p, c.diff, c.s)
		}
	}
}

func TestProfileMathComputesExactAnswers(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	cases := []struct {
		p    Profile
		diff string
		s    MathQuestionSpec
		want string
	}{
		{Profile{1, "first"}, "standard", MathQuestionSpec{Kind: "add", A: 8, B: 9, Hint: "错误答案=99"}, "17"},
		{Profile{1, "second"}, "hard", MathQuestionSpec{Kind: "add_sub", A: 72, B: 28, C: 15}, "85"},
		{Profile{2, "second"}, "standard", MathQuestionSpec{Kind: "div", A: 24, B: 6}, "4"},
		{Profile{3, "first"}, "standard", MathQuestionSpec{Kind: "mul", A: 123, B: 4}, "492"},
		{Profile{4, "second"}, "standard", MathQuestionSpec{Kind: "decimal_add", A: 12, B: 23}, "3.5"},
		{Profile{5, "first"}, "standard", MathQuestionSpec{Kind: "decimal_mul", A: 12, B: 13}, "1.56"},
		{Profile{5, "first"}, "standard", MathQuestionSpec{Kind: "decimal_div", A: 18, B: 3}, "0.6"},
		{Profile{5, "second"}, "standard", MathQuestionSpec{Kind: "fraction_add", A: 1, B: 3, C: 6}, "2/3"},
		{Profile{6, "first"}, "standard", MathQuestionSpec{Kind: "fraction_mul", A: 2, B: 3, C: 3, X: 4}, "1/2"},
		{Profile{6, "first"}, "standard", MathQuestionSpec{Kind: "fraction_div", A: 2, B: 3, C: 3, X: 4}, "8/9"},
		{Profile{6, "first"}, "standard", MathQuestionSpec{Kind: "percent_of", A: 150, B: 25}, "37.5"},
		{Profile{6, "second"}, "standard", MathQuestionSpec{Kind: "ratio_missing", A: 2, B: 3, C: 4}, "8"},
		{Profile{7, "first"}, "standard", MathQuestionSpec{Kind: "mul", A: -3, B: 4}, "-12"},
		{Profile{7, "first"}, "standard", MathQuestionSpec{Kind: "equation", A: 2, B: 3, X: -4}, "-4"},
		{Profile{8, "first"}, "standard", MathQuestionSpec{Kind: "linear_eval", A: 3, B: 2, X: -4}, "-10"},
		{Profile{8, "second"}, "standard", MathQuestionSpec{Kind: "power_product", A: 3, B: 4}, "7"},
		{Profile{9, "first"}, "standard", MathQuestionSpec{Kind: "quadratic", A: 5, B: 3}, "3 或 5"},
	}
	for _, c := range cases {
		q, e := mathQuestionForProfile(r, c.s, c.p, c.diff)
		if e != nil || q.Answer != c.want {
			t.Fatalf("%+v: %+v %v want %s", c.s, q, e, c.want)
		}
		if strings.Contains(q.Hint, "99") {
			t.Fatalf("used untrusted model hint")
		}
	}
}

func TestProfileMathAIFillProvenanceAndNoCrossYear(t *testing.T) {
	specs := []MathQuestionSpec{{Kind: "add", A: 1, B: 1}, {Kind: "sub", A: 5, B: 1}, {Kind: "add", A: 3, B: 4}, {Kind: "mul", A: 2, B: 3}, {Kind: "add", A: 1, B: 1}}
	qs, ai, e := BuildMathQuestionsForProfile(specs, Profile{1, "first"}, "standard", 4)
	if e != nil || ai != 3 || len(qs) != 4 {
		t.Fatalf("valid AI count/fill: %d %d %v", len(qs), ai, e)
	}
	for _, q := range qs {
		if strings.ContainsAny(q.Expression, "×÷") {
			t.Fatal("unsafe cross-year fill")
		}
	}
	if _, _, e := BuildMathQuestionsForProfile(specs, Profile{1, "first"}, "standard", 10); e == nil {
		t.Fatal("accepted insufficient AI questions")
	}
	for _, count := range []int{-1, 0, 31} {
		if _, _, e := BuildMathQuestionsForProfile(specs, Profile{1, "first"}, "standard", count); e == nil {
			t.Fatal("accepted invalid count")
		}
	}
}
