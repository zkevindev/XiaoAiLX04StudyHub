package curriculum

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

func TestChineseFoundationCoverageAndGradeIsolation(t *testing.T) {
	counts := map[string]int{}
	first := ChineseItems(Profile{1, "first"}, "")
	second := ChineseItems(Profile{1, "second"}, "")
	all := ChineseItems(Profile{1, "all"}, "")
	for _, item := range all {
		counts[item.Module+":"+item.Type]++
	}
	for key, want := range map[string]int{"pinyin:initial": 23, "pinyin:final": 24, "pinyin:whole": 16, "pinyin:tone": 4} {
		if counts[key] != want {
			t.Fatalf("%s: got %d, want %d", key, counts[key], want)
		}
	}
	if counts["characters:character"] < 30 || counts["words:word"] < 20 || counts["reading:sentence"] < 8 || counts["reading:passage"] < 2 {
		t.Fatalf("first-grade foundation coverage too small: %v", counts)
	}
	if len(first)+len(second) != len(all) {
		t.Fatal("first grade semester split lost or duplicated content")
	}
	if len(ChineseItems(Profile{1, "second"}, "pinyin")) != 0 {
		t.Fatal("first-semester pinyin became the second-semester default")
	}
	for grade := 0; grade <= 9; grade++ {
		for _, semester := range []string{"first", "second", "all"} {
			profile := Profile{grade, semester}
			got := ChineseItems(profile, "")
			if len(got) == 0 {
				t.Fatalf("empty grade %d / %s", grade, semester)
			}
			for _, item := range got {
				if item.SchoolGrade != grade {
					t.Fatalf("cross-grade leak: profile %v, item %s", profile, item.ID)
				}
				if semester != "all" && item.Semester != "all" && item.Semester != semester {
					t.Fatalf("cross-semester leak: %s", item.ID)
				}
			}
		}
		if grade > 1 && len(ChineseItems(Profile{grade, "all"}, "pinyin")) != 0 {
			t.Fatalf("first-grade pinyin leaked into grade %d", grade)
		}
		if grade > 1 && len(ChineseItems(Profile{grade, "all"}, "")) < 8 {
			t.Fatalf("grade %d has fewer than eight basic items", grade)
		}
	}
	for _, p := range []Profile{{-1, "all"}, {10, "all"}, {1, "unexpected"}} {
		if len(ChineseItems(p, "")) != 0 || len(ChineseDefaultWords(p)) != 0 || len(EnglishDefaultWords(p)) != 0 || len(DefaultPoems(p)) != 0 {
			t.Fatalf("invalid profile received borrowed content: %v", p)
		}
	}
	if len(ChineseItems(Profile{1, "first"}, "unknown")) != 0 {
		t.Fatal("unknown module must be empty")
	}
}

func TestFoundationDataIntegrity(t *testing.T) {
	ids := map[string]bool{}
	for _, item := range chineseContent {
		if item.ID == "" || ids[item.ID] {
			t.Fatalf("duplicate or blank ID: %q", item.ID)
		}
		ids[item.ID] = true
		if item.Display == "" || item.Title == "" || item.TTSText == "" || item.Note == "" {
			t.Fatalf("incomplete card: %s", item.ID)
		}
		if item.SchoolGrade < 0 || item.SchoolGrade > 9 {
			t.Fatalf("invalid year: %s", item.ID)
		}
		if item.Semester != "first" && item.Semester != "second" && item.Semester != "all" {
			t.Fatalf("invalid semester: %s", item.ID)
		}
		if item.Module != "pinyin" && item.Module != "characters" && item.Module != "words" && item.Module != "reading" {
			t.Fatalf("invalid module: %s", item.ID)
		}
		if item.Module == "pinyin" && (item.Example == "" || item.ExamplePinyin == "" || item.TTSText != item.Example) {
			t.Fatalf("pinyin must play its Chinese example, not Latin letters: %s", item.ID)
		}
		if item.Module == "characters" && item.StrokeCount <= 0 {
			t.Fatalf("missing stroke count: %s", item.ID)
		}
		if len(item.Choices) > 0 {
			choices := map[string]bool{}
			for _, choice := range item.Choices {
				if choices[choice] || choice == "" {
					t.Fatalf("invalid choice %s", item.ID)
				}
				choices[choice] = true
			}
			if item.Prompt == "" || !choices[item.Answer] {
				t.Fatalf("answer outside choices: %s", item.ID)
			}
		}
	}
	for _, file := range []string{"data/chinese.json", "data/english.json", "data/poems.json"} {
		data, err := contentFiles.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var info struct {
			Version int    `json:"version"`
			Notice  string `json:"notice"`
		}
		if err := json.Unmarshal(data, &info); err != nil {
			t.Fatal(err)
		}
		if info.Version != 1 || !strings.Contains(info.Notice, "非全册教材") {
			t.Fatalf("missing honest coverage notice: %s", file)
		}
	}
}

// The dictionary check catches mistyped syllables and tone marks. Neutral tones
// are checked explicitly because dictionary entries usually show lexical tones.
// Contextual polyphones are covered separately, not inferred from this check.
func TestChinesePinyinAgainstCharacterReadings(t *testing.T) {
	args := pinyin.NewArgs()
	args.Style = pinyin.Tone
	args.Heteronym = true
	neutral := map[string]bool{"了:le": true, "头:tou": true, "朵:duo": true, "亮:liang": true, "妈:ma": true}
	check := func(id, text, py string) {
		t.Helper()
		if py == "" {
			return
		}
		hanzi := []rune{}
		for _, r := range text {
			if unicode.Is(unicode.Han, r) {
				hanzi = append(hanzi, r)
			}
		}
		clean := strings.Map(func(r rune) rune {
			if unicode.IsPunct(r) || unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, py)
		syllables := strings.Fields(clean)
		if len(hanzi) != len(syllables) {
			t.Fatalf("pinyin length differs for %s %q: %q", id, text, py)
		}
		for i, r := range hanzi {
			if neutral[string(r)+":"+syllables[i]] {
				continue
			}
			found := false
			for _, readings := range pinyin.Pinyin(string(r), args) {
				for _, candidate := range readings {
					if candidate == syllables[i] {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("unrecognised tone or reading: %s %s -> %s", id, string(r), syllables[i])
			}
		}
	}
	for _, item := range chineseContent {
		if item.Module == "pinyin" {
			check(item.ID, item.Example, item.ExamplePinyin)
		} else {
			check(item.ID, item.Display, item.Pinyin)
		}
		if item.Example != "" {
			check(item.ID+" example", item.Example, item.ExamplePinyin)
		}
	}
}

func TestContextAndReturnedContentOwnership(t *testing.T) {
	var bank *ChineseItem
	items := ChineseItems(Profile{3, "first"}, "reading")
	for i := range items {
		if strings.Contains(items[i].Display, "银行") {
			bank = &items[i]
		}
	}
	if bank == nil || bank.Answer != "háng" || !strings.Contains(bank.Note, "xíng dòng") {
		t.Fatal("polyphone 行 lost its explicit bank/action contexts")
	}
	original := bank.Choices[0]
	bank.Choices[0] = "changed by caller"
	again := ChineseItems(Profile{3, "first"}, "reading")
	if again[0].Choices[0] != original {
		t.Fatal("caller mutated embedded curriculum choices")
	}
	// Chinese and English defaults must remain compatible with the existing
	// word-list JSON fields used by dictation clients.
	cn, err := json.Marshal(ChineseDefaultWords(Profile{1, "first"}))
	if err != nil {
		t.Fatal(err)
	}
	en, err := json.Marshal(EnglishDefaultWords(Profile{1, "first"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cn), `"pinyin"`) || !strings.Contains(string(cn), `"word"`) || !strings.Contains(string(en), `"meaning"`) || !strings.Contains(string(en), `"example"`) {
		t.Fatal("default word JSON contract changed")
	}
}

func TestEnglishAndPoemsDoNotBorrowOtherYears(t *testing.T) {
	for grade := 0; grade <= 9; grade++ {
		words := EnglishDefaultWords(Profile{grade, "all"})
		if len(words) < 8 {
			t.Fatalf("English grade %d lacks foundation words", grade)
		}
		seen := map[string]bool{}
		for _, word := range words {
			if word.Word == "" || word.Meaning == "" || word.Example == "" || seen[word.ID] {
				t.Fatalf("invalid English card: %+v", word)
			}
			seen[word.ID] = true
		}
		for _, poem := range DefaultPoems(Profile{grade, "all"}) {
			if poem.SchoolGrade != grade || poem.Title == "" || poem.Author == "" || poem.Content == "" {
				t.Fatalf("invalid/cross-grade poem: %+v", poem)
			}
		}
	}
	if got := EnglishDefaultWords(Profile{1, "first"})[0].Word; got != "hello" {
		t.Fatalf("first English card too difficult: %s", got)
	}
	if got := DefaultPoems(Profile{9, "first"})[0].Title; got == "咏鹅" {
		t.Fatal("preschool poetry leaked to junior grade")
	}
}
