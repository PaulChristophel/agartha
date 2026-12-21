package runs

import (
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
)

const maxGroupsLength = 200

var targetTypes = []string{"glob", "pcre", "list", "grain", "grain_pcre", "pillar", "pillar_pcre", "range", "compound", "nodegroup", "ipcidr", model.TargetInventory}

const maxCredentials = 10

// ValidatePlaybook returns what is wrong with a playbook run, or an empty text.
func ValidatePlaybook(job model.PlaybookJob) string {
	switch {
	case job.PlaybookID == 0:
		return "A playbook is required."
	case job.Version < 0:
		return "The version must be a number, or 0 for the latest."
	case job.Place != model.OnMinions && job.Place != model.OnMaster:
		return "The place must be minions or master."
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
	case len(job.Credentials) > maxCredentials:
		return "A playbook can use at most 10 credentials."
	}
	return ""
}
