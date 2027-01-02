package runs

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

var (
	// ansible.playbooks doesn't quote tags, so anything else could add options to its command.
	tagList = regexp.MustCompile(`^(?:[\w.,][\w.,-]*)?$`)
	// Groups become section names in an inventory file, and part of its name.
	groupName = regexp.MustCompile(`^\w[\w.-]*$`)
	// Host patterns of Ansible, without @, which would read a file, and without regular expressions.
	limitPattern = regexp.MustCompile(`^[\w.,:*!&\[\]-]*$`)
	// An environment is a folder on the runner, and a shell script names it.
	environmentName = regexp.MustCompile(`^(?:[A-Za-z0-9][\w.-]{0,63})?$`)
)

const badEnvironment = "The Ansible environment must be a name such as 2.16, of letters, digits, dots, dashes and underscores."

const maxGroupsLength = 200

var targetTypes = []string{"glob", "pcre", "list", "grain", "grain_pcre", "pillar", "pillar_pcre", "range", "compound", "nodegroup", "ipcidr", model.TargetInventory}

const (
	maxCredentials = 10
	// maxForks protects the master and runners: each fork is a Python process of its own.
	maxForks     = 100
	maxVerbosity = 4
	// maxLimit has room for the names of many hosts where a job failed.
	maxLimit = 64 << 10
)

// ValidatePlaybook returns what is wrong with a playbook run, or an empty text.
func ValidatePlaybook(job model.PlaybookJob) string {
	switch {
	case job.PlaybookID == 0:
		return "A playbook is required."
	case job.Version < 0:
		return "The version must be a number, or 0 for the latest."
	case job.Devices != nil || job.Inventory != nil:
		return "Devices and the variables of minions come from an inventory."
	case job.Place == model.OnRunner && job.InventoryID != 0:
		return "A run from a runner takes everything from the inventory that is its target."
	case !slices.Contains([]string{model.OnMinions, model.OnMaster, model.OnRunner}, job.Place):
		return "The place must be minions, master or runner."
	case job.Place == model.OnRunner && job.TgtType != model.TargetInventory:
		return "A run from a runner needs an inventory that lists devices."
	case job.Place == model.OnRunner && len(job.Groups) > 0:
		return "The groups of devices come from their inventory."
	case job.Place != model.OnRunner && job.Limit != "":
		return "Only runs from a runner can have a limit."
	case !limitPattern.MatchString(job.Limit) || len(job.Limit) > maxLimit:
		return "The limit is no valid host pattern."
	case job.Place != model.OnRunner && job.Environment != "":
		return "Only runs from a runner can choose an Ansible environment."
	case !environmentName.MatchString(job.Environment):
		return badEnvironment
	case strings.TrimSpace(job.Tgt) == "":
		return "A target is required."
	case !slices.Contains(targetTypes, job.TgtType):
		return "The target type is not known."
	case !tagList.MatchString(job.Tags) || !tagList.MatchString(job.SkipTags):
		return "Tags may only contain letters, digits, dots, dashes and underscores, separated by commas."
	case slices.ContainsFunc(job.Groups, func(name string) bool { return !groupName.MatchString(name) }):
		return "Groups may only contain letters, digits, dots, dashes and underscores."
	case len(strings.Join(job.Groups, "+")) > maxGroupsLength:
		return "The groups are too many or too long."
	case job.Forks < 0 || job.Forks > maxForks:
		return fmt.Sprintf("The forks must be between 1 and %d, or 0 for the default.", maxForks)
	case job.Verbosity < 0 || job.Verbosity > maxVerbosity:
		return fmt.Sprintf("The verbosity must be between 0 and %d.", maxVerbosity)
	case job.Place == model.OnMinions && (job.Forks > 0 || job.Verbosity > 0):
		// Each minion runs the playbook on itself, and Salt can't read the output with details.
		return "Forks and verbosity are only for runs from the Salt master or a runner."
	case job.RestartSilent && job.Place == model.OnRunner:
		return "Devices have no Salt minion that could be restarted."
	case job.SSHFallback && job.Place != model.OnMaster:
		return "Only runs from the Salt master can reach minions over SSH."
	case len(job.Credentials) > maxCredentials:
		return "A playbook can use at most 10 credentials."
	}
	return ""
}
