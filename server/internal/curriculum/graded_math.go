package curriculum

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The practice policy is deliberately a small, explicit foundation set, not a
// claim of textbook or chapter coverage. Difficulty never changes school year.
type mathYearPolicy struct {
	limit, factorA, factorB, divisor, quotient, decimalMax, denominator, rootMax int
	kinds                                                                        []string
}

func profileMathPolicy(p Profile, difficulty string) mathYearPolicy {
	easy, hard, first := difficulty == "easy", difficulty == "hard", p.Semester == "first"
	z := mathYearPolicy{limit: 20, factorA: 9, factorB: 9, divisor: 9, quotient: 9, decimalMax: 999, denominator: 12, rootMax: 12}
	switch p.SchoolGrade {
	case 0:
		z.limit = 8
		switch difficulty {
		case "easy":
			z.limit = 5
		case "hard":
			z.limit = 10
		}
		z.kinds = []string{"add", "sub"}
	case 1:
		if first {
			z.limit = 20
			if easy {
				z.limit = 10
			}
		} else {
			z.limit = 100
			if easy {
				z.limit = 20
			}
		}
		z.kinds = []string{"add", "sub"}
		if hard {
			z.kinds = append(z.kinds, "add_sub")
		}
	case 2:
		z.limit = 100
		if easy {
			z.limit = 20
			z.factorA, z.factorB, z.divisor, z.quotient = 5, 5, 5, 5
		}
		z.kinds = []string{"mul", "add", "sub"}
		if !first {
			z.kinds = append(z.kinds, "div")
		}
		if hard {
			z.kinds = append(z.kinds, "add_sub")
		}
	case 3:
		z.limit = 1000
		z.factorA = 999
		z.factorB = 9
		if easy {
			z.limit = 100
			z.factorA = 99
		}
		if hard {
			z.limit = 10000
		}
		if !first {
			z.factorA = 99
			z.factorB = 99
			z.quotient = 99
			if easy {
				z.factorB = 9
			}
		}
		z.kinds = []string{"mul", "add", "sub", "div", "add_sub"}
	case 4:
		z.limit = 100000
		z.factorA = 999
		z.factorB = 99
		z.divisor = 99
		z.quotient = 99
		if easy {
			z.limit = 10000
			z.factorA = 99
			z.factorB = 9
			z.divisor = 9
			z.decimalMax = 199
		}
		if hard {
			z.limit = 1000000
			z.decimalMax = 9999
		}
		z.kinds = []string{"mul", "div", "add_sub", "add_mul"}
		if !first {
			z.kinds = []string{"decimal_add", "decimal_sub", "mul", "div"}
		}
	case 5:
		z.decimalMax = 99
		z.denominator = 9
		if easy {
			z.decimalMax = 50
			z.denominator = 6
		}
		if hard {
			z.decimalMax = 199
			z.denominator = 12
		}
		z.kinds = []string{"decimal_mul", "decimal_div", "decimal_add", "decimal_sub"}
		if !first {
			z.kinds = []string{"fraction_add", "fraction_sub", "decimal_mul", "decimal_div"}
		}
	case 6:
		z.denominator = 9
		if easy {
			z.denominator = 6
		}
		if hard {
			z.denominator = 12
		}
		z.kinds = []string{"fraction_mul", "fraction_div", "percent_of"}
		if !first {
			z.kinds = append(z.kinds, "ratio_missing")
		}
	case 7:
		z.limit = 50
		if easy {
			z.limit = 20
		}
		if hard {
			z.limit = 100
		}
		z.kinds = []string{"add", "sub", "mul", "div", "equation"}
	case 8:
		z.kinds = []string{"linear_eval", "power_product"}
	case 9:
		if easy {
			z.rootMax = 9
		}
		if hard {
			z.rootMax = 20
		}
		z.kinds = []string{"quadratic"}
	}
	return z
}

func challengeMathKind(p Profile, difficulty string) string {
	if difficulty == "hard" {
		switch {
		case p.SchoolGrade >= 1 && p.SchoolGrade <= 3:
			return "add_sub"
		case p.SchoolGrade == 4 && p.Semester == "first":
			return "add_mul"
		}
	}
	return ""
}

func GenerateMathQuizForProfile(p Profile, count int, difficulty string) []MathQuestion {
	if count < 1 || count > 30 {
		count = 10
	}
	if _, err := NewProfile(p.SchoolGrade, p.Semester); err != nil {
		p = Profile{1, "first"}
	}
	difficulty = NormalizeMathDifficulty(difficulty)
	z := profileMathPolicy(p, difficulty)
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	out := make([]MathQuestion, 0, count)
	seen := map[string]bool{}
	challenge := challengeMathKind(p, difficulty)
	add := func(s MathQuestionSpec) {
		q, e := mathQuestionForProfile(r, s, p, difficulty)
		if e == nil && !seen[q.Expression] && len(out) < count {
			seen[q.Expression] = true
			out = append(out, q)
		}
	}
	for tries := 0; len(out) < count && tries < 2000+count*50; tries++ {
		kind := z.kinds[r.Intn(len(z.kinds))]
		if challenge != "" && len(out)%3 == 0 {
			kind = challenge
		} else if tries == 0 {
			kind = z.kinds[0]
		}
		add(randomProfileSpec(r, p, z, kind, difficulty))
	}
	// Enumerate the small preschool pools if random sampling stalls.
	if p.SchoolGrade == 0 {
		floor := arithmeticFloor(p, z, difficulty)
		for total := floor; total <= z.limit && len(out) < count; total++ {
			for b := 0; b <= total && len(out) < count; b++ {
				if floor > 0 && b == 0 {
					continue
				}
				if floor == 0 || b < total {
					add(MathQuestionSpec{Kind: "add", A: total - b, B: b})
				}
				add(MathQuestionSpec{Kind: "sub", A: total, B: b})
			}
		}
	}
	return out
}

// AI specs are untrusted: validate against the exact year/term, compute all
// answers locally and disclose how many surviving questions came from AI.
func BuildMathQuestionsForProfile(specs []MathQuestionSpec, p Profile, difficulty string, count int) ([]MathQuestion, int, error) {
	if _, err := NewProfile(p.SchoolGrade, p.Semester); err != nil {
		return nil, 0, err
	}
	if count < 1 || count > 30 {
		return nil, 0, fmt.Errorf("AI 题目数量无效")
	}
	difficulty = NormalizeMathDifficulty(difficulty)
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	out := make([]MathQuestion, 0, count)
	seen := map[string]bool{}
	for i, s := range specs {
		if i >= 60 || len(out) == count {
			break
		}
		q, e := mathQuestionForProfile(r, s, p, difficulty)
		if e == nil && !seen[q.Expression] {
			seen[q.Expression] = true
			out = append(out, q)
		}
	}
	fill := 2
	if count < 6 {
		fill = 1
	}
	if len(out) < max(1, count-fill) {
		return nil, 0, fmt.Errorf("AI 符合当前年级学期的有效题目不足")
	}
	aiCount := len(out)
	for _, q := range GenerateMathQuizForProfile(p, 30, difficulty) {
		if len(out) == count {
			break
		}
		if !seen[q.Expression] {
			seen[q.Expression] = true
			out = append(out, q)
		}
	}
	if len(out) != count {
		return nil, 0, fmt.Errorf("当前范围无法补足不同题目")
	}
	return out, aiCount, nil
}

func arithmeticFloor(p Profile, z mathYearPolicy, difficulty string) int {
	if difficulty == "easy" {
		return 0
	}
	hard := difficulty == "hard"
	switch p.SchoolGrade {
	case 0:
		if hard {
			return 9
		}
		return 6
	case 1:
		if hard {
			return z.limit * 3 / 4
		}
		if p.Semester == "first" {
			return 11
		}
		return 21
	case 2:
		if hard {
			return 50
		}
		return 21
	}
	return 0
}

func randomProfileSpec(r *rand.Rand, p Profile, z mathYearPolicy, k, difficulty string) MathQuestionSpec {
	s := MathQuestionSpec{Kind: k}
	easy, hard := difficulty == "easy", difficulty == "hard"
	denominatorFloor := 4
	if easy {
		denominatorFloor = 2
	}
	if hard {
		denominatorFloor = 7
	}
	switch k {
	case "add", "sub", "add_sub":
		if p.SchoolGrade == 7 {
			s.A = intn(r, -z.limit, z.limit)
			s.B = intn(r, -z.limit, z.limit)
			break
		}
		floor := arithmeticFloor(p, z, difficulty)
		if k == "add_sub" {
			floor = max(2, floor)
			if hard {
				floor = max(floor, z.limit/2)
			}
			total := intn(r, floor, z.limit)
			s.B = intn(r, 1, total-1)
			s.A, s.C = total-s.B, intn(r, 1, total)
			break
		}
		total := intn(r, floor, z.limit)
		if k == "sub" {
			s.A = total
			s.B = intn(r, min(1, floor), total)
		} else {
			minOperand := min(1, floor)
			s.B = intn(r, minOperand, total-minOperand)
			s.A = total - s.B
		}
	case "mul":
		s.A = intn(r, 1, z.factorA)
		s.B = intn(r, 1, z.factorB)
		if p.SchoolGrade == 2 && !easy {
			s.A, s.B = secondGradeFacts(r, hard)
		}
		if p.SchoolGrade == 7 {
			switch difficulty {
			case "easy":
				s.A, s.B = intn(r, -5, 5), intn(r, -5, 5)
			case "hard":
				s.A, s.B = intn(r, 6, 12), intn(r, -12, -6)
			default:
				s.A, s.B = intn(r, -12, 12), intn(r, -12, 12)
			}
		}
	case "div":
		s.B = intn(r, 1, z.divisor)
		s.X = intn(r, 1, z.quotient)
		if p.SchoolGrade == 2 && !easy {
			s.B, s.X = secondGradeFacts(r, hard)
		}
		if p.SchoolGrade == 7 {
			if hard {
				s.B, s.X = intn(r, -9, -5), intn(r, -12, -6)
			} else {
				if easy {
					s.B, s.X = intn(r, 1, 5), intn(r, 1, 6)
				}
				if r.Intn(2) == 0 {
					s.B = -s.B
				}
			}
		}
	case "add_mul":
		s.A = intn(r, 1, 99)
		s.B = intn(r, 1, 100-s.A)
		s.C = intn(r, 1, 9)
	case "decimal_add", "decimal_sub":
		s.A = intn(r, 0, z.decimalMax)
		if k == "decimal_add" {
			s.B = intn(r, 0, z.decimalMax-s.A)
		} else {
			s.B = intn(r, 0, s.A)
		}
	case "decimal_mul":
		s.A = intn(r, 1, z.decimalMax)
		s.B = intn(r, 1, z.decimalMax)
	case "decimal_div":
		s.B = intn(r, 1, 9)
		s.A = s.B * intn(r, 1, max(1, z.decimalMax/s.B))
	case "fraction_add", "fraction_sub":
		s.C = intn(r, denominatorFloor, z.denominator)
		s.A = intn(r, 0, s.C)
		s.B = intn(r, 0, s.C)
		if k == "fraction_sub" && s.A < s.B {
			s.A, s.B = s.B, s.A
		}
	case "fraction_mul", "fraction_div":
		s.B = intn(r, denominatorFloor, z.denominator)
		s.X = intn(r, denominatorFloor, z.denominator)
		s.A = intn(r, 0, s.B)
		s.C = intn(r, 1, s.X)
	case "percent_of":
		switch difficulty {
		case "easy":
			s.A = intn(r, 1, 10) * 10
			s.B = []int{10, 20, 25, 50, 100}[r.Intn(5)]
		case "hard":
			s.A = intn(r, 21, 100) * 5
			s.B = []int{5, 15, 35, 65, 75}[r.Intn(5)]
		default:
			s.A = intn(r, 1, 100) * 5
			s.B = []int{5, 10, 20, 25, 50, 75, 100}[r.Intn(7)]
		}
	case "ratio_missing":
		s.A = intn(r, 1, 12)
		s.B = intn(r, 1, 12)
		s.C = intn(r, 2, 10)
		if easy {
			s.A, s.B, s.C = intn(r, 1, 5), intn(r, 1, 5), intn(r, 2, 5)
		}
		if hard {
			s.A, s.B, s.C = intn(r, 6, 12), intn(r, 6, 12), intn(r, 5, 10)
		}
	case "equation":
		s.A = intn(r, 1, 8)
		s.B = intn(r, -20, 20)
		s.X = intn(r, -12, 12)
		if easy {
			s.A, s.B, s.X = intn(r, 1, 4), intn(r, -10, 10), intn(r, -6, 6)
		}
		if hard {
			s.A, s.B, s.X = intn(r, 5, 8), intn(r, -20, -8), intn(r, -12, -6)
		}
	case "linear_eval":
		s.A = intn(r, 1, 12)
		s.B = intn(r, -20, 20)
		s.X = intn(r, -9, 9)
		if easy {
			s.A = intn(r, 1, 5)
			s.B = intn(r, 0, 10)
			s.X = intn(r, 0, 6)
		}
		if hard {
			s.A, s.B, s.X = intn(r, 6, 12), intn(r, -20, -6), intn(r, -9, -4)
		}
	case "power_product":
		lo, hi := 1, 8
		if easy {
			hi = 4
		}
		if hard {
			lo = 5
		}
		s.A, s.B = intn(r, lo, hi), intn(r, lo, hi)
	case "quadratic":
		lo := 1
		if difficulty == "standard" {
			lo = 4
		}
		s.A, s.B = intn(r, lo, z.rootMax), intn(r, lo, z.rootMax)
		if hard {
			s.A = -s.A
		}
		if s.A == s.B {
			s.B = lo + (s.A-lo+1)%(z.rootMax-lo+1)
		}
	}
	return s
}

func secondGradeFacts(r *rand.Rand, hard bool) (int, int) {
	large := intn(r, 6, 9)
	if hard {
		return large, intn(r, 6, 9)
	}
	other := intn(r, 1, 9)
	if r.Intn(2) == 0 {
		return other, large
	}
	return large, other
}

func mathQuestionForProfile(r *rand.Rand, s MathQuestionSpec, p Profile, difficulty string) (MathQuestion, error) {
	z := profileMathPolicy(p, difficulty)
	bad := func() (MathQuestion, error) {
		return MathQuestion{}, fmt.Errorf("题型或数字超出%s基础练习范围", p.Description())
	}
	allowed := false
	for _, k := range z.kinds {
		if k == s.Kind {
			allowed = true
		}
	}
	// Earlier primary integer operations remain valid review, without crossing the
	// actual year's operand bounds. Year 5+ has its own explicit foundation set.
	if p.SchoolGrade >= 3 && p.SchoolGrade <= 4 && (s.Kind == "add" || s.Kind == "sub") {
		allowed = true
	}
	if p.SchoolGrade == 5 && !(p.Semester == "first") && (s.Kind == "decimal_add" || s.Kind == "decimal_sub") {
		allowed = true
	}
	if !allowed {
		return bad()
	}
	nonneg := func(vals ...int) bool {
		for _, v := range vals {
			if v < 0 || v > 1000000 {
				return false
			}
		}
		return true
	}
	intQ := func(expr string, n int, hint string) (MathQuestion, error) {
		return buildIntQWithSign(r, expr, n, hint, p.SchoolGrade >= 7), nil
	}
	a, b := s.A, s.B
	switch s.Kind {
	case "add", "sub":
		if p.SchoolGrade == 7 {
			if !within(z.limit, a, b) {
				return bad()
			}
		} else if !nonneg(a, b) || a > z.limit || b > z.limit || (s.Kind == "add" && a+b > z.limit) || (s.Kind == "sub" && b > a) {
			return bad()
		}
		if s.Kind == "add" {
			return intQ(fmt.Sprintf("%s + %s = ?", signedOperand(a), signedOperand(b)), a+b, "把相同数位对齐后相加")
		}
		return intQ(fmt.Sprintf("%s - %s = ?", signedOperand(a), signedOperand(b)), a-b, "看清减数，按数位计算")
	case "mul":
		if p.SchoolGrade == 7 {
			if !within(12, a, b) {
				return bad()
			}
		} else if !nonneg(a, b) || !((a <= z.factorA && b <= z.factorB) || (b <= z.factorA && a <= z.factorB)) {
			return bad()
		}
		return intQ(fmt.Sprintf("%s × %s = ?", signedOperand(a), signedOperand(b)), a*b, "把乘数拆开相乘，再合并结果")
	case "div":
		if s.X == 0 && a != 0 && b != 0 && within(1000000, a, b) && a%b == 0 {
			s.X = a / b
		}
		if p.SchoolGrade == 7 {
			if b == 0 || !within(9, b) || !within(12, s.X) {
				return bad()
			}
		} else if b < 1 || b > z.divisor || s.X < 1 || s.X > z.quotient {
			return bad()
		}
		return intQ(fmt.Sprintf("%s ÷ %s = ?", signedOperand(b*s.X), signedOperand(b)), s.X, "用商乘除数来检查")
	case "add_sub":
		if !nonneg(a, b, s.C) || a+b > z.limit || s.C > a+b {
			return bad()
		}
		return intQ(fmt.Sprintf("%d + %d - %d = ?", a, b, s.C), a+b-s.C, "从左到右，先加再减")
	case "add_mul":
		if !nonneg(a, b, s.C) || a+b > 100 || s.C < 1 || s.C > 9 {
			return bad()
		}
		return intQ(fmt.Sprintf("(%d + %d) × %d = ?", a, b, s.C), (a+b)*s.C, "先算括号，再计算乘法")
	case "decimal_add", "decimal_sub", "decimal_mul", "decimal_div":
		if !nonneg(a, b) || a > z.decimalMax || b > z.decimalMax {
			return bad()
		}
		symbol, n, scale := "+", a+b, 10
		switch s.Kind {
		case "decimal_add":
			if n > z.decimalMax {
				return bad()
			}
		case "decimal_sub":
			if a < b {
				return bad()
			}
			symbol, n = "-", a-b
		case "decimal_mul":
			symbol, n, scale = "×", a*b, 100
		case "decimal_div":
			if b < 1 || b > 9 || a%b != 0 {
				return bad()
			}
			symbol, n = "÷", a/b
		}
		right := gradedFixed(b, 10)
		if s.Kind == "decimal_div" {
			right = strconv.Itoa(b)
		}
		answer := gradedFixed(n, scale)
		return gradedChoices(r, fmt.Sprintf("%s %s %s = ?", gradedFixed(a, 10), symbol, right), answer, "按小数位数计算，最后检查小数点", func(d int) string {
			if n+d < 0 {
				return ""
			}
			return gradedFixed(n+d, scale)
		}), nil
	case "fraction_add", "fraction_sub":
		if s.C < 2 || s.C > z.denominator || a < 0 || b < 0 || a > 2*s.C || b > 2*s.C {
			return bad()
		}
		symbol, n := "+", a+b
		if s.Kind == "fraction_sub" {
			if a < b {
				return bad()
			}
			symbol, n = "-", a-b
		}
		return gradedFractionQuestion(r, fmt.Sprintf("%d/%d %s %d/%d = ?", a, s.C, symbol, b, s.C), n, s.C), nil
	case "fraction_mul", "fraction_div":
		if b < 2 || b > z.denominator || s.X < 2 || s.X > z.denominator || a < 0 || a > b || s.C < 1 || s.C > s.X {
			return bad()
		}
		symbol, n, d := "×", a*s.C, b*s.X
		if s.Kind == "fraction_div" {
			symbol, n, d = "÷", a*s.X, b*s.C
		}
		return gradedFractionQuestion(r, fmt.Sprintf("%d/%d %s %d/%d = ?", a, b, symbol, s.C, s.X), n, d), nil
	case "percent_of":
		if a < 1 || a > 1000 || b < 1 || b > 100 {
			return bad()
		}
		n := a * b
		return gradedChoices(r, fmt.Sprintf("%d 的 %d%% 是多少？", a, b), gradedFixed(n, 100), "百分数先写成分母是 100 的分数", func(d int) string {
			if n+d*100 < 0 {
				return ""
			}
			return gradedFixed(n+d*100, 100)
		}), nil
	case "ratio_missing":
		if a < 1 || a > 12 || b < 1 || b > 12 || s.C < 2 || s.C > 10 {
			return bad()
		}
		return intQ(fmt.Sprintf("%d : %d = x : %d，x = ?", a, b, b*s.C), a*s.C, "比的前后项同时乘相同的数")
	case "equation":
		if a == 0 || !within(8, a) || !within(20, b) || !within(12, s.X) {
			return bad()
		}
		return buildEquation(r, a, b, s.X, "等式两边做相同运算，逐步求出未知数"), nil
	case "linear_eval":
		if a == 0 || !within(12, a) || !within(20, b) || !within(9, s.X) {
			return bad()
		}
		return intQ(fmt.Sprintf("当 x=%d，%dx%s = ?", s.X, a, signedTerm(b)), a*s.X+b, "把 x 的值代入，先乘后加减")
	case "power_product":
		if a < 1 || a > 8 || b < 1 || b > 8 {
			return bad()
		}
		return intQ(fmt.Sprintf("x^%d × x^%d = x^?", a, b), a+b, "同底数幂相乘，底数不变，指数相加")
	case "quadratic":
		if a == b || !within(z.rootMax, a, b) || (difficulty != "hard" && (a < 1 || b < 1)) {
			return bad()
		}
		roots := []int{a, b}
		sort.Ints(roots)
		a, b = roots[0], roots[1]
		expr := fmt.Sprintf("x²%sx%s=0，x=?", signedTerm(-a-b), signedTerm(a*b))
		answer := gradedRootPair(a, b)
		return gradedChoices(r, expr, answer, "找两个数，使它们的和与积符合系数，再因式分解", func(d int) string { return gradedRootPair(a+d, b+d) }), nil
	}
	return bad()
}
func signedOperand(n int) string {
	if n < 0 {
		return fmt.Sprintf("(%d)", n)
	}
	return strconv.Itoa(n)
}
func signedTerm(n int) string {
	if n < 0 {
		return strconv.Itoa(n)
	}
	return "+" + strconv.Itoa(n)
}
func gradedFixed(n, scale int) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	digits := 1
	if scale == 100 {
		digits = 2
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%s%d.%0*d", sign, n/scale, digits, n%scale), "0"), ".")
}
func gradedRootPair(a, b int) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d 或 %d", a, b)
}
func gradedFractionQuestion(r *rand.Rand, expr string, n, d int) MathQuestion {
	rat := func(num int) string { return big.NewRat(int64(num), int64(d)).RatString() }
	return gradedChoices(r, expr, rat(n), "按分数运算法则计算，结果约成最简分数", func(delta int) string {
		if n+delta < 0 {
			return ""
		}
		return rat(n + delta)
	})
}
func gradedChoices(r *rand.Rand, expr, answer, hint string, candidate func(int) string) MathQuestion {
	opts := []string{answer}
	seen := map[string]bool{answer: true}
	for _, d := range []int{1, -1, 2, -2, 3, -3, 4, 5} {
		v := candidate(d)
		if v != "" && !seen[v] {
			seen[v] = true
			opts = append(opts, v)
		}
		if len(opts) == 3 {
			break
		}
	}
	r.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	return MathQuestion{expr, answer, opts, hint}
}

func MathProfileGuide(p Profile, difficulty string) string {
	difficulty = NormalizeMathDifficulty(difficulty)
	z := profileMathPolicy(p, difficulty)
	return fmt.Sprintf(`实际年级：%s；难度：%s。仅出基础练习，不代表完整教材章节。只允许题型：%s。难度不能解锁更高年级题型。
本档组卷要求：%s
整数非负加减：操作数、中间结果和答案不得超过 %d，减法不得负数；乘法因子至多 %d 和 %d（可交换）；整除 b=1..%d，x=1..%d（被除数 b*x）。add_sub 先加再减且中间值也受限；add_mul 仅括号内和<=100、乘数1..9。
小学一年级所有难度禁止乘除，一上<=20，一下/全年<=100。二上乘法限九九表，不出除法。三上乘法至多三位乘一位，除法仅口诀复习；三下可两位乘两位。
新题型字段：decimal_add/sub/mul 的 a,b 均为十分之一单位的整数，例 a=12 表示1.2；加减输入和结果<=%d；乘法输入<=%d。decimal_div 的 a 为十分之一单位整数<=%d，b 是1..9整数除数，且 a 必须被b整除。fraction_add/sub 的 a,b 为分子0..2c，c为公共分母2..%d，减法非负。fraction_mul/div 表示 a/b 与 c/x，其中 b,x=2..%d，a=0..b，c=1..x，除数非零。percent_of 表示 a 的 b%%，a=1..1000，b=1..100。ratio_missing 表示 a:b=x:(b*c)，a,b=1..12,c=2..10。
初一 add/sub 可用有理整数，a,b绝对值<=%d；mul 因子绝对值<=12；div 除数b非零绝对值<=9，商x绝对值<=12；equation 表示 a*x+b，a非零绝对值<=8，b绝对值<=20，x绝对值<=12。初二 linear_eval 表示在 x 处求 a*x+b，a非零绝对值<=12，b绝对值<=20，x绝对值<=9；power_product 表示 x^a*x^b=x^?，a,b=1..8。初三 quadratic 的 a,b 为两个不相等整数根，绝对值<=%d，easy/standard 必须为正。
服务端会按当前年级重新校验、重新计算答案；上面的字段说明不是开放其它题型的许可。`, p.Description(), difficulty, strings.Join(z.kinds, ","), mathDifficultyGuide(p, z, difficulty), z.limit, z.factorA, z.factorB, z.divisor, z.quotient, z.decimalMax, z.decimalMax, z.decimalMax, z.denominator, z.denominator, z.limit, z.rootMax)
}

func mathDifficultyGuide(p Profile, z mathYearPolicy, difficulty string) string {
	var guidance []string
	if p.SchoolGrade <= 2 {
		guidance = append(guidance, fmt.Sprintf("单步加法的和、减法的被减数在 %d..%d", arithmeticFloor(p, z, difficulty), z.limit))
	}
	if p.SchoolGrade == 2 && difficulty == "standard" {
		guidance = append(guidance, "乘法至少一个因子在 6..9。若允许除法，除数或商至少一个在 6..9")
	}
	if p.SchoolGrade == 2 && difficulty == "hard" {
		guidance = append(guidance, "两个乘法因子都在 6..9。若允许除法，除数和商都在 6..9")
	}
	if kind := challengeMathKind(p, difficulty); kind != "" {
		guidance = append(guidance, "用 "+kind+" 作为第一题，并至少占三分之一。各操作数用正数")
	}
	switch p.SchoolGrade {
	case 6:
		if difficulty == "easy" {
			guidance = append(guidance, "百分数优先用整十数作基数，百分比选 10、20、25、50 或 100")
		}
		if difficulty == "hard" {
			guidance = append(guidance, "百分数基数大于 100，穿插 15、35、65 等百分比")
		}
	case 7:
		if difficulty == "hard" {
			guidance = append(guidance, "乘除和方程中安排负数，方程同时练习移项和除以系数")
		}
	case 8:
		if difficulty == "easy" {
			guidance = append(guidance, "幂的指数选 1..4，代入用小的非负数")
		}
		if difficulty == "hard" {
			guidance = append(guidance, "幂的指数选 5..8，代入穿插负数")
		}
	case 9:
		if difficulty == "hard" {
			guidance = append(guidance, "两个根一正一负")
		}
	}
	if len(guidance) == 0 {
		return "按下面的数值范围组织题目，覆盖本档允许的主要题型。"
	}
	return strings.Join(guidance, "；") + "。"
}
