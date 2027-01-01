//go:build integration

package runs

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/gitreport"
	"github.com/PaulChristophel/agartha/server/gitsource"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/stretchr/testify/require"
)

// gitServer remembers the marks on its commits.
type gitServer struct {
	queueTest
	service  *Service
	report   model.GitReport
	mutex    sync.Mutex
	marks    []string
	links    []string
	answered int
}

func newGitServer(t *testing.T) *gitServer {
	git := &gitServer{queueTest: newQueueTest(t), answered: http.StatusCreated}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		git.mutex.Lock()
		defer git.mutex.Unlock()
		if git.answered == http.StatusCreated {
			var mark map[string]string
			_ = json.NewDecoder(request.Body).Decode(&mark)
			_, commit, _ := strings.Cut(request.URL.Path, "/statuses/")
			git.marks = append(git.marks, strings.Join([]string{commit[:1], mark["context"], mark["state"], mark["description"]}, "|"))
			git.links = append(git.links, mark["target_url"])
		}
		w.WriteHeader(git.answered)
	}))
	t.Cleanup(server.Close)
	box := credentials.NewBox(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	sealed, err := box.Seal(model.CredentialGitToken, credentials.Secret{Token: "the-token"})
	require.NoError(t, err)
	credential := model.Credential{Name: "Statuses", Kind: model.CredentialGitToken, UserID: git.user.ID, Names: []string{}, Secret: sealed}
	require.NoError(t, git.database.Omit("User", "Type").Create(&credential).Error)
	git.service = git.server()
	git.service.notifier = notify.New(config.NotificationOptions{URL: "https://agartha.example.com/"})
	git.service.Reporter = gitreport.NewWithTransport(git.database, box, gitsource.NewHosts([]string{strings.TrimPrefix(server.URL, "https://")}), server.Client().Transport)
	git.report = model.GitReport{Server: model.GitHub, URL: server.URL + "/Team/plays", CredentialID: credential.ID}
	return git
}

func (g *gitServer) hook(job model.JobTemplate) model.JobSchedule {
	schedule := model.JobSchedule{
		JobID: job.ID, UserID: g.user.ID, TimeZone: "UTC", Enabled: true, TimeLimit: 5, Notify: model.NotifyNever, Channels: []string{},
		Webhook: &model.Webhook{Event: model.WebhookPush}, Report: &g.report,
	}
	require.NoError(g, g.database.Omit("Job", "User").Create(&schedule).Error)
	schedule.Job = job
	return schedule
}

func (g *gitServer) push(schedule model.JobSchedule, commit string) model.JobRun {
	run, err := g.service.Trigger(g.Context(), schedule, map[string]string{"commit": strings.Repeat(commit, 40), "branch": "main", "repository": "team/plays"})
	require.NoError(g, err)
	return run
}

// send makes all reports due and returns the new marks.
func (g *gitServer) send() []string {
	require.NoError(g, g.database.Exec("UPDATE job_runs SET report_due = now() - interval '1 second' WHERE report_due IS NOT NULL").Error)
	_, err := g.service.sendReports(g.Context())
	require.NoError(g, err)
	g.mutex.Lock()
	defer g.mutex.Unlock()
	marks := g.marks
	g.marks = nil
	return marks
}

func (g *gitServer) answer(status int) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.answered = status
}

func TestReportsRunToGit(t *testing.T) {
	git := newGitServer(t)
	run := git.push(git.hook(git.job(model.OverlapAllow)), "a")
	run = git.atSalt(run.ID)
	require.Equal(t, []string{"a|agartha/Ping allow|pending|Runs"}, git.send())
	require.Equal(t, "https://agartha.example.com/job/"+run.JID, git.links[0])
	// Nothing changed.
	require.Empty(t, git.send())
	require.NotNil(t, git.load(run.ID).ReportDue)
	git.end(git.service, run.ID)
	require.Equal(t, []string{"a|agartha/Ping allow|success|Succeeded on 1 minion"}, git.send())
	require.Nil(t, git.load(run.ID).ReportDue)
}

func TestNewestRunDecidesAboutCommit(t *testing.T) {
	git := newGitServer(t)
	job := git.job(model.OverlapAllow)
	schedule, other := git.hook(job), git.hook(job)
	first := git.push(schedule, "a")
	git.atSalt(first.ID)
	// The commit came to another branch too, while the first run goes on.
	missed := git.push(schedule, "a")
	require.Equal(t, model.RunMissed, missed.State)
	require.Equal(t, []string{"a|agartha/Ping allow|pending|Runs"}, git.send())
	// Another commit is missed for real.
	require.Equal(t, model.RunMissed, git.push(schedule, "b").State)
	require.Equal(t, []string{"b|agartha/Ping allow|error|Didn't run"}, git.send())

	second := git.push(other, "a")
	git.atSalt(second.ID)
	git.end(git.service, first.ID)
	require.Equal(t, []string{"a|agartha/Ping allow|pending|Runs"}, git.send())
	require.Nil(t, git.load(first.ID).ReportDue)
	git.end(git.service, second.ID)
	require.Equal(t, []string{"a|agartha/Ping allow|success|Succeeded on 1 minion"}, git.send())
}

func TestReportsAgainAfterOutage(t *testing.T) {
	git := newGitServer(t)
	run := git.push(git.hook(git.job(model.OverlapAllow)), "a")
	git.atSalt(run.ID)
	git.answer(http.StatusBadGateway)
	require.Empty(t, git.send())
	require.Empty(t, git.send())
	failed := git.load(run.ID)
	require.Contains(t, failed.ReportError, "status 502")
	require.Equal(t, 2, failed.ReportTries)
	require.WithinDuration(t, time.Now().Add(2*firstRetry), *failed.ReportDue, 10*time.Second)
	git.end(git.service, run.ID)
	git.answer(http.StatusCreated)
	// Only the last state counts.
	require.Equal(t, []string{"a|agartha/Ping allow|success|Succeeded on 1 minion"}, git.send())
	require.Empty(t, git.load(run.ID).ReportError)

	// It gives up a day after the end.
	run = git.push(git.hook(git.job(model.OverlapAllow)), "b")
	git.end(git.service, run.ID)
	git.answer(http.StatusBadGateway)
	require.NoError(t, git.database.Exec("UPDATE job_runs SET finished_at = now() - interval '25 hours' WHERE id = ?", run.ID).Error)
	git.send()
	require.Nil(t, git.load(run.ID).ReportDue)
}

func TestRefusedReportWaitsForNextState(t *testing.T) {
	git := newGitServer(t)
	run := git.push(git.hook(git.job(model.OverlapAllow)), "a")
	git.atSalt(run.ID)
	git.answer(http.StatusForbidden)
	git.send()
	require.Contains(t, git.load(run.ID).ReportError, "may write commit statuses")
	git.answer(http.StatusCreated)
	require.Empty(t, git.send())
	git.end(git.service, run.ID)
	require.Len(t, git.send(), 1)
	require.Empty(t, git.load(run.ID).ReportError)
}

func TestReportNeedsRepositoryAndToken(t *testing.T) {
	git := newGitServer(t)
	schedule := git.hook(git.job(model.OverlapAllow))
	run, err := git.service.Trigger(t.Context(), schedule, map[string]string{"commit": strings.Repeat("a", 40), "branch": "main", "repository": "fork/plays"})
	require.NoError(t, err)
	require.Nil(t, run.ReportDue)
	require.Contains(t, run.ReportError, "another repository")
	git.end(git.service, run.ID)
	require.Empty(t, git.send())
	// Whoever runs the schedule by hand knows no commit.
	run, err = git.service.StartSchedule(t.Context(), schedule, "By hand", ByHand)
	require.NoError(t, err)
	require.Nil(t, run.Report)
	git.end(git.service, run.ID)

	// The credential may be gone, or someone else's.
	require.NoError(t, git.database.Exec("DELETE FROM credentials").Error)
	run = git.push(schedule, "b")
	git.end(git.service, run.ID)
	require.Empty(t, git.send())
	failed := git.load(run.ID)
	require.Contains(t, failed.ReportError, "The credential")
	require.Nil(t, failed.ReportDue)
	problem, err := git.service.Reporter.Validate(t.Context(), git.user, git.report)
	require.NoError(t, err)
	require.Contains(t, problem, "The credential")
}
