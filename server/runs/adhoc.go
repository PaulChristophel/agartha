package runs

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/devices"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

// AdHoc is a module to run on the devices of an inventory, as they were when it started.
type AdHoc struct {
	Command model.AdHocCommand
	Devices model.DeviceTarget
}

const maxArgs = 8 << 10

// moduleName is a module such as shell or ansible.builtin.shell.
var moduleName = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*){0,2}$`)

// ValidateAdHoc returns what is wrong with an ad hoc command, or an empty text.
func ValidateAdHoc(command model.AdHocCommand) string {
	switch {
	case command.InventoryID == 0:
		return "A device list is required."
	case !moduleName.MatchString(command.Module):
		return "The module must be a name such as shell or ansible.builtin.ping."
	case len(command.Args) > maxArgs || !utf8.ValidString(command.Args) || strings.ContainsRune(command.Args, 0):
		return fmt.Sprintf("The arguments must be text of at most %d bytes.", maxArgs)
	case !limitPattern.MatchString(command.Limit) || len(command.Limit) > maxLimit:
		return "The limit is no valid host pattern."
	case !environmentName.MatchString(command.Environment):
		return badEnvironment
	case command.Forks < 0 || command.Forks > maxForks:
		return fmt.Sprintf("The forks must be between 1 and %d, or 0 for the default.", maxForks)
	case command.Verbosity < 0 || command.Verbosity > maxVerbosity:
		return fmt.Sprintf("The verbosity must be between 0 and %d.", maxVerbosity)
	}
	return ""
}

// AdHocName names a run of an ad hoc command.
func AdHocName(command model.AdHocCommand) string {
	name := strings.TrimSpace(command.Module + " " + strings.Join(strings.Fields(command.Args), " "))
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:119]) + "…"
	}
	return name
}

// adHocPlaybook is a playbook with the module as its only task. JSON is YAML too.
func adHocPlaybook(command model.AdHocCommand) (string, error) {
	var args any
	if strings.TrimSpace(command.Args) != "" {
		args = command.Args
	}
	play := []map[string]any{{
		"name": "Ad hoc command", "hosts": "all", "gather_facts": false, "become": command.Become,
		"tasks": []map[string]any{{"name": AdHocName(command), command.Module: args}},
	}}
	encoded, err := json.Marshal(play)
	return string(encoded), err
}

func (s *Service) launchAdHoc(ctx context.Context, user model.AuthUser, adHoc AdHoc, signIn func(context.Context) (session, func(), error)) (launch, error) {
	command := adHoc.Command
	content, err := adHocPlaybook(command)
	if err != nil {
		return launch{}, err
	}
	bundle, err := credentials.Prepare(ctx, s.database, s.credentials, user, command.Credentials)
	if err != nil {
		return launch{}, fmt.Errorf("credentials: %w", err)
	}
	signedIn, end, err := signIn(ctx)
	if err != nil {
		return launch{}, err
	}
	defer end()
	target := adHoc.Devices
	job := model.PlaybookJob{
		Place: model.OnRunner, Devices: &target, Limit: command.Limit, Check: command.Check,
		Forks: command.Forks, Verbosity: command.Verbosity, Credentials: command.Credentials,
	}
	input := programInput(playbooks.Detail{Content: content}, job, devices.Inventory(target.List))
	input["host_keys"], input["test"] = devices.HostKeys(target.List), false
	return s.startProgram(ctx, signedIn.salt, target.Runner, "ad hoc command", command.Environment, input, bundle)
}
