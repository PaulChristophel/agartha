package runs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestWhoHearsAboutRuns(t *testing.T) {
	id, now := uint(4), time.Now()
	byHand := model.JobRun{ID: 9, Name: "Patch", UserID: 7, SavedJobID: &id, NotifiesJob: true, State: model.RunFailed, Problems: []model.RunProblem{{Minion: "web1", Message: "password=x"}}}
	change := func(change func(*model.JobRun)) model.JobRun {
		run := byHand
		change(&run)
		return run
	}
	const job, schedule = `FROM "job_templates"`, `FROM "job_schedules"`
	for name, test := range map[string]struct {
		run model.JobRun
		// asks is the table that decides, and when its answer.
		asks, when string
		title, url string
	}{
		"never":            {byHand, job, model.NotifyNever, "", ""},
		"before upgrading": {byHand, job, "", "", ""},
		"failure":          {byHand, job, model.NotifyFailure, "Patch failed", "/saved-jobs?runs=4"},
		"with a Salt job":  {change(func(run *model.JobRun) { run.JID = "7" }), job, model.NotifyFailure, "Patch failed", "/job/7"},
		"success is no failure": {
			change(func(run *model.JobRun) { run.State = model.RunSucceeded }), job, model.NotifyFailure, "", "",
		},
		"always": {
			change(func(run *model.JobRun) { run.State = model.RunSucceeded }), job, model.NotifyAlways, "Patch succeeded", "/saved-jobs?runs=4",
		},
		"approval": {
			change(func(run *model.JobRun) {
				run.State, run.WaitingSince, run.Steps = model.RunRunning, &now, []model.RunStep{{}, {Approval: true}}
			}), job, model.NotifyFailure, "Patch waits for your approval", "/rollout/9",
		},
		// The saved job isn't even asked, so nobody gets two messages.
		"schedule": {
			change(func(run *model.JobRun) { run.ScheduleID, run.NotifiesJob = &id, false }), schedule, model.NotifyFailure, "Patch failed", "/schedules?schedule=4",
		},
		"silent schedule": {
			change(func(run *model.JobRun) { run.ScheduleID, run.NotifiesJob = &id, false }), schedule, model.NotifyNever, "", "",
		},
		"deleted schedule": {change(func(run *model.JobRun) { run.NotifiesJob = false }), "", "", "", ""},
		"step":             {change(func(run *model.JobRun) { run.ParentID, run.SavedJobID, run.NotifiesJob = &id, nil, false }), "", "", "", ""},
		"unsaved playbook": {change(func(run *model.JobRun) { run.SavedJobID, run.NotifiesJob = nil, false }), "", "", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			sent := []map[string]any{}
			server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				var message map[string]any
				_ = json.NewDecoder(r.Body).Decode(&message)
				sent = append(sent, message)
			}))
			defer server.Close()
			sqlDB, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = sqlDB.Close() }()
			database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
			require.NoError(t, err)
			if test.asks != "" {
				mock.ExpectQuery(test.asks).WillReturnRows(sqlmock.NewRows([]string{"id", "notify", "channels"}).AddRow(4, test.when, `["ops"]`))
			}
			if test.title != "" {
				mock.ExpectQuery(`FROM "auth_user"`).WithArgs(7, 1).WillReturnRows(sqlmock.NewRows([]string{"id", "email"}).AddRow(7, "me@example.com"))
			}
			service := New(database, config.SaltDBTables{}, config.SaltOptions{}, notify.New(config.NotificationOptions{
				URL: "https://agartha.test", Channels: []config.NotificationChannel{{Name: "ops", Type: config.ChannelWebhook, URL: server.URL}},
			}), zap.NewNop(), nil)
			service.tell(test.run)
			require.NoError(t, mock.ExpectationsWereMet())
			if test.title == "" {
				require.Empty(t, sent)
				return
			}
			require.Len(t, sent, 1)
			require.Equal(t, test.title, sent[0]["title"])
			require.Equal(t, "https://agartha.test"+test.url, sent[0]["url"])
			require.NotContains(t, sent[0]["lines"], "password=x")
		})
	}
}
