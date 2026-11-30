package api

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
)

func normalizeEnglishText(s string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' {
			b.WriteRune(r)
			prevSpace = false
		} else if !prevSpace && b.Len() > 0 {
			b.WriteByte(' ')
			prevSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func levenshteinDistance(a, b []rune) int {
	n, m := len(a), len(b)
	if n == 0 {
		return m
	}
	if m == 0 {
		return n
	}
	prev := make([]int, m+1)
	curr := make([]int, m+1)
	for j := 0; j <= m; j++ {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		curr[0] = i
		for j := 1; j <= m; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			best := del
			if ins < best {
				best = ins
			}
			if sub < best {
				best = sub
			}
			curr[j] = best
		}
		prev, curr = curr, prev
	}
	return prev[m]
}

func calcEnglishReadScore(expected, spoken string) int {
	exp := normalizeEnglishText(expected)
	sp := normalizeEnglishText(spoken)
	if exp == "" {
		return 100
	}
	if sp == "" {
		return 0
	}
	if sp == exp || strings.Contains(" "+sp+" ", " "+exp+" ") {
		return 100
	}
	// Check best token match when child speaks extra filler words
	best := 0
	expRunes := []rune(exp)
	candidates := []string{sp}
	if !strings.Contains(exp, " ") {
		candidates = append(candidates, strings.Fields(sp)...)
	}
	for _, cand := range candidates {
		cr := []rune(cand)
		maxLen := len(expRunes)
		if len(cr) > maxLen {
			maxLen = len(cr)
		}
		if maxLen == 0 {
			continue
		}
		d := levenshteinDistance(expRunes, cr)
		sc := (maxLen - d) * 100 / maxLen
		if sc > best {
			best = sc
		}
	}
	if best < 0 {
		return 0
	}
	if best > 100 {
		return 100
	}
	return best
}

// handleCheckEnglishRead grades the child's spoken pronunciation of an English word/phrase via ASR.
func (s *Server) handleCheckEnglishRead(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeError(w, 400, "表单解析失败")
		return
	}
	word := strings.TrimSpace(r.FormValue("word"))
	if word == "" {
		writeError(w, 400, "缺少目标单词 word")
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		writeError(w, 400, "缺少录音文件")
		return
	}
	defer file.Close()
	audioBytes, _ := io.ReadAll(io.LimitReader(file, 10<<20))

	spoken, err := s.asr.Transcribe(r.Context(), s.effectiveASROptions(), header.Filename, audioBytes)
	if err != nil {
		writeError(w, 502, err.Error())
		return
	}
	score := calcEnglishReadScore(word, spoken)
	passed := score >= 70
	starsEarned := 0
	if passed {
		refKey := fmt.Sprintf("en_read_%s_%s", time.Now().Format("2006-01-02"), normalizeEnglishText(word))
		if ok, _ := s.store.AwardStars(1, "英语跟读通关："+word, refKey); ok {
			starsEarned = 1
		}
	}
	var feedback string
	if score >= 92 {
		feedback = fmt.Sprintf("太棒了！%s 读得非常标准！", word)
	} else if passed {
		feedback = fmt.Sprintf("很不错！%s 已经过关啦，继续加油！", word)
	} else {
		feedback = fmt.Sprintf("再听一遍 %s，张大嘴巴跟我慢一点读一次吧！", word)
	}
	writeJSON(w, 200, map[string]any{
		"word":         word,
		"spoken":       strings.TrimSpace(spoken),
		"score":        score,
		"passed":       passed,
		"stars_earned": starsEarned,
		"feedback":     feedback,
		"audio_url":    s.ttsURL(feedback, "zh"),
	})
}
