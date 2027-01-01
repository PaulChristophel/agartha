package audit

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"
)

// around is how long the ID of a job can differ from the time of its entry. Agartha chooses it right
// after the entry.
const around = time.Minute

// Starters names the users who started jobs through Agartha, as far as it knows. It is for jobs of
// salt-ssh, for which Salt only stores the user that the master runs as.
func Starters(ctx context.Context, database *gorm.DB, jids []string) (map[string]string, error) {
	starters := make(map[string]string, len(jids))
	if len(jids) == 0 {
		return starters, nil
	}
	var rows []struct {
		JID      string `gorm:"column:jid"`
		Username string
	}
	database = database.WithContext(ctx)
	// Runs can wait for long after their entry. They have a planned ID until they end.
	err := database.Raw(`SELECT COALESCE(NULLIF(run.jid, ''), run.planned_jid) AS jid, starter.username
		FROM job_runs AS run JOIN auth_user AS starter ON starter.id = run.user_id
		WHERE run.jid IN ? OR run.planned_jid IN ?`, jids, jids).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read who started runs: %w", err)
	}
	for _, row := range rows {
		starters[row.JID] = row.Username
	}

	var first, last time.Time
	missing := slices.DeleteFunc(slices.Clone(jids), func(jid string) bool {
		_, known := starters[jid]
		at, ok := startOf(jid)
		if known || !ok {
			return true
		}
		if first.IsZero() || at.Before(first) {
			first = at
		}
		if at.After(last) {
			last = at
		}
		return false
	})
	if len(missing) == 0 {
		return starters, nil
	}
	rows = nil
	err = database.Raw(`SELECT job.jid, entry.username FROM audit_log AS entry
		CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(entry.details -> 'jids') = 'array'
			THEN entry.details -> 'jids' ELSE '[]'::jsonb END) AS job(jid)
		WHERE entry.action = 'salt.run' AND entry.created_at BETWEEN ? AND ? AND job.jid IN ?`,
		first.Add(-around), last.Add(around), missing).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read who ran commands: %w", err)
	}
	for _, row := range rows {
		starters[row.JID] = row.Username
	}
	return starters, nil
}

// startOf reads the time, to the second, from the ID of a job.
func startOf(jid string) (time.Time, bool) {
	const layout = "20060102150405"
	if len(jid) < len(layout) {
		return time.Time{}, false
	}
	at, err := time.Parse(layout, jid[:len(layout)])
	return at, err == nil
}
