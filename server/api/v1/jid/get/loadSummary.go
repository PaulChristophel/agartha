package jid

import (
	"context"
	"maps"
	"slices"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/db"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/PaulChristophel/agartha/server/saltargs"
	"github.com/PaulChristophel/agartha/server/saltfilter"
)

// listedTargets is how many targets a summary names.
const listedTargets = 3

// summaryColumns reads only what a summary needs. Jobs that ran on the master keep what they ran
// under "return".
const summaryColumns = `jid, jsonb_build_object(
	'fun', COALESCE(load->'fun', load#>'{return,fun}'),
	'arg', ` + saltfilter.JobArguments + `,
	'user', COALESCE(load->'user', load#>'{return,user}'),
	'tgt', load->'tgt',
	'tgt_type', load->'tgt_type',
	'salt_ssh', ` + model.LoadViaSSH + `
) AS load`

// addLoads fills in the loads of jobs that were already selected. A separate query reads only these
// loads, whereas the main query could read those of all jobs that it sorts.
func addLoads(ctx context.Context, jobs []model.JID) error {
	if len(jobs) == 0 {
		return nil
	}
	ids := make([]string, len(jobs))
	for i, job := range jobs {
		ids[i] = job.JID
	}
	columns := "jid, load"
	if useJSONB {
		columns = summaryColumns
	}
	var loads []model.JID
	if err := db.DB.WithContext(ctx).Table(table).Select(columns).Where("jid IN ?", ids).Find(&loads).Error; err != nil {
		return err
	}
	byID := make(map[string]model.JID, len(loads))
	for _, job := range loads {
		byID[job.JID] = job
	}
	for i := range jobs {
		jobs[i].Load = byID[jobs[i].JID].Load
	}
	return nil
}

// summarizeLoad keeps only the function, user and target of a load, and shortens lists of targets.
// The arguments become a line of text without secrets.
func summarizeLoad(load any) any {
	object, ok := load.(map[string]any)
	if !ok {
		return nil
	}
	nested, _ := object["return"].(map[string]any)
	summary := make(map[string]any)
	for _, key := range []string{"fun", "user"} {
		if object[key] != nil {
			summary[key] = object[key]
		} else if nested[key] != nil {
			summary[key] = nested[key]
		}
	}
	var arguments any
	for _, given := range []any{object["arg"], object["fun_args"], nested["fun_args"]} {
		if arguments == nil {
			arguments = given
		}
	}
	if text := saltargs.Text(saltargs.Functions(summary["fun"]), arguments); text != "" {
		summary["arguments"] = text
	}
	for _, key := range []string{"tgt", "tgt_type"} {
		if object[key] != nil {
			summary[key] = object[key]
		}
	}
	if viaSSH, _ := object["salt_ssh"].(bool); viaSSH || model.ViaSSH(object) {
		summary["salt_ssh"] = true
	}
	if targets, ok := summary["tgt"].([]any); ok {
		summary["tgt_count"] = len(targets)
		summary["tgt"] = targets[:min(len(targets), listedTargets)]
	}
	return summary
}

// nameStarters puts who started a job in Agartha into the summaries of salt-ssh, for which Salt only
// stores the user that the master runs as.
func nameStarters(ctx context.Context, jobs []model.JID) error {
	summaries := make(map[string]map[string]any)
	for _, job := range jobs {
		if summary, _ := job.Load.Data.(map[string]any); summary["salt_ssh"] == true {
			summaries[job.JID] = summary
		}
	}
	starters, err := audit.Starters(ctx, db.DB, slices.Collect(maps.Keys(summaries)))
	for jid, username := range starters {
		if summary := summaries[jid]; summary != nil {
			summary["user"] = username
		}
	}
	return err
}
