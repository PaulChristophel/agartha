package runs

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// secretsDir is where a run's credentials are on the minions, until the run ends.
func secretsDir(delivery string) string {
	return folder + "/secrets-" + delivery
}

// stateSucceeded tells whether all states of a state.single answer succeeded.
func stateSucceeded(answer any) bool {
	states := object(answer)
	if len(states) == 0 {
		return false
	}
	for _, state := range states {
		if succeeded, _ := object(state)["result"].(bool); !succeeded {
			return false
		}
	}
	return true
}

// stateProblem returns why a state of a state.single answer failed, or an empty text.
func stateProblem(answer any) string {
	for _, state := range object(answer) {
		fields := object(state)
		comment, _ := fields["comment"].(string)
		if succeeded, _ := fields["result"].(bool); succeeded || comment == "" {
			continue
		}
		if strings.HasPrefix(comment, "Pillar "+credentials.PillarKey+":") {
			return "The minion got no credentials from the Salt master. The master needs the agartha ext_pillar, and its agartha.delivery_key must be the same as credentials.delivery_key of Agartha. Its log tells more."
		}
		return comment
	}
	return ""
}

// deliverToMinions writes the credentials on the minions. They take them from their pillar, so
// that no job, return or event holds them. It returns the minions that have them and the options
// that tell Ansible where they are. Direct runs use ansible.playbooks of Salt, which reads the files
// where they are and can't set environment variables; the others use program.py.
func (c *copying) deliverToMinions(ctx context.Context, bundle credentials.Bundle, minions []string, direct bool) ([]string, string, map[string]any, error) {
	var dirOf func(string) string
	if direct {
		if len(bundle.Environment) > 0 {
			return nil, "", nil, errors.New("a credential sets environment variables, which only runs from the master or a runner can use")
		}
		dirOf = secretsDir
	}
	s := c.service
	delivery, payload, err := s.credentials.Deliver(ctx, s.database, bundle, minions, dirOf)
	if err != nil {
		return nil, "", nil, err
	}
	withdrawn := false
	withdraw := func() {
		if withdrawn {
			return
		}
		withdrawn = true
		s.report("withdraw credentials", credentials.Withdraw(context.WithoutCancel(ctx), s.database, delivery))
	}
	defer withdraw()

	ready, err := c.step(ctx, onMinions(minions, "saltutil.refresh_pillar", nil, map[string]any{"wait": true}), nextAnswer,
		func(answer any) bool { return answer == true })
	if err != nil {
		return nil, "", nil, err
	}
	dir := secretsDir(delivery)
	for _, file := range slices.Sorted(maps.Keys(payload)) {
		if len(ready) == 0 {
			break
		}
		ready, err = c.step(ctx, onMinions(ready, "state.single", []any{"file.managed"}, map[string]any{
			"name": dir + "/" + file, "contents_pillar": credentials.PillarKey + ":" + delivery + ":" + file,
			"mode": "0600", "dir_mode": "0700", "makedirs": true, "show_changes": false,
		}), nextAnswer, stateSucceeded)
		if err != nil {
			return nil, "", nil, err
		}
	}
	// The pillar of the minions, and the cache of the master, forget the credentials at the next refresh.
	withdraw()
	if _, err := c.salt.Start(context.WithoutCancel(ctx), onMinions(minions, "saltutil.refresh_pillar", nil, nil)); err != nil {
		s.log.Warn("Failed to refresh the pillar after delivering credentials", zap.Error(err))
	}
	options := map[string]any{}
	if _, ok := payload[credentials.VaultFile]; ok {
		options["vault_password_file"] = dir + "/" + credentials.VaultFile
	}
	if _, ok := payload[credentials.KeyFile]; ok {
		// Only SSH connections read it. The user is a variable instead of --user, which would also
		// change the user of other connections, such as Agartha's through Salt.
		options["private_key"] = dir + "/" + credentials.KeyFile
	}
	if _, ok := payload[credentials.VariablesFile]; ok {
		// After the other variables, so that the credentials win.
		options["extra_vars"] = "@" + dir + "/" + credentials.VariablesFile
	}
	return ready, dir, options, nil
}

// removeSecrets deletes the credentials of a run from its minions once it ended.
func (s *Service) removeSecrets(run model.JobRun) {
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout*3)
	defer cancel()
	var user model.AuthUser
	if err := s.database.WithContext(ctx).First(&user, run.UserID).Error; err != nil {
		s.report("load the user of a run", err)
		return
	}
	signedIn, end, err := s.signInAs(user)(ctx)
	if err != nil {
		s.log.Warn("Failed to sign in to remove credentials from minions", zap.Uint("run", run.ID), zap.Error(err))
		return
	}
	defer end()
	if _, err := signedIn.salt.Start(ctx, onMinions(run.Minions, "file.remove", []any{run.Secrets}, nil)); err != nil {
		s.log.Warn("Failed to remove credentials from minions", zap.Uint("run", run.ID), zap.Error(err))
	}
}

// CheckCredentials tells whether the user may use the credentials of a playbook, for the pages to
// refuse a run or saved job before it starts.
func CheckCredentials(ctx context.Context, database *gorm.DB, user model.AuthUser, job *model.PlaybookJob) (string, error) {
	if job == nil || len(job.Credentials) == 0 {
		return "", nil
	}
	if _, err := credentials.Usable(ctx, database, user, job.Credentials); err != nil {
		if errors.Is(err, credentials.ErrMissing) {
			return sentence(err), nil
		}
		return "", err
	}
	return "", nil
}
