package netapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PaulChristophel/agartha/server/audit"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/saltapi"
)

// versionsFor is how long the versions are kept. They change only when the master is upgraded.
const versionsFor = time.Hour

// Versions are those of Salt and of Ansible on the Salt master.
type Versions struct {
	Salt string `json:"salt" example:"3008.6"`
	// Ansible is empty when it isn't known; AnsibleProblem then says why.
	Ansible        string    `json:"ansible" example:"2.22.1"`
	AnsibleProblem string    `json:"ansible_problem" example:"Ansible isn't installed on the Salt master"`
	CheckedAt      time.Time `json:"checked_at"`
}

// versionCache keeps the versions, so that Salt is asked once an hour rather than on each visit
// to the dashboard. Whoever asks first after that has them looked up with their own Salt session.
type versionCache struct {
	mu       sync.Mutex
	versions Versions
	// ansibleKnown is false until someone allowed to ask has found the version of Ansible.
	ansibleKnown bool
	now          func() time.Time
}

var cachedVersions = &versionCache{now: time.Now}

// coreVersion finds the version in the first line of `ansible-playbook --version`, such as
// "ansible-playbook [core 2.22.1]".
var coreVersion = regexp.MustCompile(`\[core ([0-9][^\]\s]*)\]`)

type caller interface {
	Call(ctx context.Context, command model.JobCommand) ([]any, error)
}

func (v *versionCache) get(ctx context.Context, salt caller) (Versions, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.versions.Salt == "" || v.now().Sub(v.versions.CheckedAt) >= versionsFor {
		answers, err := salt.Call(ctx, model.JobCommand{Client: "runner", Fun: "salt_version.version"})
		version, _ := first(answers).(string)
		if err == nil && version == "" {
			err = errors.New("salt didn't say its version")
		}
		switch {
		case err == nil:
			v.versions, v.ansibleKnown = Versions{Salt: version, CheckedAt: v.now()}, false
		case v.versions.Salt == "":
			return Versions{}, err
		}
		// Otherwise old versions are better than none.
	}
	versions := v.versions
	if !v.ansibleKnown {
		var known bool
		versions.Ansible, versions.AnsibleProblem, known = ansibleVersion(ctx, salt)
		if known {
			// Whoever asks next gets the same, whatever their permissions.
			v.versions, v.ansibleKnown = versions, true
		}
	}
	return versions, nil
}

// ansibleVersion returns the version, or why it isn't known, and whether the answer is the same
// for everyone.
func ansibleVersion(ctx context.Context, salt caller) (version, problem string, known bool) {
	answers, err := salt.Call(ctx, runs.AnsibleVersionCommand())
	if errors.Is(err, saltapi.ErrDenied) {
		return "", "Your Salt permissions don't let you run commands on the Salt master (salt.cmd)", false
	}
	if err != nil {
		return "", "The Salt master didn't answer", false
	}
	result, _ := first(answers).(map[string]any)
	stdout, _ := result["stdout"].(string)
	if found := coreVersion.FindStringSubmatch(stdout); found != nil {
		return found[1], "", true
	}
	return "", "Ansible isn't installed on the Salt master", true
}

func first(answers []any) any {
	if len(answers) == 0 {
		return nil
	}
	return answers[0]
}

// getVersions godoc
//
//	@Summary		Versions of Salt and Ansible
//	@Description	The versions of Salt and of the Ansible on the Salt master. They are kept for an hour.
//	@Tags			Salt
//	@Produce		json
//	@Success		200	{object}	Versions
//	@Failure		401	{object}	map[string]string	"Salt refused to say its version"
//	@Failure		502	{object}	map[string]string	"Salt didn't answer"
//	@Router			/api/v1/netapi/versions [get]
//	@Security		Bearer
func getVersions(target string) gin.HandlerFunc {
	client := saltapi.New(target)
	return func(c *gin.Context) {
		// The dashboard asks for this on its own, so it isn't something the user did.
		audit.From(c).Skip()
		versions, err := cachedVersions.get(c.Request.Context(), client.Session(c.GetHeader("X-Auth-Token")))
		switch {
		case errors.Is(err, saltapi.ErrDenied):
			// The page then gets a new Salt token and asks again.
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		case err != nil:
			c.JSON(http.StatusBadGateway, gin.H{"error": "Salt didn't say its version"})
		default:
			c.JSON(http.StatusOK, versions)
		}
	}
}
