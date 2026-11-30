package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/store"
)

func TestCurriculumRoutesNeverBorrowOtherYears(t *testing.T) {
	s, st := customServer(t)
	for year := 0; year <= 9; year++ {
		p, _ := curriculum.NewProfile(year, "first")
		for _, subject := range []string{"chinese", "english"} {
			raw, _ := json.Marshal([]map[string]string{{"word": fmt.Sprintf("foreign-year-%d", year)}})
			_, err := st.CreateWordList(store.WordList{Subject: subject, Title: "grade fixture", GradeLevel: p.LegacyLevel(), SchoolGrade: year, Semester: "first", Items: raw, IsActive: true})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	for year := 0; year <= 9; year++ {
		for _, term := range []string{"first", "second", "all"} {
			suffix := fmt.Sprintf("?school_grade=%d&semester=%s", year, term)
			for _, path := range []string{"/api/v1/chinese/dictation", "/api/v1/english/words"} {
				w := customRequest(s, "GET", path+suffix, "", "device")
				if w.Code != 200 {
					t.Fatalf("%s%s: %d %s", path, suffix, w.Code, w.Body.String())
				}
				var body struct {
					SchoolGrade int    `json:"school_grade"`
					Semester    string `json:"semester"`
					Items       []struct {
						Word string `json:"word"`
					} `json:"items"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.SchoolGrade != year {
					t.Fatalf("cross year %s", w.Body.String())
				}
				for _, item := range body.Items {
					if strings.HasPrefix(item.Word, "foreign-year-") && item.Word != fmt.Sprintf("foreign-year-%d", year) {
						t.Fatalf("cross-grade fallback: %s", w.Body.String())
					}
				}
				if term == "second" && strings.Contains(w.Body.String(), "foreign-year-") {
					t.Fatalf("cross-semester fallback %s", w.Body.String())
				}
			}
			for _, module := range []string{"pinyin", "characters", "words", "reading"} {
				w := customRequest(s, "GET", "/api/v1/curriculum/chinese"+suffix+"&module="+module, "", "device")
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
				var body struct {
					Items       []curriculum.ChineseItem `json:"items"`
					NotTextbook bool                     `json:"not_textbook_aligned"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if !body.NotTextbook {
					t.Fatal("missing foundation notice")
				}
				for _, item := range body.Items {
					if item.SchoolGrade != year || (term != "all" && item.Semester != "all" && item.Semester != term) {
						t.Fatalf("wrong profile: %+v", item)
					}
				}
			}
			w := customRequest(s, "GET", "/api/v1/poems"+suffix, "", "device")
			if w.Code != 200 {
				t.Fatal(w.Body.String())
			}
			var poems struct {
				Items []store.Poem `json:"items"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &poems); err != nil {
				t.Fatal(err)
			}
			for _, item := range poems.Items {
				if item.SchoolGrade != year || (term != "all" && item.Semester != "all" && item.Semester != term) {
					t.Fatalf("wrong poem: %+v", item)
				}
			}
		}
	}
}

func TestProfileStrictValidationAndSettingsCanonicalization(t *testing.T) {
	s, st := customServer(t)
	for _, suffix := range []string{"school_grade=-1", "school_grade=10", "school_grade=one", "school_grade=", "semester=autumn", "semester=", "grade=unknown", "school_grade=4&grade=primary_low"} {
		for _, path := range []string{"/api/v1/curriculum/chinese", "/api/v1/chinese/dictation", "/api/v1/english/words", "/api/v1/poems", "/api/v1/mistakes", "/api/v1/math/quiz", "/api/v1/stories", "/api/v1/admin/wordlists"} {
			if w := customRequest(s, "GET", path+"?"+suffix, "", "parent"); w.Code != 400 {
				t.Fatalf("%s?%s=%d %s", path, suffix, w.Code, w.Body.String())
			}
		}
	}
	for _, body := range []string{`{"school_grade":"10"}`, `{"school_grade":"1.5"}`, `{"semester":"summer"}`, `{"grade_level":"bad"}`, `{"grade_label":"任意名字"}`, `{"school_grade":"1","grade_level":"junior"}`} {
		if w := customRequest(s, "PUT", "/api/v1/admin/settings", body, "parent"); w.Code != 400 {
			t.Fatalf("bad settings %s: %d", body, w.Code)
		}
	}
	w := customRequest(s, "PUT", "/api/v1/admin/settings", `{"school_grade":"1","semester":"second","grade_label":"任意标签"}`, "parent")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if st.GetSetting("grade_label") != "一年级" || st.GetSetting("grade_level") != "primary_low" || st.GetSetting("semester") != "second" {
		t.Fatal("settings not canonical")
	}
	w = customRequest(s, "PUT", "/api/v1/admin/settings", `{"grade_level":"junior","grade_label":"初二"}`, "parent")
	if w.Code != 200 || st.GetSetting("school_grade") != "8" {
		t.Fatalf("legacy selection: %s", w.Body.String())
	}
	s.music, _ = music.NewLibrary(t.TempDir())
	w = customRequest(s, "GET", "/api/v1/bootstrap", "", "device")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"school_grade":8`) {
		t.Fatalf("bootstrap %s", w.Body.String())
	}
}

func TestWordListIDsSubjectActivityAndLegacyOptIn(t *testing.T) {
	s, st := customServer(t)
	makeList := func(subject string, year int, active bool) store.WordList {
		p := curriculum.ResolveProfile("primary_low", "", strconv.Itoa(year), "all")
		wl, err := st.CreateWordList(store.WordList{Subject: subject, Title: "parent custom", GradeLevel: p.LegacyLevel(), SchoolGrade: year, Semester: "all", Items: json.RawMessage(`[{"word":"parent choice"}]`), IsActive: active})
		if err != nil {
			t.Fatal(err)
		}
		return wl
	}
	english := makeList("english", 1, true)
	wrongYear := makeList("chinese", 2, true)
	inactive := makeList("chinese", 1, false)
	for _, tc := range []struct {
		id   string
		want int
	}{{"oops", 404}, {"999999", 404}, {strconv.FormatInt(english.ID, 10), 400}, {strconv.FormatInt(wrongYear.ID, 10), 409}, {strconv.FormatInt(inactive.ID, 10), 409}} {
		w := customRequest(s, "GET", "/api/v1/chinese/dictation?school_grade=1&list_id="+tc.id, "", "device")
		if w.Code != tc.want {
			t.Fatalf("list_id %s status %d: %s", tc.id, w.Code, w.Body.String())
		}
	}
	w := customRequest(s, "POST", "/api/v1/admin/wordlists", `{"subject":"chinese","title":"旧学段自定义","grade_level":"primary_low","items":[{"word":"家长保留"}]}`, "parent")
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var legacy store.WordList
	_ = json.Unmarshal(w.Body.Bytes(), &legacy)
	if legacy.SchoolGrade != -1 || !legacy.LegacyUnclassified || !legacy.IsActive {
		t.Fatalf("legacy lost: %+v", legacy)
	}
	w = customRequest(s, "GET", fmt.Sprintf("/api/v1/chinese/dictation?school_grade=1&list_id=%d", legacy.ID), "", "device")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"legacy_unclassified":true`) {
		t.Fatalf("legacy explicit choice %s", w.Body.String())
	}
	w = customRequest(s, "GET", "/api/v1/chinese/dictation?school_grade=1", "", "device")
	if strings.Contains(w.Body.String(), "家长保留") {
		t.Fatal("unclassified list selected by default")
	}
}

func TestMistakesScopeMatchesCountAndResolution(t *testing.T) {
	s, st := customServer(t)
	for _, year := range []int{1, 2, 7} {
		for _, term := range []string{"first", "second"} {
			p, _ := curriculum.NewProfile(year, term)
			_, err := st.AddMistake(store.Mistake{Subject: "math", GradeLevel: p.LegacyLevel(), SchoolGrade: year, Semester: term, Question: fmt.Sprintf("grade%d-%s", year, term)})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	legacy, err := st.AddMistake(store.Mistake{Subject: "math", GradeLevel: "primary_low", SchoolGrade: -1, Semester: "all", Question: "unclassified"})
	if err != nil {
		t.Fatal(err)
	}
	for _, year := range []int{1, 2, 7} {
		w := customRequest(s, "GET", fmt.Sprintf("/api/v1/mistakes?school_grade=%d&semester=first", year), "", "device")
		var body struct {
			Items []store.Mistake `json:"items"`
			Count int             `json:"count"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		want := 2
		if year == 7 {
			want = 1
		}
		if w.Code != 200 || body.Count != want || len(body.Items) != want {
			t.Fatalf("scope %d: %s", year, w.Body.String())
		}
		for _, item := range body.Items {
			if item.SchoolGrade >= 0 && (item.SchoolGrade != year || item.Semester != "first") {
				t.Fatalf("mixed mistake %+v", item)
			}
		}
	}
	w := customRequest(s, "POST", fmt.Sprintf("/api/v1/mistakes/%d/resolve?school_grade=7&semester=first", legacy.ID), "{}", "device")
	if w.Code != 404 {
		t.Fatalf("resolved other phase: %d", w.Code)
	}
	w = customRequest(s, "POST", fmt.Sprintf("/api/v1/mistakes/%d/resolve?school_grade=1&semester=first", legacy.ID), "{}", "device")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"remaining":1`) {
		t.Fatal(w.Body.String())
	}
	w = customRequest(s, "POST", "/api/v1/math/mistake", `{"school_grade":1,"semester":"second","subject":"chinese","question":"fixture"}`, "device")
	if w.Code != 201 || !strings.Contains(w.Body.String(), `"school_grade":1`) {
		t.Fatal(w.Body.String())
	}
}

func TestBuiltinPoemsCanBeRecitedAndCannotCrossProfile(t *testing.T) {
	s, st := customServer(t)
	s.asr = asr.NewClient()
	s.llm = llm.NewClient()
	p, _ := curriculum.NewProfile(1, "first")
	poems := builtinPoems(p)
	if len(poems) == 0 || poems[0].ID >= 0 {
		t.Fatal("missing virtual poem")
	}
	poem := poems[0]
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"text": poem.Content})
	}))
	defer upstream.Close()
	if err := st.SetSettings(map[string]string{"asr_base_url": upstream.URL}); err != nil {
		t.Fatal(err)
	}
	request := func(year int) *httptest.ResponseRecorder {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		_ = mw.WriteField("poem_id", strconv.FormatInt(poem.ID, 10))
		_ = mw.WriteField("school_grade", strconv.Itoa(year))
		_ = mw.WriteField("semester", "first")
		part, _ := mw.CreateFormFile("audio", "fixture.wav")
		_, _ = part.Write([]byte("fake-test-audio"))
		_ = mw.Close()
		r := httptest.NewRequest("POST", "/api/v1/poems/check", &b)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.Header.Set("X-Device-Token", s.cfg.DeviceToken)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	w := request(1)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"passed":true`) {
		t.Fatalf("virtual recitation failed: %d %s", w.Code, w.Body.String())
	}
	w = request(9)
	if w.Code != 404 && w.Code != 409 {
		t.Fatalf("cross-year virtual poem: %d", w.Code)
	}
}

func TestMathProfileRoutingAndAIRejectsHigherGrade(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	spec := curriculum.MathQuestionSpec{}
	var prompt string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		prompt = ""
		for _, m := range req.Messages {
			prompt += m.Content
		}
		raw, _ := json.Marshal(map[string]any{"questions": []curriculum.MathQuestionSpec{spec}})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": string(raw)}}}})
	}))
	defer upstream.Close()
	if err := st.SetSettings(map[string]string{"deepseek_api_key": "fixture", "deepseek_base_url": upstream.URL}); err != nil {
		t.Fatal(err)
	}
	fixtures := []curriculum.MathQuestionSpec{{Kind: "add", A: 3, B: 2}, {Kind: "add", A: 8, B: 5}, {Kind: "mul", A: 2, B: 3}, {Kind: "mul", A: 24, B: 3}, {Kind: "mul", A: 24, B: 12}, {Kind: "decimal_mul", A: 12, B: 13}, {Kind: "fraction_mul", A: 1, B: 2, C: 1, X: 3}, {Kind: "equation", A: 2, B: 3, X: 4}, {Kind: "linear_eval", A: 2, B: 3, X: 4}, {Kind: "quadratic", A: 2, B: 3}}
	for year := 0; year <= 9; year++ {
		for _, term := range []string{"first", "second", "all"} {
			p, _ := curriculum.NewProfile(year, term)
			w := customRequest(s, "GET", fmt.Sprintf("/api/v1/math/quiz?school_grade=%d&semester=%s&difficulty=hard&count=8", year, term), "", "device")
			var quiz struct {
				SchoolGrade int                       `json:"school_grade"`
				Semester    string                    `json:"semester"`
				Questions   []curriculum.MathQuestion `json:"questions"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &quiz)
			if w.Code != 200 || quiz.SchoolGrade != year || quiz.Semester != term || len(quiz.Questions) != 8 {
				t.Fatalf("math profile %d %s: %s", year, term, w.Body.String())
			}
			if year == 1 {
				for _, q := range quiz.Questions {
					if strings.ContainsAny(q.Expression, "×÷") {
						t.Fatalf("grade1 multiply/divide: %+v", q)
					}
				}
			}
			spec = fixtures[year]
			body := fmt.Sprintf(`{"school_grade":%d,"semester":%q,"difficulty":"standard","count":1}`, year, term)
			w = customRequest(s, "POST", "/api/v1/math/generate", body, "device")
			if w.Code != 200 {
				t.Fatalf("AI profile%d %s: %d %s", year, term, w.Code, w.Body.String())
			}
			if !strings.Contains(prompt, p.Description()) {
				t.Fatalf("AI prompt wrong context %s", prompt)
			}
		}
	}
	spec = curriculum.MathQuestionSpec{Kind: "mul", A: 2, B: 3}
	w := customRequest(s, "POST", "/api/v1/math/generate", `{"school_grade":1,"semester":"first","difficulty":"hard","count":1}`, "device")
	if w.Code != 502 {
		t.Fatalf("AI grade1 accepted multiplication: %d %s", w.Code, w.Body.String())
	}
	spec = curriculum.MathQuestionSpec{Kind: "add", A: 18, B: 7}
	w = customRequest(s, "POST", "/api/v1/math/generate", `{"school_grade":1,"semester":"first","difficulty":"standard","count":1}`, "device")
	if w.Code != 502 {
		t.Fatalf("AI grade1 first exceeded20: %d %s", w.Code, w.Body.String())
	}
	for _, body := range []string{`{"school_grade":10,"count":1}`, `{"school_grade":1,"semester":"spring","count":1}`, `{"school_grade":1,"grade_level":"junior","count":1}`} {
		if w := customRequest(s, "POST", "/api/v1/math/generate", body, "device"); w.Code != 400 {
			t.Fatalf("invalid AI profile %s: %d", body, w.Code)
		}
	}
}

func TestConversationMemoryDoesNotCrossCurriculumProfile(t *testing.T) {
	var memory chatMemory
	_ = memory.SnapshotForProfile("grade_1_first")
	memory.AppendForProfile("grade_1_first", "first-grade question", "answer")
	if len(memory.SnapshotForProfile("grade_1_first")) != 2 {
		t.Fatal("same profile lost conversation")
	}
	if len(memory.SnapshotForProfile("grade_2_first")) != 0 {
		t.Fatal("conversation crossed year")
	}
	memory.AppendForProfile("grade_1_first", "late response", "late answer")
	if len(memory.SnapshotForProfile("grade_2_first")) != 0 {
		t.Fatal("late response crossed profile")
	}
}

func TestHomeworkParsingUsesExplicitProfile(t *testing.T) {
	s, st := customServer(t)
	s.llm = llm.NewClient()
	var prompt string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		prompt = ""
		for _, m := range req.Messages {
			prompt += m.Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"todos":[],"chinese_words":[],"english_words":[]}`}}}})
	}))
	defer upstream.Close()
	if err := st.SetSettings(map[string]string{"deepseek_api_key": "fixture", "deepseek_base_url": upstream.URL}); err != nil {
		t.Fatal(err)
	}
	w := customRequest(s, "POST", "/api/v1/admin/ai/parse-homework", `{"text":"本地合成作业","school_grade":5,"semester":"second","grade_level":"primary_high"}`, "parent")
	if w.Code != 200 || !strings.Contains(prompt, "五年级 · 下学期") || !strings.Contains(w.Body.String(), `"school_grade":5`) {
		t.Fatalf("wrong parser context %d %s %s", w.Code, w.Body.String(), prompt)
	}
	w = customRequest(s, "POST", "/api/v1/admin/ai/parse-homework", `{"text":"本地合成作业","school_grade":11}`, "parent")
	if w.Code != 400 {
		t.Fatalf("invalid homework profile: %d", w.Code)
	}
}
