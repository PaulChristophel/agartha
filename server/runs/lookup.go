package runs

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/credentials"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
)

const (
	// LookupLimit is how long a lookup may take. The plugin has five minutes of it.
	LookupLimit = 8 * time.Minute
	// maxInventory is how large the inventory of a plugin may be.
	maxInventory = 16 << 20
)

// Lookup is an inventory plugin of Ansible that a runner runs to find devices.
type Lookup struct {
	Runner string
	// Plugin is its name, File what its configuration must be called, and Config the configuration.
	Plugin, File, Config string
	// Keep has patterns for the names of variables to keep, besides those of Ansible.
	Keep []string
	// Credentials become environment variables, which is how plugins expect secrets.
	Credentials []uint
}

// Found is what a plugin found.
type Found struct {
	// Inventory is in the format of ansible-inventory --list.
	Inventory []byte
	// LeftOut names the variables that hold passwords.
	LeftOut []string
}

func (s *Service) launchLookup(ctx context.Context, user model.AuthUser, lookup Lookup, signIn func(context.Context) (session, func(), error)) (launch, error) {
	bundle, err := credentials.Prepare(ctx, s.database, s.credentials, user, lookup.Credentials)
	if err != nil {
		return launch{}, fmt.Errorf("credentials: %w", err)
	}
	if bundle.PrivateKey != "" || bundle.VaultPassword != "" || len(bundle.Login) > 0 {
		return launch{}, errors.New("credentials: an inventory plugin only takes secret variables, tokens and custom credentials")
	}
	signedIn, end, err := signIn(ctx)
	if err != nil {
		return launch{}, err
	}
	defer end()
	keep := lookup.Keep
	if len(keep) == 0 {
		keep = []string{"*"}
	}
	input := programInput(playbooks.Detail{}, model.PlaybookJob{}, map[string]any{})
	input["lookup"] = map[string]any{"file": lookup.File, "config": lookup.Config, "keep": keep}
	return s.startProgram(ctx, signedIn.salt, lookup.Runner, "inventory lookup", "", input, bundle)
}

// LookUp runs a plugin with the rights that the user has now, and waits for what it finds.
func (s *Service) LookUp(ctx context.Context, user model.AuthUser, lookup Lookup) (Found, error) {
	ctx, cancel := context.WithTimeout(ctx, LookupLimit)
	defer cancel()
	started, err := s.launchLookup(ctx, user, lookup, s.signInAs(user))
	if err != nil {
		return Found{}, err
	}
	if started.jid == "" {
		return Found{}, launchProblem(started.problems)
	}
	answer, err := s.wait(ctx, started.jid)
	if err != nil {
		if started.secrets != "" {
			s.removeSecrets(model.JobRun{UserID: user.ID, Secrets: started.secrets, Minions: started.minions})
		}
		return Found{}, err
	}
	return readFound(answer)
}

func launchProblem(problems []model.RunProblem) error {
	if len(problems) == 0 {
		return errNoMatch
	}
	return errors.New(strings.TrimSuffix(problems[0].Message, "."))
}

// wait returns what the only minion of a job answered.
func (s *Service) wait(ctx context.Context, jid string) (any, error) {
	for {
		if sleep(ctx, s.pollInterval) != nil {
			return nil, errors.New("the runner didn't answer in time")
		}
		found, err := s.records.results(ctx, jid)
		switch {
		case err != nil && ctx.Err() == nil:
			// The database can be briefly unavailable.
			s.log.Sugar().Warnf("Failed to read the results of job %s: %v", jid, err)
		case len(found) > 0:
			return found[0].Return.Data, nil
		}
	}
}

// LookupResult returns what a lookup of the user found that Start began, and whether it is done.
func (s *Service) LookupResult(ctx context.Context, user model.AuthUser, id uint) (Found, bool, error) {
	var run model.JobRun
	err := s.database.WithContext(ctx).Where("user_id = ? AND name = ?", user.ID, LookupName).First(&run, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Found{}, false, errors.New("there is no such lookup")
	}
	if err != nil {
		return Found{}, false, fmt.Errorf("load the lookup: %w", err)
	}
	if run.JID == "" {
		if run.State != model.RunFailed {
			return Found{}, false, nil
		}
		if len(run.Problems) > 0 {
			return Found{}, false, launchProblem(run.Problems)
		}
		return Found{}, false, errors.New(strings.TrimSuffix(run.Message, "."))
	}
	found, err := s.records.results(ctx, run.JID)
	if err != nil {
		return Found{}, false, fmt.Errorf("read the result: %w", err)
	}
	if len(found) == 0 {
		if time.Since(run.CreatedAt) > LookupLimit {
			return Found{}, false, errors.New("the runner didn't answer in time")
		}
		return Found{}, false, nil
	}
	read, err := readFound(found[0].Return.Data)
	return read, err == nil, err
}

// LookupName is what the runs of lookups are called.
const LookupName = "Inventory lookup"

// readFound reads what program.py printed.
func readFound(answer any) (Found, error) {
	fields := object(answer)
	if code, ok := exitCode(answer); !ok || code != 0 {
		message, _ := fields["stderr"].(string)
		if message = strings.TrimSpace(message); message == "" {
			message = outputOf(answer)
		}
		return Found{}, fmt.Errorf("the runner can't look the devices up: %s", strings.TrimSuffix(message, "."))
	}
	printed, _ := fields["stdout"].(string)
	var result struct {
		Inventory []byte   `json:"inventory"`
		LeftOut   []string `json:"left_out"`
	}
	if err := json.Unmarshal([]byte(printed), &result); err != nil {
		return Found{}, errors.New("the answer of the runner can't be read")
	}
	reader, err := gzip.NewReader(bytes.NewReader(result.Inventory))
	if err != nil {
		return Found{}, errors.New("the answer of the runner can't be read")
	}
	inventory, err := io.ReadAll(io.LimitReader(reader, maxInventory+1))
	switch {
	case err != nil:
		return Found{}, errors.New("the answer of the runner can't be read")
	case len(inventory) > maxInventory:
		return Found{}, errors.New("the plugin found too much: keep fewer variables, or filter the devices")
	}
	return Found{Inventory: inventory, LeftOut: result.LeftOut}, nil
}
