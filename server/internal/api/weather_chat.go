package api

import (
	"context"
	"errors"
	"strings"

	"github.com/xiaoailx04/studyhub/internal/curriculum"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/weather"
)

type weatherResponder interface {
	Answer(context.Context, weather.Question) (string, error)
}

func weatherQuestion(text string, history []llm.ChatTurn) (weather.Question, bool) {
	query, explicit := weather.ParseQuestion(text)
	var abbreviated bool
	if !explicit {
		query, abbreviated = weather.ParseFollowup(text)
	}
	if query.Place == "" {
		// Use the most recent weather exchange. A change of topic ends it.
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Role != "user" {
				continue
			}
			if previous, ok := weather.ParseQuestion(history[i].Content); ok {
				if explicit || abbreviated {
					query.Place = previous.Place
				} else if previous.Place == "" {
					query = previous
					query.Place = weather.PlaceReply(text)
				}
			} else if _, nextDay := weather.ParseFollowup(history[i].Content); nextDay && (explicit || abbreviated) {
				continue
			} else if (explicit || abbreviated) && i >= 2 && history[i-1].Role == "assistant" && history[i-2].Role == "user" {
				if earlier, ok := weather.ParseQuestion(history[i-2].Content); ok && earlier.Place == "" {
					query.Place = weather.PlaceReply(history[i].Content)
				}
			}
			break
		}
	}
	return query, explicit || query.Place != ""
}

func (s *Server) answerWeather(ctx context.Context, opts llm.Options, text string, history []llm.ChatTurn) (answer, dataSource string, handled bool, err error) {
	query, handled := weatherQuestion(text, history)
	if !handled || strings.TrimSpace(opts.APIKey) == "" {
		return "", "", false, nil
	}
	data := "查询状态：缺少城市。"
	if query.Place != "" {
		data, err = s.weather.Answer(ctx, query)
		switch {
		case errors.Is(err, weather.ErrUnknownPlace):
			data = "查询状态：未找到匹配的城市。"
		case err != nil:
			return "", "", true, errors.New("天气服务暂时不可用，请稍后再试")
		default:
			dataSource = "open-meteo"
		}
	}
	client := s.llm
	if client == nil {
		client = llm.NewClient()
	}
	answer, err = client.WeatherReply(ctx, opts, text, data)
	return answer, dataSource, true, err
}

func (s *Server) answerLearningChat(ctx context.Context, opts llm.Options, p curriculum.Profile, subject string, history []llm.ChatTurn, text string) (answer, dataSource string, err error) {
	if answer, dataSource, handled, err := s.answerWeather(ctx, opts, text, history); handled {
		return answer, dataSource, err
	}
	client := s.llm
	if client == nil {
		client = llm.NewClient()
	}
	answer, err = client.AskWithHistoryForProfile(ctx, opts, p, subject, history, text, s.learningProgressFacts(text))
	return answer, "", err
}
