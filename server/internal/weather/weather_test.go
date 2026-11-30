package weather

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeatherQuestionDateRanges(t *testing.T) {
	for _, tc := range []struct {
		text string
		want Question
	}{
		{"杭州最近3天的天气", Question{Place: "杭州", Day: DayBeforeYesterday, Days: 3}},
		{"杭州未来三天的天气预报", Question{Place: "杭州", Day: Today, Days: 3}},
		{"杭州过去 ３ 天的气温", Question{Place: "杭州", Day: -3, Days: 3}},
		{"杭州昨天的天气", Question{Place: "杭州", Day: Yesterday}},
		{"杭州今天的天气怎么样", Question{Place: "杭州", Day: Today}},
		{"杭州现在的天气", Question{Place: "杭州", Day: Current}},
	} {
		q, ok := ParseQuestion(tc.text)
		if !ok || q != tc.want {
			t.Errorf("parse %q = %+v, %v; want %+v", tc.text, q, ok, tc.want)
		}
	}
	if q, ok := ParseFollowup("未来三天呢？"); !ok || q != (Question{Day: Today, Days: 3}) {
		t.Fatalf("date-only follow up = %+v, %v", q, ok)
	}
	if _, ok := ParseQuestion("三天天气和气候有什么区别？"); ok {
		t.Fatal("learning question was classified as a weather lookup")
	}
}

func TestOpenMeteoKeepsAllRequestedDatesInOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("name") != "杭州" {
				t.Error("wrong geocoding query")
			}
			io.WriteString(w, `{"results":[{"name":"杭州","admin1":"浙江","latitude":30.27,"longitude":120.16}]}`)
		case "/forecast":
			q := r.URL.Query()
			if q.Get("past_days") != "2" || q.Get("forecast_days") != "1" || q.Get("timezone") != "auto" {
				t.Errorf("incorrect requested date range: %s", r.URL.RawQuery)
			}
			io.WriteString(w, `{"daily":{"time":["2026-11-25","2026-11-26","2026-11-27"],"weather_code":[0,3,61],"temperature_2m_min":[8,9,10],"temperature_2m_max":[18,19,20],"precipitation_probability_max":[33,44,65]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c := &Client{http: server.Client(), geocoding: server.URL + "/search", forecastURL: server.URL + "/forecast"}
	answer, err := c.Answer(context.Background(), Question{Place: "杭州", Day: DayBeforeYesterday, Days: 3})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(answer, "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], "2026-11-25，归档预报晴朗") ||
		!strings.Contains(lines[1], "2026-11-26，归档预报阴天") || !strings.Contains(lines[2], "2026-11-27，预计有雨") ||
		strings.Contains(lines[0], "33%") || !strings.Contains(lines[2], "65%") {
		t.Fatalf("unexpected forecast data: %s", answer)
	}
}
