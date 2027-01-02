package runs

import (
	"context"
	"fmt"
	"maps"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"go.uber.org/zap"
)

const (
	// restartLimit is how long salt-ssh may take to restart minions. It works on 25 at once by default.
	restartLimit = 5 * time.Minute
	// returnLimit is how long restarted minions may take to answer.
	returnLimit = 90 * time.Second
	// returnAnswer is for one of the pings in that time. A minion that starts later misses the ping.
	returnAnswer = 10 * time.Second
)

// answering returns the minions of a playbook that answer, and the others with the reason. If the job
// says so, it restarts those that don't answer first, and also returns where that helped.
func (s *Service) answering(ctx context.Context, salt *saltapi.Session, job model.PlaybookJob) ([]string, []model.RunProblem, []model.RecoveredMinion, error) {
	answers, err := s.ask(ctx, salt, model.JobCommand{Client: "local", Tgt: job.Tgt, TgtType: job.TgtType, Fun: "test.ping"}, firstAnswer)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(answers) == 0 {
		return nil, nil, nil, errNoMatch
	}
	reasons, restarted := map[string]string{}, []string{}
	if silent := silentOf(answers); job.RestartSilent && len(silent) > 0 {
		if restarted, reasons, err = s.restartMinions(ctx, salt, silent); err != nil {
			return nil, nil, nil, err
		}
		if err := s.awaitMinions(ctx, salt, restarted, answers); err != nil {
			return nil, nil, nil, err
		}
	}
	var recovered []model.RecoveredMinion
	for _, id := range restarted {
		if answers[id] == true {
			recovered = append(recovered, model.RecoveredMinion{Minion: id, How: model.RecoveredByRestart})
		}
	}
	ready, problems := []string{}, []model.RunProblem{}
	for _, id := range sortedKeys(answers) {
		switch reason := reasons[id]; {
		case answers[id] == true:
			ready = append(ready, id)
		case reason != "":
			problems = append(problems, model.RunProblem{Minion: id, Message: reason})
		default:
			problems = append(problems, model.RunProblem{Minion: id, Message: noAnswer})
		}
	}
	return ready, problems, recovered, nil
}

func silentOf(answers map[string]any) []string {
	silent := []string{}
	for _, id := range sortedKeys(answers) {
		if answers[id] != true {
			silent = append(silent, id)
		}
	}
	return silent
}

// restartMinions restarts the Salt minion on machines through salt-ssh, for which Salt checks the
// permissions of the user. It returns where that worked, and what to say about each machine if it
// still doesn't answer. Only the end of the run is an error.
func (s *Service) restartMinions(ctx context.Context, salt *saltapi.Session, minions []string) ([]string, map[string]string, error) {
	command := onMinions(minions, "service.restart", []any{"salt-minion"}, nil)
	command.Client = "ssh"
	limited, cancel := context.WithTimeout(ctx, restartLimit)
	defer cancel()
	s.log.Info("Restart minions that don't answer", zap.Strings("minions", minions))
	returned, err := salt.Call(limited, command)
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	answers, restarted, reasons := map[string]any{}, []string{}, map[string]string{}
	for _, item := range returned {
		maps.Copy(answers, object(item))
	}
	for _, id := range minions {
		answer, found := answers[id]
		switch {
		case err != nil && limited.Err() != nil:
			reasons[id] = fmt.Sprintf("The minion did not answer, and salt-ssh didn't finish restarting it within %s.", span(restartLimit))
		case err != nil && !saltapi.NotStarted(err):
			// Salt answers with nothing but an error if its roster has none of the minions.
			reasons[id] = "The minion did not answer, and salt-ssh can't restart it: " + sentence(err) + " Check that the roster of the Salt master has the minion. The log of salt-api tells more."
		case err != nil:
			reasons[id] = "The minion did not answer, and salt-ssh can't restart it: " + sentence(err)
		case !found:
			reasons[id] = "The minion did not answer, and salt-ssh can't restart it, because the roster of the Salt master doesn't have it."
		case answer == true || object(answer)["return"] == true:
			restarted = append(restarted, id)
			reasons[id] = "The minion did not answer, not even after a restart."
		default:
			reasons[id] = "The minion did not answer, and salt-ssh can't restart it: " + restartProblem(answer)
		}
	}
	return restarted, reasons, nil
}

// restartProblem reads why salt-ssh failed on a machine.
func restartProblem(answer any) string {
	if text, ok := answer.(string); ok && text != "" {
		return text
	}
	fields := object(answer)
	for _, name := range []string{"stderr", "return", "_error", "stdout"} {
		if text, ok := fields[name].(string); ok && text != "" {
			return text
		}
	}
	return "the service salt-minion didn't restart."
}

// awaitMinions pings restarted minions until they answer or the time is up, and notes who did.
func (s *Service) awaitMinions(ctx context.Context, salt *saltapi.Session, minions []string, answers map[string]any) error {
	for deadline := time.Now().Add(returnLimit); len(minions) > 0 && time.Now().Before(deadline); {
		if err := sleep(ctx, s.pollInterval); err != nil {
			return err
		}
		found, err := s.ask(ctx, salt, onMinions(minions, "test.ping", nil, nil), returnAnswer)
		if err != nil {
			return err
		}
		waiting := []string{}
		for _, id := range minions {
			if answers[id] = found[id]; found[id] != true {
				waiting = append(waiting, id)
			}
		}
		minions = waiting
	}
	return nil
}
