package curriculum

import (
	"embed"
	"encoding/json"
)

// The Android build copies these same JSON files into its offline assets.
// Content is an original foundation sample collection, not a textbook index.
//
//go:embed data/chinese.json data/english.json data/poems.json
var contentFiles embed.FS

const ContentNotice = "分年级基础能力示例库，非全册教材；学期为基础能力编排建议。"

type ChineseItem struct {
	ID            string   `json:"id"`
	SchoolGrade   int      `json:"school_grade"`
	Semester      string   `json:"semester"`
	Module        string   `json:"module"`
	Type          string   `json:"type"`
	Title         string   `json:"title"`
	Display       string   `json:"display"`
	Pinyin        string   `json:"pinyin,omitempty"`
	Example       string   `json:"example,omitempty"`
	ExamplePinyin string   `json:"example_pinyin,omitempty"`
	TTSText       string   `json:"tts_text"`
	Note          string   `json:"note"`
	StrokeCount   int      `json:"stroke_count,omitempty"`
	Prompt        string   `json:"prompt,omitempty"`
	Choices       []string `json:"choices,omitempty"`
	Answer        string   `json:"answer,omitempty"`
}

type ChineseModule struct {
	Module string `json:"module"`
	Title  string `json:"title"`
	Count  int    `json:"count"`
	Notice string `json:"notice"`
}

// WordItem matches the existing dictation word-list item fields. English cards
// have Meaning/Example; Chinese cards have Pinyin/Note.
type WordItem struct {
	ID       string `json:"id,omitempty"`
	Word     string `json:"word"`
	Pinyin   string `json:"pinyin,omitempty"`
	Note     string `json:"note,omitempty"`
	Phonetic string `json:"phonetic,omitempty"`
	Meaning  string `json:"meaning,omitempty"`
	Example  string `json:"example,omitempty"`
}

type englishItem struct {
	WordItem
	SchoolGrade int    `json:"school_grade"`
	Semester    string `json:"semester"`
}

type PoemItem struct {
	ID          string `json:"id"`
	SchoolGrade int    `json:"school_grade"`
	Semester    string `json:"semester"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Content     string `json:"content"`
	Note        string `json:"note"`
}

type contentEnvelope[T any] struct {
	Version int `json:"version"`
	Items   []T `json:"items"`
}

var chineseContent = readContent[ChineseItem]("data/chinese.json")
var englishContent = readContent[englishItem]("data/english.json")
var poemContent = readContent[PoemItem]("data/poems.json")

func readContent[T any](name string) []T {
	data, err := contentFiles.ReadFile(name)
	if err != nil {
		panic(err)
	}
	var result contentEnvelope[T]
	if err := json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	if result.Version != 1 {
		panic("unsupported curriculum content version: " + name)
	}
	return result.Items
}

func contentMatches(profile Profile, grade int, semester string) bool {
	if profile.SchoolGrade < 0 || profile.SchoolGrade > 9 || profile.SchoolGrade != grade {
		return false
	}
	if profile.Semester != "first" && profile.Semester != "second" && profile.Semester != "all" {
		return false
	}
	return profile.Semester == "all" || semester == "all" || profile.Semester == semester
}

// ChineseItems only returns the requested year. An empty collection never
// silently borrows a different year's cards. "all" includes both semesters.
func ChineseItems(profile Profile, module string) []ChineseItem {
	result := make([]ChineseItem, 0)
	for _, item := range chineseContent {
		if !contentMatches(profile, item.SchoolGrade, item.Semester) || (module != "" && module != item.Module) {
			continue
		}
		if item.Choices != nil {
			item.Choices = append([]string(nil), item.Choices...)
		}
		result = append(result, item)
	}
	return result
}

// ChineseModules omits unavailable modules rather than presenting empty cards.
func ChineseModules(profile Profile) []ChineseModule {
	result := make([]ChineseModule, 0, 4)
	for _, module := range []struct{ id, title string }{
		{"pinyin", "拼音基础"}, {"characters", "识字基础"},
		{"words", "词语基础"}, {"reading", "短句与阅读"},
	} {
		count := len(ChineseItems(profile, module.id))
		if count != 0 {
			result = append(result, ChineseModule{Module: module.id, Title: module.title, Count: count, Notice: ContentNotice})
		}
	}
	return result
}

func ChineseDefaultWords(profile Profile) []WordItem {
	result := make([]WordItem, 0)
	for _, item := range ChineseItems(profile, "words") {
		result = append(result, WordItem{ID: item.ID, Word: item.Display, Pinyin: item.Pinyin, Note: item.Note})
	}
	return result
}

func EnglishDefaultWords(profile Profile) []WordItem {
	result := make([]WordItem, 0)
	for _, item := range englishContent {
		if contentMatches(profile, item.SchoolGrade, item.Semester) {
			result = append(result, item.WordItem)
		}
	}
	return result
}

func DefaultPoems(profile Profile) []PoemItem {
	result := make([]PoemItem, 0)
	for _, item := range poemContent {
		if contentMatches(profile, item.SchoolGrade, item.Semester) {
			result = append(result, item)
		}
	}
	return result
}
