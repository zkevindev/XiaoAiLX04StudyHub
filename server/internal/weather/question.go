package weather

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Day int

const (
	Current            Day = -100
	Yesterday          Day = -1
	DayBeforeYesterday Day = -2
	Today              Day = 0
	Tomorrow           Day = 1
	DayAfterTomorrow   Day = 2
)

type Question struct {
	Place string
	Day   Day
	Days  int
}

var dateRangePattern = regexp.MustCompile(`(最近|过去|未来|接下来|近|这)\s*([1-7１-７一二两三四五六七])\s*天`)

var dayCounts = map[rune]int{'一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7}

func parseRange(text string) (Question, string, bool) {
	match := dateRangePattern.FindStringSubmatch(text)
	if match == nil {
		return Question{}, text, false
	}
	digit, _ := utf8.DecodeRuneInString(match[2])
	days := dayCounts[digit]
	switch {
	case digit >= '1' && digit <= '7':
		days = int(digit - '0')
	case digit >= '１' && digit <= '７':
		days = int(digit - '０')
	}
	start := Today
	switch match[1] {
	case "过去":
		start = Day(-days)
	case "最近", "近", "这":
		start = Day(1 - days)
	}
	return Question{Day: start, Days: days}, strings.Replace(text, match[0], "", 1), true
}

// ParseQuestion recognizes short, explicit Chinese weather requests. Explanations
// and unrelated learning questions stay with the caller's language model.
func ParseQuestion(text string) (Question, bool) {
	text = strings.TrimSpace(text)
	for _, word := range []string{"为什么", "词义", "是什么", "什么是", "区别", "原理", "翻译", "怎么说", "英语", "造句", "作文", "故事", "古诗", "解释", "形成", "往年", "去年"} {
		if strings.Contains(text, word) {
			return Question{}, false
		}
	}

	query, text, isRange := parseRange(text)
	cue, index := weatherCue(text)
	if index < 0 {
		return Question{}, false
	}
	if !isRange {
		query.Day = Current
		switch {
		case strings.Contains(text, "前天"):
			query.Day = DayBeforeYesterday
		case strings.Contains(text, "昨天"):
			query.Day = Yesterday
		case strings.Contains(text, "后天"):
			query.Day = DayAfterTomorrow
		case strings.Contains(text, "明天"):
			query.Day = Tomorrow
		case strings.Contains(text, "现在"), strings.Contains(text, "此刻"):
			query.Day = Current
		case strings.Contains(text, "今天"), strings.Contains(text, "预报"), cue == "下雨", cue == "下雪":
			query.Day = Today
		}
	}

	query.Place = placeName(text[:index])
	if query.Place == "" && (cue == "天气" || cue == "天气预报") {
		query.Place = placeName(text[index+len(cue):])
	}
	return query, true
}

// ParseFollowup recognizes a date-only question in an existing weather thread.
func ParseFollowup(text string) (Question, bool) {
	text = strings.Trim(text, " 。？?！!呢啊呀")
	if query, rest, ok := parseRange(text); ok && strings.TrimSpace(rest) == "" {
		return query, true
	}
	switch text {
	case "现在":
		return Question{Day: Current}, true
	case "前天":
		return Question{Day: DayBeforeYesterday}, true
	case "昨天":
		return Question{Day: Yesterday}, true
	case "今天":
		return Question{Day: Today}, true
	case "明天":
		return Question{Day: Tomorrow}, true
	case "后天":
		return Question{Day: DayAfterTomorrow}, true
	}
	return Question{}, false
}

func weatherCue(text string) (string, int) {
	first, offset := "", -1
	for _, cue := range []string{"天气预报", "天气", "气温", "下雨", "下雪", "降雨", "降雪"} {
		if i := strings.Index(text, cue); i >= 0 && (offset < 0 || i < offset) {
			first, offset = cue, i
		}
	}
	return first, offset
}

var questionParticles = strings.NewReplacer(
	"能不能", "", "怎么样", "", "如何", "", "好不好", "", "知道", "", "多少", "", "怎样", "",
	"我想", "", "有没有", "", "会不会", "", "可以", "", "帮我", "", "给我", "", "请问", "",
	"请", "", "查一下", "", "查查", "", "看看", "", "查询", "", "查", "",
	"前天", "", "昨天", "", "后天", "", "明天", "", "今天", "", "现在", "", "此刻", "", "当前", "",
	"本地", "", "当地", "", "这里", "", "咱们", "", "我们", "",
)

// PlaceReply recognizes a short answer to a request for the city name.
func PlaceReply(text string) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 12 || strings.ContainsAny(text, "？?") {
		return ""
	}
	text = strings.TrimPrefix(text, "我在")
	return placeName(text)
}

func placeName(text string) string {
	text = questionParticles.Replace(text)
	text = strings.Trim(text, " 的会嘛吗呢啊呀？?。！!，,：: ")
	if strings.HasSuffix(text, "市") && utf8.RuneCountInString(text) > 2 {
		text = strings.TrimSuffix(text, "市")
	}
	n := utf8.RuneCountInString(text)
	if n < 2 || n > 24 {
		return ""
	}
	for _, r := range text {
		if !unicode.IsLetter(r) && r != ' ' && r != '·' {
			return ""
		}
	}
	return text
}
