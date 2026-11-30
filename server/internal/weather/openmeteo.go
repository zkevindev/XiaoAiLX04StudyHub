package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrUnknownPlace = errors.New("place not found")

type Client struct {
	http        *http.Client
	geocoding   string
	forecastURL string
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		geocoding:   "https://geocoding-api.open-meteo.com/v1/search",
		forecastURL: "https://api.open-meteo.com/v1/forecast",
	}
}

func (c *Client) Answer(ctx context.Context, q Question) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()

	var locations struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := c.read(ctx, c.geocoding, url.Values{"name": {q.Place}, "count": {"1"}, "language": {"zh"}}, &locations); err != nil {
		return "", err
	}
	if len(locations.Results) == 0 {
		return "", ErrUnknownPlace
	}
	place := locations.Results[0]
	display := place.Name
	if place.Admin1 != "" && place.Admin1 != place.Name {
		display = place.Admin1 + " " + place.Name
	}

	first, days := int(q.Day), max(1, q.Days)
	if q.Day == Current {
		first = 0
	}
	pastDays := max(0, -first)
	params := url.Values{
		"latitude":      {strconv.FormatFloat(place.Latitude, 'f', 4, 64)},
		"longitude":     {strconv.FormatFloat(place.Longitude, 'f', 4, 64)},
		"timezone":      {"auto"},
		"forecast_days": {strconv.Itoa(max(1, first+days))},
		"current":       {"temperature_2m,weather_code"},
		"daily":         {"weather_code,temperature_2m_min,temperature_2m_max,precipitation_probability_max"},
	}
	if pastDays > 0 {
		params.Set("past_days", strconv.Itoa(pastDays))
	}
	var forecast struct {
		Current struct {
			Time        string   `json:"time"`
			Temperature *float64 `json:"temperature_2m"`
			Code        *int     `json:"weather_code"`
		} `json:"current"`
		Daily struct {
			Dates []string   `json:"time"`
			Min   []*float64 `json:"temperature_2m_min"`
			Max   []*float64 `json:"temperature_2m_max"`
			Codes []*int     `json:"weather_code"`
			Rain  []*int     `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := c.read(ctx, c.forecastURL, params, &forecast); err != nil {
		return "", err
	}
	if q.Day == Current && forecast.Current.Temperature != nil && forecast.Current.Code != nil {
		when := "现在"
		if forecast.Current.Time != "" {
			when = "当地 " + strings.ReplaceAll(forecast.Current.Time, "T", " ")
		}
		return fmt.Sprintf("%s %s，天气%s，气温约 %.0f 摄氏度。", display, when, condition(*forecast.Current.Code), *forecast.Current.Temperature), nil
	}

	daily := forecast.Daily
	lines := make([]string, 0, days)
	for day := first; day < first+days; day++ {
		i := day + pastDays
		if i >= len(daily.Dates) || i >= len(daily.Min) || i >= len(daily.Max) || i >= len(daily.Codes) ||
			daily.Min[i] == nil || daily.Max[i] == nil || daily.Codes[i] == nil {
			return "", errors.New("weather forecast is incomplete")
		}
		kind := "预计"
		if day < 0 {
			kind = "归档预报"
		}
		line := fmt.Sprintf("%s %s，%s%s，最低 %.0f 摄氏度，最高 %.0f 摄氏度。", display, daily.Dates[i], kind, condition(*daily.Codes[i]), *daily.Min[i], *daily.Max[i])
		if day >= 0 && i < len(daily.Rain) && daily.Rain[i] != nil {
			line += fmt.Sprintf("当天最高降水概率 %d%%。", *daily.Rain[i])
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func (c *Client) read(ctx context.Context, endpoint string, params url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("weather HTTP status: %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(out)
}

func condition(code int) string {
	switch code {
	case 0:
		return "晴朗"
	case 1, 2:
		return "晴间多云"
	case 3:
		return "阴天"
	case 45, 48:
		return "有雾"
	case 51, 53, 55, 56, 57:
		return "有毛毛雨"
	case 61, 63, 65, 66, 67, 80, 81, 82:
		return "有雨"
	case 71, 73, 75, 77, 85, 86:
		return "有雪"
	case 95, 96, 99:
		return "有雷阵雨"
	default:
		return "状况待确认"
	}
}
