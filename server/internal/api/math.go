package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
)

type mathGenerateRequest struct {
	Grade       string `json:"grade_level"`
	SchoolGrade *int   `json:"school_grade"`
	Semester    string `json:"semester"`
	Difficulty  string `json:"difficulty"`
	Count       int    `json:"count"`
}

func (s *Server) handleMathQuiz(w http.ResponseWriter, r *http.Request) {
	p, err := s.queryProfile(r)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	difficulty := curriculum.NormalizeMathDifficulty(r.URL.Query().Get("difficulty"))
	writeJSON(w, 200, map[string]any{
		"grade_level":  p.LegacyLevel(),
		"school_grade": p.SchoolGrade, "semester": p.Semester, "grade_label": p.Label(), "coverage": "foundation", "not_textbook_aligned": true,
		"difficulty": difficulty,
		"source":     "standard",
		"questions":  curriculum.GenerateMathQuizForProfile(p, count, difficulty),
	})
}

func (s *Server) handleGenerateMathQuiz(w http.ResponseWriter, r *http.Request) {
	var request mathGenerateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, 400, "JSON 格式错误")
		return
	}
	if request.Difficulty != "" && request.Difficulty != "easy" && request.Difficulty != "standard" && request.Difficulty != "hard" {
		writeError(w, 400, "请选择轻松、标准或挑战难度")
		return
	}
	if request.Grade != "" && request.Grade != "preschool" && request.Grade != "primary_low" && request.Grade != "primary_high" && request.Grade != "junior" {
		writeError(w, 400, "请选择有效的年级")
		return
	}
	year := ""
	if request.SchoolGrade != nil {
		year = strconv.Itoa(*request.SchoolGrade)
	}
	p, err := s.requestProfile(request.Grade, year, request.Semester)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if request.Count <= 0 || request.Count > 30 {
		writeError(w, 400, "AI 每次可出 1 到 30 道题")
		return
	}
	difficulty := curriculum.NormalizeMathDifficulty(request.Difficulty)
	opts := s.llmOptionsForPurpose("math_generate")
	if strings.TrimSpace(opts.APIKey) == "" {
		writeError(w, 503, "请家长先在后台配置 AI 出题服务")
		return
	}
	if !s.mathGenerating.CompareAndSwap(false, true) {
		writeError(w, 429, "AI 正在出题，请稍等或先练常规题")
		return
	}
	defer s.mathGenerating.Store(false)

	specs, err := s.llm.GenerateMathQuestionsForProfile(r.Context(), opts, p, difficulty, request.Count)
	if err != nil {
		log.Printf("generate math questions: %v", err)
		writeError(w, 502, "AI 出题暂时不可用，请稍后重试或先练常规题")
		return
	}
	questions, aiCount, err := curriculum.BuildMathQuestionsForProfile(specs, p, difficulty, request.Count)
	if err != nil {
		writeError(w, 502, "AI 这次没有出好题，请再试一次")
		return
	}
	writeJSON(w, 200, map[string]any{
		"grade_level":  p.LegacyLevel(),
		"school_grade": p.SchoolGrade, "semester": p.Semester, "grade_label": p.Label(), "coverage": "foundation", "not_textbook_aligned": true,
		"difficulty":        difficulty,
		"source":            "ai",
		"ai_questions":      aiCount,
		"regular_questions": len(questions) - aiCount,
		"questions":         questions,
	})
}
