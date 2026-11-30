package curriculum

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
	"unicode/utf8"
)

type MathQuestion struct {
	Expression string   `json:"expression"`
	Answer     string   `json:"answer"`
	Options    []string `json:"options"`
	Hint       string   `json:"hint"`
}

type MathQuestionSpec struct {
	Kind string `json:"kind"`
	A    int    `json:"a"`
	B    int    `json:"b"`
	C    int    `json:"c"`
	X    int    `json:"x"`
	Hint string `json:"hint"`
}

func NormalizeMathDifficulty(value string) string {
	if value == "easy" || value == "hard" {
		return value
	}
	return "standard"
}

func GenerateMathQuiz(grade string, count int) []MathQuestion {
	return GenerateMathQuizWithDifficulty(grade, count, "standard")
}

func GenerateMathQuizWithDifficulty(grade string, count int, difficulty string) []MathQuestion {
	if count <= 0 || count > 30 {
		count = 10
	}
	difficulty = NormalizeMathDifficulty(difficulty)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	qs := make([]MathQuestion, 0, count)
	seen := make(map[string]bool, count)
	for len(qs) < count {
		q := oneQuestion(rng, grade, difficulty)
		if seen[q.Expression] {
			continue
		}
		seen[q.Expression] = true
		qs = append(qs, q)
	}
	return qs
}

func BuildMathQuestions(specs []MathQuestionSpec, grade, difficulty string) ([]MathQuestion, error) {
	if len(specs) == 0 || len(specs) > 30 {
		return nil, fmt.Errorf("AI 题目数量无效")
	}
	difficulty = NormalizeMathDifficulty(difficulty)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	questions := make([]MathQuestion, 0, len(specs))
	seen := make(map[string]bool)
	for _, spec := range specs {
		question, err := buildAIQuestion(rng, spec, grade, difficulty)
		if err != nil {
			return nil, err
		}
		if seen[question.Expression] {
			return nil, fmt.Errorf("AI 生成了重复题目")
		}
		seen[question.Expression] = true
		questions = append(questions, question)
	}
	return questions, nil
}

// BuildMathQuestionsForCount keeps compatibility for callers without provenance metadata.
func BuildMathQuestionsForCount(specs []MathQuestionSpec, grade, difficulty string, count int) ([]MathQuestion, error) {
	questions, _, err := BuildMathQuestionsForCountDetailed(specs, grade, difficulty, count)
	return questions, err
}

// Small AI gaps may use at most two regular questions; expose the validated AI
// count so the learner can distinguish them instead of silently calling all AI.
func BuildMathQuestionsForCountDetailed(specs []MathQuestionSpec, grade, difficulty string, count int) ([]MathQuestion, int, error) {
	if count <= 0 || count > 30 {
		return nil, 0, fmt.Errorf("AI 题目数量无效")
	}
	difficulty = NormalizeMathDifficulty(difficulty)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	questions := make([]MathQuestion, 0, count)
	seen := make(map[string]bool, count)
	for _, spec := range specs {
		if len(questions) == count {
			break
		}
		question, err := buildAIQuestion(rng, spec, grade, difficulty)
		if err != nil || seen[question.Expression] {
			continue
		}
		seen[question.Expression] = true
		questions = append(questions, question)
	}
	maxFill := 2
	if count < 6 {
		maxFill = 1
	}
	if len(questions) < max(1, count-maxFill) {
		return nil, 0, fmt.Errorf("AI 有效题目数量不足")
	}
	aiCount := len(questions)
	for len(questions) < count {
		question := oneQuestion(rng, grade, difficulty)
		if seen[question.Expression] {
			continue
		}
		seen[question.Expression] = true
		questions = append(questions, question)
	}
	return questions, aiCount, nil
}

func oneQuestion(rng *rand.Rand, grade, difficulty string) MathQuestion {
	easy, hard := difficulty == "easy", difficulty == "hard"
	switch grade {
	case "preschool":
		if hard && rng.Intn(2) == 0 {
			a, b := intn(rng, 2, 12), intn(rng, 1, 8)
			c := intn(rng, 1, a+b)
			return buildIntQ(rng, fmt.Sprintf("%d + %d - %d = ?", a, b, c), a+b-c, "先算前面的加法，再减去最后一个数")
		}
		limit := 10
		if easy {
			limit = 5
		} else if hard {
			limit = 20
		}
		a := intn(rng, 0, limit)
		if rng.Intn(2) == 0 {
			b := intn(rng, 0, limit-a)
			return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", a, b), a+b, "可以用手指或者小木棒数一数哦")
		}
		b := intn(rng, 0, a)
		return buildIntQ(rng, fmt.Sprintf("%d - %d = ?", a, b), a-b, "从大数往回倒数一数")

	case "primary_high":
		if easy {
			if rng.Intn(2) == 0 {
				a, b := intn(rng, 10, 80), intn(rng, 2, 20)
				return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", a, b), a+b, "先加个位，再加十位")
			}
			a, b := intn(rng, 2, 9), intn(rng, 2, 9)
			return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "想一想乘法口诀")
		}
		if hard {
			switch rng.Intn(3) {
			case 0:
				a, b := intn(rng, 105, 399), intn(rng, 12, 29)
				return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "把乘数拆成整十数和个位数，分别相乘再相加")
			case 1:
				b, answer := intn(rng, 11, 25), intn(rng, 12, 40)
				return buildIntQ(rng, fmt.Sprintf("%d ÷ %d = ?", b*answer, b), answer, "用商乘除数，检查是否等于被除数")
			default:
				a, b, c := intn(rng, 30, 90), intn(rng, 20, 80), intn(rng, 11, 19)
				return buildIntQ(rng, fmt.Sprintf("(%d + %d) × %d = ?", a, b, c), (a+b)*c, "先算括号，再把乘数拆开计算")
			}
		}
		switch rng.Intn(3) {
		case 0:
			a, b := intn(rng, 12, 81), intn(rng, 2, 9)
			return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "把两位数拆成整十数和个位数分别相乘")
		case 1:
			b, answer := intn(rng, 2, 9), intn(rng, 4, 28)
			return buildIntQ(rng, fmt.Sprintf("%d ÷ %d = ?", b*answer, b), answer, "想一想乘法口诀，哪个数乘以除数等于被除数")
		default:
			a, b, c := intn(rng, 10, 39), intn(rng, 10, 34), intn(rng, 2, 9)
			return buildIntQ(rng, fmt.Sprintf("(%d + %d) × %d = ?", a, b, c), (a+b)*c, "先算括号里面的加法，再算乘法")
		}

	case "junior":
		a, x, b := intn(rng, 2, 6), intn(rng, -7, 7), intn(rng, -6, 6)
		if easy {
			a, x, b = intn(rng, 1, 3), intn(rng, 1, 8), intn(rng, 0, 9)
		} else if hard {
			a, x, b = intn(rng, 4, 12), intn(rng, -15, 15), intn(rng, -20, 20)
		}
		if x == 0 {
			x = 3
		}
		return buildEquation(rng, a, b, x, "")

	default:
		if easy {
			switch rng.Intn(3) {
			case 0:
				a := intn(rng, 1, 15)
				b := intn(rng, 1, 20-a)
				return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", a, b), a+b, "先凑成十，再接着数")
			case 1:
				a := intn(rng, 5, 20)
				b := intn(rng, 1, a)
				return buildIntQ(rng, fmt.Sprintf("%d - %d = ?", a, b), a-b, "从大数往回数")
			default:
				a, b := intn(rng, 1, 5), intn(rng, 1, 5)
				return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "把相同加数连加几次")
			}
		}
		if hard {
			switch rng.Intn(4) {
			case 0:
				a, b := intn(rng, 35, 150), intn(rng, 20, 180)
				c := intn(rng, 10, a+b)
				return buildIntQ(rng, fmt.Sprintf("%d + %d - %d = ?", a, b, c), a+b-c, "按从左到右的顺序计算")
			case 1:
				a, b := intn(rng, 3, 12), intn(rng, 3, 12)
				return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "把其中一个数拆成十和几再计算")
			case 2:
				b, answer := intn(rng, 2, 12), intn(rng, 2, 12)
				return buildIntQ(rng, fmt.Sprintf("%d ÷ %d = ?", b*answer, b), answer, "想哪个数乘除数等于被除数")
			default:
				a, b := intn(rng, 80, 299), intn(rng, 35, 199)
				return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", a, b), a+b, "把每一位分别对齐，满十向前一位进一")
			}
		}
		switch rng.Intn(3) {
		case 0:
			a := intn(rng, 15, 69)
			b := intn(rng, 8, min(42, 100-a))
			return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", a, b), a+b, "个位和个位相加，满十向十位进一")
		case 1:
			a := intn(rng, 25, 89)
			b := intn(rng, 5, a-5)
			return buildIntQ(rng, fmt.Sprintf("%d - %d = ?", a, b), a-b, "个位不够减时，记得向十位借一当十")
		default:
			a, b := intn(rng, 2, 9), intn(rng, 2, 9)
			return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", a, b), a*b, "背一背九九乘法口诀表")
		}
	}
}

func buildAIQuestion(rng *rand.Rand, spec MathQuestionSpec, grade, difficulty string) (MathQuestion, error) {
	if spec.Kind == "div" && spec.X == 0 && spec.A > 0 && spec.B > 0 && spec.A%spec.B == 0 {
		spec.X = spec.A / spec.B
	}
	if err := validateSpec(spec, grade, difficulty); err != nil {
		return MathQuestion{}, err
	}
	hint := strings.TrimSpace(spec.Hint)
	if utf8.RuneCountInString(hint) > 80 {
		hint = string([]rune(hint)[:80])
	}
	if hint == "" {
		hint = "先看清运算符号，再分步计算"
	}
	switch spec.Kind {
	case "add":
		return buildIntQ(rng, fmt.Sprintf("%d + %d = ?", spec.A, spec.B), spec.A+spec.B, hint), nil
	case "sub":
		return buildIntQ(rng, fmt.Sprintf("%d - %d = ?", spec.A, spec.B), spec.A-spec.B, hint), nil
	case "mul":
		return buildIntQ(rng, fmt.Sprintf("%d × %d = ?", spec.A, spec.B), spec.A*spec.B, hint), nil
	case "div":
		return buildIntQ(rng, fmt.Sprintf("%d ÷ %d = ?", spec.B*spec.X, spec.B), spec.X, hint), nil
	case "add_sub":
		return buildIntQ(rng, fmt.Sprintf("%d + %d - %d = ?", spec.A, spec.B, spec.C), spec.A+spec.B-spec.C, hint), nil
	case "add_mul":
		return buildIntQ(rng, fmt.Sprintf("(%d + %d) × %d = ?", spec.A, spec.B, spec.C), (spec.A+spec.B)*spec.C, hint), nil
	case "equation":
		return buildEquation(rng, spec.A, spec.B, spec.X, hint), nil
	default:
		return MathQuestion{}, fmt.Errorf("不支持的题型 %q", spec.Kind)
	}
}

func validateSpec(spec MathQuestionSpec, grade, difficulty string) error {
	if grade == "junior" {
		if spec.Kind != "equation" || spec.A == 0 {
			return fmt.Errorf("当前题型应为一次方程")
		}
		limitA, limitB, limitX := 8, 20, 20
		if difficulty == "easy" {
			limitA, limitB, limitX = 3, 10, 10
		} else if difficulty == "hard" {
			limitA, limitB, limitX = 20, 50, 50
		}
		if !within(limitA, spec.A) || !within(limitB, spec.B) || !within(limitX, spec.X) {
			return fmt.Errorf("方程数字超出当前难度")
		}
		if difficulty == "easy" && (spec.A < 1 || spec.B < 0 || spec.X < 0) {
			return fmt.Errorf("轻松方程使用正系数和非负数")
		}
		return nil
	}
	operands := []int{spec.A, spec.B}
	switch spec.Kind {
	case "add", "sub", "mul":
	case "add_sub", "add_mul":
		operands = append(operands, spec.C)
	case "div":
		operands = []int{spec.B, spec.X}
	default:
		return fmt.Errorf("当前年级不支持题型")
	}
	for _, n := range operands {
		if n < 0 || n > 100000 {
			return fmt.Errorf("数字超出合理范围")
		}
	}
	limit, factorA, factorB := 100, 10, 10
	switch grade {
	case "preschool":
		limit = 10
		if difficulty == "easy" {
			limit = 5
		} else if difficulty == "hard" {
			limit = 20
		}
		if spec.Kind != "add" && spec.Kind != "sub" && !(difficulty == "hard" && spec.Kind == "add_sub") {
			return fmt.Errorf("学前题型超出当前难度")
		}
	case "primary_high":
		limit, factorA, factorB = 1000, 99, 9
		if difficulty == "easy" {
			limit, factorA, factorB = 100, 9, 9
		} else if difficulty == "hard" {
			limit, factorA, factorB = 5000, 999, 29
		}
	default:
		if difficulty == "easy" {
			limit, factorA, factorB = 20, 5, 5
		} else if difficulty == "hard" {
			limit, factorA, factorB = 500, 12, 12
		}
		if spec.Kind == "add_mul" || (spec.Kind == "add_sub" && difficulty != "hard") {
			return fmt.Errorf("该题型属于更高难度")
		}
	}
	switch spec.Kind {
	case "add":
		if spec.A+spec.B > limit {
			return fmt.Errorf("加法超出当前范围")
		}
	case "sub":
		if spec.A > limit || spec.A < spec.B {
			return fmt.Errorf("减法超出当前范围")
		}
	case "mul":
		if !((spec.A <= factorA && spec.B <= factorB) || (spec.B <= factorA && spec.A <= factorB)) {
			return fmt.Errorf("乘法超出当前难度")
		}
	case "div":
		divisor, quotient := factorB, factorA
		if grade == "primary_high" && difficulty == "hard" {
			divisor, quotient = 25, 99
		}
		if spec.B < 1 || spec.X < 1 || spec.B > divisor || spec.X > quotient {
			return fmt.Errorf("除法超出当前难度")
		}
	case "add_sub":
		if spec.A+spec.B > limit || spec.C > spec.A+spec.B {
			return fmt.Errorf("混合加减超出当前范围")
		}
	case "add_mul":
		sum, multiplier := 100, 9
		if difficulty == "easy" {
			return fmt.Errorf("轻松题不使用混合乘法")
		}
		if difficulty == "hard" {
			sum, multiplier = 200, 20
		}
		if spec.A+spec.B > sum || spec.C < 1 || spec.C > multiplier {
			return fmt.Errorf("混合乘法超出当前难度")
		}
	}
	return nil
}

func buildEquation(rng *rand.Rand, a, b, x int, hint string) MathQuestion {
	sign, absB := "+", b
	if b < 0 {
		sign, absB = "-", -b
	}
	if strings.TrimSpace(hint) == "" {
		hint = "先把常数项移到等号右边并变号，再两边同时除以未知数系数"
	}
	expr := fmt.Sprintf("解方程: %dx %s %d = %d", a, sign, absB, a*x+b)
	return buildIntQWithSign(rng, expr, x, hint, true)
}

func within(limit int, values ...int) bool {
	for _, value := range values {
		if value < -limit || value > limit {
			return false
		}
	}
	return true
}

func intn(rng *rand.Rand, min, max int) int {
	return min + rng.Intn(max-min+1)
}

func buildIntQ(rng *rand.Rand, expr string, ans int, hint string) MathQuestion {
	return buildIntQWithSign(rng, expr, ans, hint, false)
}

func buildIntQWithSign(rng *rand.Rand, expr string, ans int, hint string, allowNegative bool) MathQuestion {
	deltas := []int{-10, -2, -1, 1, 2, 10}
	if !allowNegative && ans >= 0 && ans <= 15 {
		deltas = []int{-3, -2, -1, 1, 2, 3, 4}
	}
	used := map[int]bool{ans: true}
	opts := []int{ans}
	for len(opts) < 3 {
		d := deltas[rng.Intn(len(deltas))]
		cand := ans + d
		if !allowNegative && ans >= 0 && cand < 0 {
			continue
		}
		if !used[cand] {
			used[cand] = true
			opts = append(opts, cand)
		}
	}
	rng.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	strOpts := make([]string, len(opts))
	for i, v := range opts {
		strOpts[i] = fmt.Sprintf("%d", v)
	}
	return MathQuestion{Expression: expr, Answer: fmt.Sprintf("%d", ans), Options: strOpts, Hint: hint}
}
