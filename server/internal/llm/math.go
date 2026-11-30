package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

type generatedMathSpecs struct {
	Questions []curriculum.MathQuestionSpec `json:"questions"`
}

func (c *Client) GenerateMathQuestions(ctx context.Context, opts Options, grade, difficulty string, count int) ([]curriculum.MathQuestionSpec, error) {
	return c.GenerateMathQuestionsForProfile(ctx, opts, curriculum.ResolveProfile(normalizeMathGrade(grade), "", "", ""), difficulty, count)
}
func (c *Client) GenerateMathQuestionsForProfile(ctx context.Context, opts Options, p curriculum.Profile, difficulty string, count int) ([]curriculum.MathQuestionSpec, error) {
	if _, err := curriculum.NewProfile(p.SchoolGrade, p.Semester); err != nil {
		return nil, err
	}
	difficulty = curriculum.NormalizeMathDifficulty(difficulty)
	if count <= 0 || count > 30 {
		return nil, fmt.Errorf("AI 每次可出 1 到 30 道题")
	}
	gradeGuide := curriculum.MathProfileGuide(p, difficulty)
	levelGuide := map[string]string{
		"easy":     "轻松巩固：数字较小、计算步骤少，让孩子容易获得成功感。",
		"standard": "标准练习：符合当前年级日常练习强度，题型有变化。",
		"hard":     "挑战提升：在不超出年级范围的前提下增加数字范围或一步推理，不要偏题怪题。",
	}[difficulty]
	system := fmt.Sprintf(`你是一位严谨的儿童数学教研员。%s
当前难度：%s
请设计不重复的计算练习，严格输出合法JSON，不要Markdown、答案或额外解释：
{"questions":[{"kind":"add","a":8,"b":5,"c":0,"x":0,"hint":"一句不超过30字的启发提示"}]}
字段约定：add/sub/mul使用a、b；add_sub为a+b-c，使用a、b、c；add_mul为(a+b)×c，使用a、b、c；div只需给除数b和商x（小学为正，初中允许负数，均不得为0），被除数由程序计算；equation表示ax+b=程序计算值，只需给a、b、x。
所有字段使用整数编码；新题型严格遵守实际年级题型指南的字段约定。小学整数除法必须整除；小学减法及add_sub不能出现负数结果。只从当前年级学期允许的题型中选择。hint只能启发方法，不能泄露答案。`, gradeGuide, levelGuide)
	user := fmt.Sprintf("请生成%d道不重复的题目。", count)
	raw, err := c.callChat(ctx, withDefaultPurpose(opts, "math_generate"), []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}}, 0.75, 400+count*100)
	if err != nil {
		return nil, err
	}
	clean := strings.TrimSpace(raw)
	if i := strings.Index(clean, "{"); i >= 0 {
		clean = clean[i:]
	}
	if j := strings.LastIndex(clean, "}"); j >= 0 {
		clean = clean[:j+1]
	}
	var out generatedMathSpecs
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		return nil, fmt.Errorf("AI 出题格式异常: %w", err)
	}
	if len(out.Questions) == 0 {
		return nil, fmt.Errorf("AI 未返回任何题目，请再试一次")
	}
	return out.Questions, nil
}

func normalizeMathGrade(grade string) string {
	switch grade {
	case "preschool", "primary_low", "primary_high", "junior":
		return grade
	default:
		return "primary_low"
	}
}
