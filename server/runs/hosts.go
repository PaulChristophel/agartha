package runs

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/smartlists"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// playbookOutput is what the ansible.posix.json callback prints, as far as Agartha reads it.
type playbookOutput struct {
	Plays []struct {
		Tasks []struct {
			Hosts map[string]map[string]any `json:"hosts"`
		} `json:"tasks"`
	} `json:"plays"`
	Stats map[string]map[string]any `json:"stats"`
}

// outputIn finds the output of Ansible in what Salt recorded: the return of ansible.playbooks on a
// minion, or the standard output of the program on the master or a runner.
func outputIn(value any) (playbookOutput, bool) {
	fields := object(value)
	if fields == nil {
		return playbookOutput{}, false
	}
	if _, ok := fields["stats"]; ok {
		encoded, err := json.Marshal(fields)
		var output playbookOutput
		if err == nil && json.Unmarshal(encoded, &output) == nil && output.Stats != nil {
			return output, true
		}
		return playbookOutput{}, false
	}
	if stdout, ok := fields["stdout"].(string); ok {
		var output playbookOutput
		if json.Unmarshal([]byte(stdout), &output) == nil && output.Stats != nil {
			return output, true
		}
		return playbookOutput{}, false
	}
	if inner, ok := fields["return"]; ok {
		return outputIn(inner)
	}
	return playbookOutput{}, false
}

func count(value any) int {
	number, _ := value.(float64)
	return int(number)
}

func (o playbookOutput) recaps(minion string) []model.HostRecap {
	recaps := make([]model.HostRecap, 0, len(o.Stats))
	for _, host := range sortedKeys(o.Stats) {
		stats := o.Stats[host]
		recaps = append(recaps, model.HostRecap{
			Host: host, Minion: minion, Ok: count(stats["ok"]), Changed: count(stats["changed"]),
			Failures: count(stats["failures"]), Unreachable: count(stats["unreachable"]),
			Skipped: count(stats["skipped"]), Rescued: count(stats["rescued"]), Ignored: count(stats["ignored"]),
		})
	}
	return recaps
}

var factModules = []string{"gather_facts", "setup", "ansible.builtin.gather_facts", "ansible.builtin.setup"}

// facts returns what gather_facts and setup found on each host. set_fact also returns facts, but
// those are variables of the playbook, which can hold secrets. So does the environment of the shell.
func (o playbookOutput) facts() map[string]map[string]any {
	found := map[string]map[string]any{}
	for _, play := range o.Plays {
		for _, task := range play.Tasks {
			for host, result := range task.Hosts {
				action, _ := result["action"].(string)
				hidden, _ := result["_ansible_no_log"].(bool)
				facts := object(result["ansible_facts"])
				if hidden || facts == nil || !slices.Contains(factModules, action) {
					continue
				}
				if found[host] == nil {
					found[host] = map[string]any{}
				}
				for name, value := range facts {
					if name != "ansible_env" && name != "env" {
						found[host][name] = value
					}
				}
			}
		}
	}
	return found
}

// gathered is what a playbook run learned about the hosts that it worked on.
type gathered struct {
	recaps []model.HostRecap
	// facts are by the name of the host in the inventory of Ansible.
	facts map[string]map[string]any
	// minionFacts are by minion, for runs whose hosts are minions: on the minions themselves, where
	// every host is localhost, or from the master, which reaches minions through Salt.
	minionFacts map[string]map[string]any
}

// recapHosts reads the recaps and facts of a playbook run from its results. It finds nothing for
// other runs.
func (s *Service) recapHosts(run model.JobRun) gathered {
	if (run.Playbook == nil && run.AdHoc == nil) || run.JID == "" {
		return gathered{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	// The run ends now, so there is no later round to read this.
	var found []result
	var err error
	for try := range readTries {
		if try > 0 && sleep(ctx, s.pollInterval) != nil {
			break
		}
		if found, err = s.records.results(ctx, run.JID); err == nil {
			break
		}
	}
	if err != nil {
		s.report("read the recap of a playbook", err)
		return gathered{}
	}
	result := gathered{facts: map[string]map[string]any{}, minionFacts: map[string]map[string]any{}}
	for _, item := range found {
		output, ok := outputIn(item.Return.Data)
		if !ok {
			continue
		}
		minion := item.ID
		if run.OnMaster {
			minion = ""
		}
		result.recaps = append(result.recaps, output.recaps(minion)...)
		facts := output.facts()
		maps.Copy(result.minionFacts, factsOfMinions(run, item.ID, facts))
		maps.Copy(result.facts, facts)
	}
	return result
}

// selfHost is the host of the inventory that a playbook on minions works on.
const selfHost = "localhost"

// factsOfMinions returns, by minion, the facts that a playbook gathered on minions. A run on the
// minions gathers them on the minion that answered, as localhost. A run from the master names the
// minions that it reached through Salt as hosts. Other hosts, which a playbook can add, aren't
// minions of the run. A run from a runner works on devices, which aren't minions.
func factsOfMinions(run model.JobRun, answered string, facts map[string]map[string]any) map[string]map[string]any {
	switch {
	case run.Playbook == nil || run.Playbook.Place == model.OnRunner:
		return nil
	case run.OnMaster || run.Playbook.Place == model.OnMaster:
		found := map[string]map[string]any{}
		for _, minion := range run.Reached {
			if facts[minion] != nil {
				found[minion] = facts[minion]
			}
		}
		return found
	case facts[selfHost] != nil:
		return map[string]map[string]any{answered: facts[selfHost]}
	}
	return nil
}

// storeMinionFacts keeps the facts that a playbook gathered on the minions that it ran on. A later
// run wins.
func storeMinionFacts(ctx context.Context, database *gorm.DB, run model.JobRun, facts map[string]map[string]any, now time.Time) error {
	if len(facts) == 0 {
		return nil
	}
	rows := make([]model.MinionFacts, 0, len(facts))
	for _, minion := range sortedKeys(facts) {
		rows = append(rows, model.MinionFacts{Minion: minion, RunID: run.ID, RunName: run.Name, Facts: facts[minion], FactsAt: now})
	}
	return database.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "minion"}},
		DoUpdates: clause.AssignmentColumns([]string{"run_id", "run_name", "facts", "facts_at"}),
		// An older run that finishes late doesn't win over a newer one.
		Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "minion_facts.run_id <= excluded.run_id"}}},
	}).Create(&rows).Error
}

// deviceInventory returns the inventory whose devices a run from a runner worked on, or 0.
func deviceInventory(run model.JobRun) uint {
	if run.AdHoc != nil {
		return run.AdHoc.InventoryID
	}
	if run.Playbook == nil || run.Playbook.Place != model.OnRunner || run.Playbook.TgtType != model.TargetInventory {
		return 0
	}
	id, err := strconv.ParseUint(strings.TrimSpace(run.Playbook.Tgt), 10, 32)
	if err != nil {
		return 0
	}
	return uint(id)
}

// sourcesOf maps the devices of a smart list to the lists that they come from, or returns nil for
// other lists.
func sourcesOf(ctx context.Context, database *gorm.DB, user, inventory uint) (map[string]uint, error) {
	var stored model.Inventory
	err := database.WithContext(ctx).Select("id", "smart").First(&stored, inventory).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && stored.Smart == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	found, err := smartlists.Resolve(ctx, database, user, *stored.Smart, nil)
	if err != nil {
		return nil, err
	}
	return found.Sources, nil
}

// storeDevices keeps how a playbook went on each device of an inventory, and the facts it gathered.
// A later run wins; facts stay until a run gathers new ones.
func storeDevices(ctx context.Context, database *gorm.DB, run model.JobRun, recaps []model.HostRecap, facts map[string]map[string]any, now time.Time) error {
	inventory := deviceInventory(run)
	if inventory == 0 || len(recaps) == 0 {
		return nil
	}
	// The devices of a smart list belong to the lists that it looks in.
	sources, err := sourcesOf(ctx, database, run.UserID, inventory)
	if err != nil {
		return err
	}
	statuses := make([]model.DeviceStatus, 0, len(recaps))
	for _, recap := range recaps {
		list, known := sources[recap.Host]
		if sources == nil {
			list, known = inventory, true
		}
		if !known {
			continue
		}
		status := model.DeviceStatus{
			InventoryID: list, Host: recap.Host, RunID: run.ID, RunName: run.Name, Recap: recap, UpdatedAt: now,
		}
		if gathered, ok := facts[recap.Host]; ok {
			status.Facts, status.FactsAt = gathered, &now
		}
		statuses = append(statuses, status)
	}
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, status := range statuses {
			// The list may be gone.
			var exists int64
			if err := tx.Model(&model.Inventory{}).Where("id = ?", status.InventoryID).Count(&exists).Error; err != nil {
				return err
			} else if exists == 0 {
				continue
			}
			columns := []string{"run_id", "run_name", "recap", "updated_at"}
			if status.Facts != nil {
				columns = append(columns, "facts", "facts_at")
			}
			err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "inventory_id"}, {Name: "host"}},
				DoUpdates: clause.AssignmentColumns(columns),
				// An older run that finishes late doesn't win over a newer one.
				Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "device_statuses.run_id <= excluded.run_id"}}},
			}).Create(&status).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
}
