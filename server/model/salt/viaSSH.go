package model

import "slices"

// Salt doesn't say that it reached the hosts of a job with salt-ssh. But it stores only these keys
// for such a job, whereas those for minions also tell what the master was asked ("cmd" and "ret"),
// and those that ran elsewhere have a return.
var (
	sshLoad   = []string{"jid", "tgt", "tgt_type", "user", "fun", "arg"}
	otherLoad = []string{"cmd", "ret", "return", "id", "Minions", "minions"}
)

// ViaSSH tells whether the load of a job is one that salt-ssh stored.
func ViaSSH(load any) bool {
	object, ok := load.(map[string]any)
	if !ok {
		return false
	}
	has := func(key string) bool { return object[key] != nil }
	return !slices.ContainsFunc(sshLoad, func(key string) bool { return !has(key) }) && !slices.ContainsFunc(otherLoad, has)
}

// LoadViaSSH is ViaSSH as an SQL condition on a JSONB load.
const LoadViaSSH = `COALESCE(jsonb_typeof("load") = 'object'
	AND num_nonnulls("load" ->> 'jid', "load" ->> 'tgt', "load" ->> 'tgt_type', "load" ->> 'user', "load" ->> 'fun', "load" ->> 'arg') = 6
	AND num_nonnulls("load" ->> 'cmd', "load" ->> 'ret', "load" ->> 'return', "load" ->> 'id', "load" ->> 'Minions', "load" ->> 'minions') = 0, false)`
