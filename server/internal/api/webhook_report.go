package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/xiaoailx04/studyhub/internal/store"
)

type DailyReport struct {
	Date               string          `json:"date"`
	ProfileLabel       string          `json:"profile_label"`
	DevicesOnline      int             `json:"devices_online"`
	TodoTotal          int             `json:"todo_total"`
	TodoDone           int             `json:"todo_done"`
	TodoPending        int             `json:"todo_pending"`
	Todos              []store.Todo    `json:"todos"`
	StarsTotal         int             `json:"stars_total"`
	StarsToday         int             `json:"stars_today"`
	StreakDays         int             `json:"streak_days"`
	UnreviewedMistakes int             `json:"unreviewed_mistakes"`
	Mistakes           []store.Mistake `json:"mistakes"`
	Title              string          `json:"title"`
	Text               string          `json:"text"`
}

func (s *Server) buildDailyReport(date string) DailyReport {
	return s.buildDailyReportForChild(1, date)
}

func (s *Server) buildDailyReportForChild(profileID int64, date string) DailyReport {
	if profileID <= 0 {
		profileID = 1
	}
	if strings.TrimSpace(date) == "" {
		date = time.Now().Format("2006-01-02")
	}
	cp, err := s.store.GetChildProfile(profileID)
	profile := s.currentProfile()
	childTag := ""
	if err == nil && cp.ID > 1 {
		profile = cp.CurriculumProfile()
		childTag = " · " + cp.Name
	} else if err == nil && cp.Name != "" && cp.Name != "默认宝贝" {
		childTag = " · " + cp.Name
	}
	todos, _ := s.store.ListTodosForChild(profileID, date)
	mistakes, _ := s.store.ListUnreviewedMistakesForChild(profileID, profile, 10)
	mistakeCount := s.store.CountUnreviewedMistakesForChild(profileID, profile)
	stars, _ := s.store.GetStarSummaryForChild(profileID)

	done := 0
	var doneLines, pendingLines []string
	for _, t := range todos {
		if t.Status == "done" {
			done++
			doneLines = append(doneLines, "  ✅ "+t.Title)
		} else {
			pendingLines = append(pendingLines, "  ⏳ "+t.Title)
		}
	}
	pending := len(todos) - done

	title := fmt.Sprintf("LX04 学习日报%s（%s）", childTag, date)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("阶段：%s | 音箱在线：%d 台\n", profile.Description(), s.hub.Count()))
	b.WriteString(fmt.Sprintf("今日作业：已完成 %d / %d 项", done, len(todos)))
	if len(todos) > 0 && pending == 0 {
		b.WriteString("（全部通关！）")
	}
	b.WriteString("\n")
	if len(doneLines) > 0 {
		b.WriteString(strings.Join(doneLines, "\n") + "\n")
	}
	if len(pendingLines) > 0 {
		b.WriteString(strings.Join(pendingLines, "\n") + "\n")
	}
	if len(todos) == 0 {
		b.WriteString("  （今日暂未下发作业）\n")
	}
	b.WriteString(fmt.Sprintf("星星罐：共 %d 颗（今日 +%d 颗 · 连续打卡 %d 天）\n", stars.TotalStars, stars.TodayStars, stars.StreakDays))
	b.WriteString(fmt.Sprintf("待复习错题：%d 题", mistakeCount))
	if len(mistakes) > 0 {
		b.WriteString("\n")
		limit := len(mistakes)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			m := mistakes[i]
			subj := "数学"
			if m.Subject == "chinese" {
				subj = "语文"
			} else if m.Subject == "english" {
				subj = "英语"
			}
			b.WriteString(fmt.Sprintf("  • [%s] %s（正解：%s）\n", subj, m.Question, m.CorrectAnswer))
		}
	}

	return DailyReport{
		Date:               date,
		ProfileLabel:       profile.Description(),
		DevicesOnline:      s.hub.Count(),
		TodoTotal:          len(todos),
		TodoDone:           done,
		TodoPending:        pending,
		Todos:              todos,
		StarsTotal:         stars.TotalStars,
		StarsToday:         stars.TodayStars,
		StreakDays:         stars.StreakDays,
		UnreviewedMistakes: mistakeCount,
		Mistakes:           mistakes,
		Title:              title,
		Text:               strings.TrimSpace(b.String()),
	}
}

func validateWebhookURL(raw string) (string, error) {
	uStr := strings.TrimSpace(raw)
	if uStr == "" {
		return "", fmt.Errorf("请先填写 Webhook 推送地址")
	}
	u, err := url.Parse(uStr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("Webhook 地址必须以 http:// 或 https:// 开头")
	}
	return uStr, nil
}

func buildWebhookPayload(webhookURL string, report DailyReport) map[string]any {
	lower := strings.ToLower(webhookURL)
	fullText := report.Title + "\n\n" + report.Text
	switch {
	case strings.Contains(lower, "open.feishu.cn") || strings.Contains(lower, "open.larksuite.com"):
		return map[string]any{
			"msg_type": "text",
			"content":  map[string]any{"text": fullText},
		}
	case strings.Contains(lower, "oapi.dingtalk.com"):
		return map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"title": report.Title,
				"text":  "### " + report.Title + "\n\n" + strings.ReplaceAll(report.Text, "\n", "\n\n"),
			},
		}
	case strings.Contains(lower, "qyapi.weixin.qq.com"):
		return map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"content": "**" + report.Title + "**\n" + report.Text,
			},
		}
	case strings.Contains(lower, "api.day.app"):
		return map[string]any{
			"title": report.Title,
			"body":  report.Text,
			"group": "LX04StudyHub",
		}
	default:
		// Compatible with Octop / generic HTTP webhook receivers.
		return map[string]any{
			"event":   "daily_report",
			"date":    report.Date,
			"title":   report.Title,
			"text":    fullText,
			"content": report.Text,
			"report":  report,
		}
	}
}

func sendWebhookNotification(ctx context.Context, webhookURL string, report DailyReport) error {
	cleanURL, err := validateWebhookURL(webhookURL)
	if err != nil {
		return err
	}
	bodyBytes, err := json.Marshal(buildWebhookPayload(cleanURL, report))
	if err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, cleanURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("推送请求失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Webhook 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return nil
}

func (s *Server) handleAdminDailyReport(w http.ResponseWriter, r *http.Request) {
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date != "" {
		if _, err := time.Parse("2006-01-02", date); err != nil {
			writeError(w, 400, "日期格式请使用 YYYY-MM-DD")
			return
		}
	}
	pid := s.resolveRequestChildProfileID(r)
	writeJSON(w, 200, s.buildDailyReportForChild(pid, date))
}

func (s *Server) handleAdminTestReportWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WebhookURL string `json:"webhook_url"`
		Date       string `json:"date"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	targetURL := strings.TrimSpace(req.WebhookURL)
	if targetURL == "" {
		targetURL = strings.TrimSpace(s.store.GetSetting("report_webhook_url"))
	}
	report := s.buildDailyReport(req.Date)
	if err := sendWebhookNotification(r.Context(), targetURL, report); err != nil {
		writeError(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "report": report})
}

// StartReportScheduler checks every 30s whether the daily parent study report
// should be pushed to the configured Webhook URL.
func (s *Server) StartReportScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.maybePushScheduledReport(ctx, now)
			}
		}
	}()
}

func (s *Server) maybePushScheduledReport(ctx context.Context, now time.Time) {
	if s.store.GetSetting("report_push_enabled") != "true" {
		return
	}
	webhookURL := strings.TrimSpace(s.store.GetSetting("report_webhook_url"))
	if webhookURL == "" {
		return
	}
	pushTime := strings.TrimSpace(s.store.GetSetting("report_push_time"))
	if pushTime == "" {
		pushTime = "20:30"
	}
	today := now.Format("2006-01-02")
	if s.store.GetSetting("report_last_pushed_date") == today {
		return
	}
	if now.Format("15:04") < pushTime {
		return
	}
	report := s.buildDailyReport(today)
	if err := sendWebhookNotification(ctx, webhookURL, report); err != nil {
		log.Printf("scheduled daily report push failed: %v", err)
		return
	}
	_ = s.store.SetSettings(map[string]string{"report_last_pushed_date": today})
}

// notifyRealtimeEvent asynchronously pushes a real-time child event (reply / all-done / wish redeem)
// to the configured Webhook when report_realtime_events is enabled.
func (s *Server) notifyRealtimeEvent(eventType, title, body string) {
	if s.store.GetSetting("report_realtime_events") != "true" {
		return
	}
	webhookURL := strings.TrimSpace(s.store.GetSetting("report_webhook_url"))
	if webhookURL == "" {
		return
	}
	report := DailyReport{
		Date:  time.Now().Format("2006-01-02"),
		Title: title,
		Text:  body,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := sendWebhookNotification(ctx, webhookURL, report); err != nil {
			log.Printf("realtime webhook notify (%s) failed: %v", eventType, err)
		}
	}()
}

type WeeklyDayStat struct {
	Date  string `json:"date"`
	Total int    `json:"total"`
	Done  int    `json:"done"`
	Rate  int    `json:"rate"`
}

type WeeklyReport struct {
	FromDate           string          `json:"from_date"`
	ThroughDate        string          `json:"through_date"`
	Days               []WeeklyDayStat `json:"days"`
	TotalTodos         int             `json:"total_todos"`
	DoneTodos          int             `json:"done_todos"`
	CompletionRate     int             `json:"completion_rate"`
	BySubject          map[string]int  `json:"by_subject"`
	StarsTotal         int             `json:"stars_total"`
	StreakDays         int             `json:"streak_days"`
	UnreviewedMistakes int             `json:"unreviewed_mistakes"`
}

func (s *Server) handleAdminWeeklyReport(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	cp := s.resolveChildProfile(r)
	days := make([]WeeklyDayStat, 0, 7)
	bySubj := map[string]int{}
	totalAll, doneAll := 0, 0
	for offset := 6; offset >= 0; offset-- {
		d := now.AddDate(0, 0, -offset).Format("2006-01-02")
		todos, _ := s.store.ListTodosForChild(cp.ID, d)
		done := 0
		for _, t := range todos {
			if t.Status == "done" {
				done++
				subj := t.Subject
				if subj == "" {
					subj = "general"
				}
				bySubj[subj]++
			}
		}
		rate := 0
		if len(todos) > 0 {
			rate = done * 100 / len(todos)
		}
		totalAll += len(todos)
		doneAll += done
		days = append(days, WeeklyDayStat{Date: d, Total: len(todos), Done: done, Rate: rate})
	}
	overallRate := 0
	if totalAll > 0 {
		overallRate = doneAll * 100 / totalAll
	}
	stars, _ := s.store.GetStarSummaryForChild(cp.ID)
	p := s.currentProfile()
	if cp.ID > 1 {
		p = cp.CurriculumProfile()
	}
	writeJSON(w, 200, WeeklyReport{
		FromDate:           days[0].Date,
		ThroughDate:        days[len(days)-1].Date,
		Days:               days,
		TotalTodos:         totalAll,
		DoneTodos:          doneAll,
		CompletionRate:     overallRate,
		BySubject:          bySubj,
		StarsTotal:         stars.TotalStars,
		StreakDays:         stars.StreakDays,
		UnreviewedMistakes: s.store.CountUnreviewedMistakesForChild(cp.ID, p),
	})
}
