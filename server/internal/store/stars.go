package store

import (
	"fmt"
	"time"
)

func (s *Store) AwardStars(delta int, reason, refKey string) (bool, error) {
	if delta == 0 {
		return false, nil
	}
	if refKey != "" {
		res, err := s.db.Exec(
			`INSERT OR IGNORE INTO star_logs(delta, reason, ref_key) VALUES(?, ?, ?)`,
			delta, reason, refKey,
		)
		if err != nil {
			return false, err
		}
		n, _ := res.RowsAffected()
		return n > 0, nil
	}
	_, err := s.db.Exec(`INSERT INTO star_logs(delta, reason, ref_key) VALUES(?, ?, '')`, delta, reason)
	return err == nil, err
}

func (s *Store) GetStarSummary() (StarSummary, error) {
	var sum StarSummary
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(delta), 0) FROM star_logs`).Scan(&sum.TotalStars)
	if sum.TotalStars < 0 {
		sum.TotalStars = 0
	}
	today := time.Now().Format("2006-01-02")
	_ = s.db.QueryRow(
		`SELECT COALESCE(SUM(delta), 0) FROM star_logs WHERE delta > 0 AND date(created_at, 'localtime') = ?`,
		today,
	).Scan(&sum.TodayStars)

	rows, err := s.db.Query(`SELECT DISTINCT task_date FROM todos WHERE status = 'done' ORDER BY task_date DESC LIMIT 60`)
	if err == nil {
		defer rows.Close()
		doneDates := make(map[string]bool)
		for rows.Next() {
			var d string
			if rows.Scan(&d) == nil {
				doneDates[d] = true
			}
		}
		cur := time.Now()
		if !doneDates[cur.Format("2006-01-02")] {
			cur = cur.AddDate(0, 0, -1)
		}
		for doneDates[cur.Format("2006-01-02")] {
			sum.StreakDays++
			cur = cur.AddDate(0, 0, -1)
		}
	}

	sum.Badges = make([]string, 0)
	if sum.TotalStars >= 1 {
		sum.Badges = append(sum.Badges, "初次打卡")
	}
	if sum.StreakDays >= 3 {
		sum.Badges = append(sum.Badges, "连签3天")
	}
	if sum.StreakDays >= 7 {
		sum.Badges = append(sum.Badges, "自律一周")
	}
	if sum.TotalStars >= 10 {
		sum.Badges = append(sum.Badges, "十星小达人")
	}
	if sum.TotalStars >= 30 {
		sum.Badges = append(sum.Badges, "学习小博士")
	}
	if sum.TodayStars >= 3 {
		sum.Badges = append(sum.Badges, "今日勤奋星")
	}

	rewards, _ := s.ListRewards()
	sum.Rewards = rewards

	logs := make([]StarLog, 0)
	lrows, err := s.db.Query(`SELECT id, delta, reason, datetime(created_at, 'localtime') FROM star_logs ORDER BY id DESC LIMIT 20`)
	if err == nil {
		defer lrows.Close()
		for lrows.Next() {
			var l StarLog
			if lrows.Scan(&l.ID, &l.Delta, &l.Reason, &l.CreatedAt) == nil {
				logs = append(logs, l)
			}
		}
	}
	sum.RecentLogs = logs
	return sum, nil
}

func (s *Store) ListRewards() ([]Reward, error) {
	rows, err := s.db.Query(`SELECT id, title, star_cost, redeemed_count, created_at FROM rewards ORDER BY star_cost ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Reward, 0)
	for rows.Next() {
		var r Reward
		if err := rows.Scan(&r.ID, &r.Title, &r.StarCost, &r.RedeemedCount, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateReward(title string, cost int) (Reward, error) {
	if cost < 1 {
		cost = 5
	}
	res, err := s.db.Exec(`INSERT INTO rewards(title, star_cost) VALUES(?, ?)`, title, cost)
	if err != nil {
		return Reward{}, err
	}
	id, _ := res.LastInsertId()
	return Reward{ID: id, Title: title, StarCost: cost, CreatedAt: time.Now().Format(time.RFC3339)}, nil
}

func (s *Store) DeleteReward(id int64) error {
	_, err := s.db.Exec(`DELETE FROM rewards WHERE id = ?`, id)
	return err
}

func (s *Store) RedeemReward(id int64) (Reward, error) {
	var r Reward
	err := s.db.QueryRow(`SELECT id, title, star_cost, redeemed_count, created_at FROM rewards WHERE id = ?`, id).
		Scan(&r.ID, &r.Title, &r.StarCost, &r.RedeemedCount, &r.CreatedAt)
	if err != nil {
		return r, err
	}
	var total int
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(delta), 0) FROM star_logs`).Scan(&total)
	if total < r.StarCost {
		return r, fmt.Errorf("星星还不够哦（当前 %d 颗，需要 %d 颗）", total, r.StarCost)
	}
	if _, err := s.db.Exec(`INSERT INTO star_logs(delta, reason, ref_key) VALUES(?, ?, '')`, -r.StarCost, "兑换心愿："+r.Title); err != nil {
		return r, err
	}
	if _, err := s.db.Exec(`UPDATE rewards SET redeemed_count = redeemed_count + 1 WHERE id = ?`, id); err != nil {
		return r, err
	}
	r.RedeemedCount++
	return r, nil
}
