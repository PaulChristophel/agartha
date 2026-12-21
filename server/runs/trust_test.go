package runs

import (
	"slices"
	"testing"

	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
)

func TestTrust(t *testing.T) {
	const me, other, editor = uint(7), uint(8), uint(9)
	user, changed := model.AuthUser{ID: me}, editor
	for name, test := range map[string]struct {
		job     model.JobTemplate
		allowed []Start
	}{
		"own":            {model.JobTemplate{UserID: me}, []Start{ByHand, ByToken, Unattended}},
		"of others":      {model.JobTemplate{UserID: other}, []Start{ByHand, ByToken}},
		"own, edited":    {model.JobTemplate{UserID: me, EditedByID: &changed}, []Start{ByHand}},
		"others, edited": {model.JobTemplate{UserID: other, EditedByID: &changed}, []Start{ByHand}},
	} {
		for _, start := range []Start{ByHand, ByToken, Unattended} {
			problem := start.CheckJob(user, test.job)
			require.Equal(t, slices.Contains(test.allowed, start), problem == "", "%s, %d: %s", name, start, problem)
		}
	}

	for name, test := range map[string]struct {
		owner, author uint
		version       int
		allowed       []Start
	}{
		"own":                       {me, me, 0, []Start{ByHand, ByToken, Unattended}},
		"of others":                 {other, other, 0, []Start{ByHand, ByToken}},
		"own, saved by an editor":   {me, editor, 0, []Start{ByHand}},
		"others, saved by a team":   {other, editor, 0, []Start{ByHand}},
		"others, saved by the user": {other, me, 0, []Start{ByHand, ByToken, Unattended}},
		"fixed version":             {other, editor, 3, []Start{ByHand, ByToken, Unattended}},
	} {
		for _, start := range []Start{ByHand, ByToken, Unattended} {
			err := start.checkPlaybook(user, model.PlaybookJob{Version: test.version}, playbooks.Detail{OwnerID: test.owner, AuthorID: test.author})
			require.Equal(t, slices.Contains(test.allowed, start), err == nil, "%s, %d: %v", name, start, err)
		}
	}
}
