package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/model/custom"
	salt "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"gorm.io/gorm"
)

const noAnswer = "The minion did not answer."

var errNoMatch = errors.New("no minions matched the target")

// result is what Salt recorded about a job on a minion, or on the master.
type result struct {
	ID      string
	Success bool
	Return  custom.JSON
}

// records are the results of jobs that Salt stored.
type records interface {
	results(ctx context.Context, jid string) ([]result, error)
	// outcomes are the results without what was returned, which can be large.
	outcomes(ctx context.Context, jid string) ([]result, error)
	count(ctx context.Context, jid string) (int64, error)
	job(ctx context.Context, jid string) (found bool, minions []string, err error)
}

type saltReturns struct {
	database *gorm.DB
	table    string
	jids     string
	events   string
}

// results reads what is recorded for a job so far. The column success holds text or a boolean,
// depending on how the tables were created.
func (s saltReturns) results(ctx context.Context, jid string) ([]result, error) {
	return s.read(ctx, jid, `id, `+salt.Succeeded+` AS success, "return"`)
}

func (s saltReturns) outcomes(ctx context.Context, jid string) ([]result, error) {
	return s.read(ctx, jid, `id, `+salt.Succeeded+` AS success`)
}

func (s saltReturns) read(ctx context.Context, jid, columns string) ([]result, error) {
	var found []result
	err := s.database.WithContext(ctx).Table(s.table).Select(columns).
		Where("jid = ?", jid).Order("id").Find(&found).Error
	if err != nil {
		return nil, fmt.Errorf("read the results of job %s: %w", jid, err)
	}
	return found, nil
}

func (s saltReturns) count(ctx context.Context, jid string) (int64, error) {
	var count int64
	err := s.database.WithContext(ctx).Table(s.table).Where("jid = ?", jid).Count(&count).Error
	return count, err
}

// ask runs a command on minions and returns what each of them answered, or nil for those that
// didn't. Salt keeps a request open until it gives up on minions that are down, so this starts a job
// and reads what Salt records. It stops waiting when no further minion has answered for a while.
func (s *Service) ask(ctx context.Context, salt *saltapi.Session, command model.JobCommand, patience time.Duration) (map[string]any, error) {
	started, err := salt.Start(ctx, command)
	if err != nil {
		return nil, err
	}
	answers := make(map[string]any, len(started.Minions))
	if started.JID == "" {
		return answers, nil
	}
	for _, id := range started.Minions {
		answers[id] = nil
	}
	answered, deadline := int64(0), time.Now().Add(patience)
	for answered < int64(len(answers)) && time.Now().Before(deadline) {
		if err := sleep(ctx, s.pollInterval); err != nil {
			return nil, err
		}
		count, err := s.records.count(ctx, started.JID)
		if err != nil {
			// The database can be briefly unavailable.
			s.log.Sugar().Warnf("Failed to count the results of job %s: %v", started.JID, err)
			continue
		}
		if count > answered {
			answered, deadline = count, time.Now().Add(patience)
		}
	}
	found, err := s.records.results(ctx, started.JID)
	if err != nil {
		return nil, err
	}
	for _, result := range found {
		if _, targeted := answers[result.ID]; targeted {
			answers[result.ID] = result.Return.Data
		}
	}
	return answers, nil
}

func sleep(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// onMinions builds a command for the listed minions.
func onMinions(ids []string, function string, args []any, kwargs map[string]any) model.JobCommand {
	return model.JobCommand{Client: "local", Tgt: strings.Join(ids, ","), TgtType: "list", Fun: function, Args: args, Kwargs: kwargs}
}

// object returns a JSON object, or nil for anything else.
func object(value any) map[string]any {
	fields, _ := value.(map[string]any)
	return fields
}

// exitCode returns the exit code in the result of a command, if there is one.
func exitCode(value any) (int, bool) {
	switch code := object(value)["retcode"].(type) {
	case float64:
		return int(code), true
	case json.Number:
		number, err := code.Int64()
		return int(number), err == nil
	}
	return 0, false
}

// runnerSucceeded judges the recorded result of a runner or wheel function, which holds the return
// value with the name of the function and other facts.
func runnerSucceeded(recorded result) bool {
	if !recorded.Success {
		return false
	}
	if fields := object(recorded.Return.Data); fields != nil {
		if success, known := fields["success"].(bool); known && !success {
			return false
		}
		if code, known := exitCode(fields["return"]); known {
			return code == 0
		}
	}
	return true
}

// answerFailed judges a result that Salt returned directly. Such results come without a flag for success.
func answerFailed(value any) bool {
	if answered, ok := value.(bool); ok {
		return !answered
	}
	fields := object(value)
	if code, known := exitCode(fields); known && code != 0 {
		return true
	}
	for _, state := range fields {
		if succeeded, known := object(state)["result"].(bool); known && !succeeded {
			return true
		}
	}
	return false
}

var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// outputOf returns the error output of a command, from the first error on.
func outputOf(value any) string {
	text, _ := value.(string)
	if fields := object(value); fields != nil {
		for _, name := range []string{"stderr", "stdout"} {
			if text, _ = fields[name].(string); text != "" {
				break
			}
		}
	}
	text = strings.TrimSpace(escapes.ReplaceAllString(text, ""))
	if text == "" {
		return "No details."
	}
	// Ansible prints warnings before the error.
	lines := strings.Split(text, "\n")
	if first := slices.IndexFunc(lines, isErrorLine.MatchString); first > 0 {
		lines = lines[first:]
	}
	return strings.Join(lines, "\n")
}

var isErrorLine = regexp.MustCompile(`\bERROR\b`)
