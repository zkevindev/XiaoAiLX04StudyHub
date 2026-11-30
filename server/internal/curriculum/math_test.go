package curriculum

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestGenerateMathQuizDifficulties(t *testing.T) {
	grades := []string{"preschool", "primary_low", "primary_high", "junior"}
	diffs := []string{"easy", "standard", "hard"}
	for _, g := range grades {
		for _, d := range diffs {
			qs := GenerateMathQuizWithDifficulty(g, 10, d)
			if len(qs) != 10 {
				t.Fatalf("%s/%s: expected 10 questions, got %d", g, d, len(qs))
			}
			for _, q := range qs {
				if strings.TrimSpace(q.Expression) == "" {
					t.Fatalf("%s/%s: empty expression", g, d)
				}
				if len(q.Options) != 3 {
					t.Fatalf("%s/%s: expected 3 options, got %v", g, d, q.Options)
				}
				seen := map[string]bool{}
				found := false
				for _, opt := range q.Options {
					if seen[opt] {
						t.Fatalf("%s/%s: duplicate option %q in %v", g, d, opt, q.Options)
					}
					seen[opt] = true
					if opt == q.Answer {
						found = true
					}
					if g != "junior" {
						v, err := strconv.Atoi(opt)
						if err != nil || v < 0 {
							t.Fatalf("%s/%s: non-junior negative/invalid option %q for %q", g, d, opt, q.Expression)
						}
					}
				}
				if !found {
					t.Fatalf("%s/%s: answer %q missing from options %v", g, d, q.Answer, q.Options)
				}
			}
		}
	}
}

func TestBuildMathQuestionsValidationAndResilience(t *testing.T) {
	specs := []MathQuestionSpec{
		{Kind: "add", A: 12, B: 8, Hint: "先凑十再加"},
		{Kind: "sub", A: 20, B: 7, Hint: "退位减法"},
		{Kind: "div", A: 24, B: 6, X: 0, Hint: "想六的乘法口诀"},
		{Kind: "mul", A: 4, B: 5, Hint: "四五二十"},
	}
	qs, err := BuildMathQuestions(specs, "primary_low", "standard")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(qs) != 4 {
		t.Fatalf("expected 4 questions, got %d", len(qs))
	}
	if qs[2].Expression != "24 ÷ 6 = ?" || qs[2].Answer != "4" {
		t.Fatalf("expected div fallback to recover x=4, got %+v", qs[2])
	}

	// Strict builder rejects negative subtraction
	if _, err := BuildMathQuestions([]MathQuestionSpec{{Kind: "sub", A: 3, B: 9}}, "primary_low", "easy"); err == nil {
		t.Fatal("expected error for negative subtraction")
	}

	// Resilient builder drops 1 duplicate/invalid and tops up when majority are valid
	mixed := []MathQuestionSpec{
		{Kind: "add", A: 2, B: 3, Hint: "数一数"},
		{Kind: "add", A: 2, B: 3, Hint: "重复"},
		{Kind: "sub", A: 5, B: 2, Hint: "倒数"},
		{Kind: "add", A: 1, B: 4, Hint: "凑五"},
	}
	resilient, err := BuildMathQuestionsForCount(mixed, "preschool", "easy", 4)
	if err != nil || len(resilient) != 4 {
		t.Fatalf("expected resilient top-up to 4, got len=%d err=%v", len(resilient), err)
	}

	// Fails when fewer than half are valid
	bad := []MathQuestionSpec{
		{Kind: "sub", A: 1, B: 5},
		{Kind: "div", B: 0, X: 2},
		{Kind: "add_mul", A: 1, B: 2, C: 3},
	}
	if _, err := BuildMathQuestionsForCount(bad, "preschool", "easy", 3); err == nil {
		t.Fatal("expected error when no specs are valid")
	}

	// Junior preserves custom AI hint
	eqs, err := BuildMathQuestions([]MathQuestionSpec{{Kind: "equation", A: 2, B: 4, X: 3, Hint: "先把4移到右边"}}, "junior", "easy")
	if err != nil || len(eqs) != 1 || eqs[0].Hint != "先把4移到右边" {
		t.Fatalf("expected custom equation hint preserved, got %+v err=%v", eqs, err)
	}
}

func TestDifficultyBoundsAndUniqueThirtyQuestions(t *testing.T) {
	for _, grade := range []string{"preschool", "primary_low", "primary_high", "junior"} {
		for _, difficulty := range []string{"easy", "standard", "hard"} {
			for round := 0; round < 10; round++ {
				qs := GenerateMathQuizWithDifficulty(grade, 30, difficulty)
				seen := map[string]bool{}
				for _, q := range qs {
					if seen[q.Expression] {
						t.Fatalf("duplicate %s/%s: %s", grade, difficulty, q.Expression)
					}
					seen[q.Expression] = true
					answer, err := strconv.Atoi(q.Answer)
					if err != nil {
						t.Fatal(err)
					}
					if grade == "preschool" {
						limit := 10
						if difficulty == "easy" {
							limit = 5
						} else if difficulty == "hard" {
							limit = 20
						}
						if answer < 0 || answer > limit {
							t.Fatalf("%s outside %d: %+v", difficulty, limit, q)
						}
					}
					if !mathAnswerMatches(q.Expression, answer) {
						t.Fatalf("incorrect answer: %+v", q)
					}
				}
			}
		}
	}
}

func mathAnswerMatches(expression string, answer int) bool {
	var a, b, c, r int
	var sign string
	if strings.HasPrefix(expression, "解方程:") {
		if _, err := fmt.Sscanf(expression, "解方程: %dx %s %d = %d", &a, &sign, &b, &r); err != nil {
			return false
		}
		if sign == "-" {
			b = -b
		}
		return a*answer+b == r
	}
	if strings.HasPrefix(expression, "(") {
		_, err := fmt.Sscanf(expression, "(%d + %d) × %d = ?", &a, &b, &c)
		return err == nil && (a+b)*c == answer
	}
	if strings.Count(expression, " = ") != 1 {
		return false
	}
	if strings.Contains(expression, " + ") && strings.Contains(expression, " - ") {
		_, err := fmt.Sscanf(expression, "%d + %d - %d = ?", &a, &b, &c)
		return err == nil && a+b-c == answer
	}
	var op string
	if _, err := fmt.Sscanf(expression, "%d %s %d = ?", &a, &op, &b); err != nil {
		return false
	}
	switch op {
	case "+":
		return a+b == answer
	case "-":
		return a-b == answer
	case "×":
		return a*b == answer
	case "÷":
		return b > 0 && a%b == 0 && a/b == answer
	}
	return false
}

func TestAISpecDifficultyBoundaries(t *testing.T) {
	bad := []struct {
		grade, difficulty string
		spec              MathQuestionSpec
	}{
		{"preschool", "easy", MathQuestionSpec{Kind: "add", A: 4, B: 4}},
		{"preschool", "standard", MathQuestionSpec{Kind: "add", A: 9, B: 9}},
		{"preschool", "hard", MathQuestionSpec{Kind: "add_sub", A: 18, B: 10, C: 15}},
		{"primary_low", "easy", MathQuestionSpec{Kind: "mul", A: 20, B: 20}},
		{"primary_low", "standard", MathQuestionSpec{Kind: "mul", A: 10, B: 100}},
		{"primary_low", "easy", MathQuestionSpec{Kind: "div", B: 0, X: 4}},
		{"primary_high", "standard", MathQuestionSpec{Kind: "mul", A: 99, B: 99}},
		{"primary_high", "easy", MathQuestionSpec{Kind: "add_mul", A: 1, B: 2, C: 3}},
		{"junior", "easy", MathQuestionSpec{Kind: "equation", A: 0, B: 1, X: 3}},
	}
	for _, tc := range bad {
		if _, err := BuildMathQuestions([]MathQuestionSpec{tc.spec}, tc.grade, tc.difficulty); err == nil {
			t.Fatalf("accepted out-of-level AI spec: %+v", tc)
		}
	}
	qs, n, err := BuildMathQuestionsForCountDetailed([]MathQuestionSpec{{Kind: "add", A: 1, B: 2}, {Kind: "sub", A: 5, B: 3}, {Kind: "mul", A: 3, B: 2}}, "primary_low", "easy", 4)
	if err != nil || len(qs) != 4 || n != 3 {
		t.Fatalf("repair provenance: %d %d %v", len(qs), n, err)
	}
	if _, _, err := BuildMathQuestionsForCountDetailed([]MathQuestionSpec{{Kind: "add", A: 1, B: 2}}, "primary_low", "easy", 10); err == nil {
		t.Fatal("must not silently replace most AI questions with regular questions")
	}
}
