package transfer

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// The parts that awx export writes and that the import reads.
const export = `{
"projects": [{"name": "Plays", "scm_type": "git", "scm_url": "https://me:hunter2@Git.example.com/ops/plays.git", "scm_branch": "main",
	"natural_key": {"organization": {"name": "Ops", "type": "organization"}, "name": "Plays", "type": "project"}}],
"inventory": [
	{"name": "Lobby", "description": "Screens", "kind": "", "variables": "---\nsite: lobby\nansible_password: x\n",
	 "natural_key": {"organization": {"name": "Ops", "type": "organization"}, "name": "Lobby", "type": "inventory"},
	 "related": {
		"hosts": [
			{"name": "pi1", "enabled": true, "variables": "{\"ansible_host\": \"192.0.2.1\", \"rack\": 4}"},
			{"name": "pi2", "enabled": false, "variables": ""}],
		"groups": [
			{"name": "displays", "variables": "size: 40", "related": {"hosts": [{"name": "pi1"}, {"name": "pi2"}]}},
			{"name": "everything", "variables": "", "related": {"children": [{"name": "displays"}]}}]}},
	{"name": "Clever", "kind": "smart", "natural_key": {"organization": {"name": "Ops"}, "name": "Clever", "type": "inventory"}}],
"job_templates": [
	{"name": "Deploy", "job_type": "check", "playbook": "plays/site.yml", "limit": "displays", "forks": 200, "verbosity": 5,
	 "extra_vars": "---\nversion: 2\nhidden: $encrypted$\napi_token: abc", "job_tags": "a, b", "become_enabled": true, "diff_mode": true, "survey_enabled": true,
	 "project": {"organization": {"name": "Ops"}, "name": "Plays", "type": "project"},
	 "inventory": {"organization": {"name": "Ops"}, "name": "Lobby", "type": "inventory"},
	 "related": {
		"credentials": [{"name": "Pi login", "type": "credential"}], "schedules": [{"name": "nightly"}],
		"survey_spec": {"name": "", "description": "", "spec": [
			{"question_name": "Color", "variable": "color", "type": "multiplechoice", "choices": "red\ngreen", "default": "green", "min": 0, "max": 1024, "required": true},
			{"question_name": "Parts", "variable": "parts", "type": "multiselect", "choices": ["x", "y"], "default": "x\ny"},
			{"question_name": "Count", "variable": "count", "type": "integer", "default": "3", "min": 1, "max": 5},
			{"question_name": "Late", "variable": "late", "type": "integer", "default": 9, "min": 1, "max": 5},
			{"question_name": "Secret", "variable": "pin", "type": "password", "default": "$encrypted$"}]}}},
	{"name": "Asks", "playbook": "plays/site.yml", "project": {"organization": {"name": "Ops"}, "name": "Plays"}, "inventory": null},
	{"name": "Other", "playbook": "plays/other.yml", "project": {"organization": {"name": "Ops"}, "name": "Plays"},
	 "inventory": {"organization": {"name": "Ops"}, "name": "Lobby"}},
	{"name": "Odd", "forks": "many"}],
"workflow_job_templates": [{"name": "All of it"}],
"users": null
}`

var here = []followed{{ID: 7, Name: "Site", URL: "git@git.example.com:ops/plays.git", Ref: "main", Entry: "plays/site.yml"}}

func readExport(t *testing.T, text string) map[string]any {
	t.Helper()
	fields, err := read(text)
	require.NoError(t, err)
	require.True(t, isTower(fields))
	return fields
}

func reasons(notes []Note) map[string]string {
	found := map[string]string{}
	for _, note := range notes {
		for _, name := range note.Names {
			found[name] += note.Text + "\n"
		}
	}
	return found
}

func TestTowerInventories(t *testing.T) {
	converted := convertTower(readExport(t, export), "runner1", here)
	require.Equal(t, []Inventory{{
		Name: "Lobby", Description: "Screens", Tgt: "runner1", TgtType: "devices", Devices: &model.DeviceList{
			Devices:   []model.Device{{Name: "pi1", Address: "192.0.2.1", Groups: []string{"displays"}, Variables: map[string]any{"rack": 4}}},
			Groups:    []model.DeviceGroup{{Name: "displays", Variables: map[string]any{"size": 40}}, {Name: "everything", Children: []string{"displays"}}},
			Variables: map[string]any{"site": "lobby"},
		},
	}}, converted.file.Inventories)
	left, notes := converted.outcome()
	require.Contains(t, reasons(left)["Inventory Clever"], "Chosen from other lists")
	require.Contains(t, reasons(notes)["Inventory Lobby"], "turned off in Tower")
	require.Contains(t, reasons(notes)["Inventory Lobby"], "Left out ansible_password")
}

func TestTowerJobs(t *testing.T) {
	converted := convertTower(readExport(t, export), "runner1", here)
	low, high := 1.0, 5.0
	require.Equal(t, []Job{{
		Name: "Deploy",
		Playbook: &Run{
			Playbook: "Site", Place: "runner", Tgt: "Lobby", TgtType: "inventory", Tags: "a,b", Limit: "displays", Check: true, Diff: true, Forks: 100, Verbosity: 4,
			Variables: map[string]any{"version": 2.0, "api_token": "abc", "ansible_become": true}, Credentials: []string{"Pi login"},
		},
		Survey: []Question{
			{Variable: "color", Label: "Color", Type: "choice", Required: true, Default: "green", Choices: []string{"red", "green"}},
			{Variable: "parts", Label: "Parts", Type: "multichoice", Default: []any{"x", "y"}, Choices: []string{"x", "y"}},
			{Variable: "count", Label: "Count", Type: "integer", Default: 3.0, Min: &low, Max: &high},
			{Variable: "late", Label: "Late", Type: "integer", Min: &low, Max: &high},
		},
	}}, converted.file.Jobs)
	require.Equal(t, map[string]uint{"Site": 7}, converted.playbooks)

	left, notes := converted.outcome()
	why := reasons(left)
	require.Contains(t, why["Saved job Asks"], "for each inventory")
	require.Contains(t, why["Saved job Other"], "No playbook here follows plays/other.yml in git.example.com/ops/plays, the branch main.")
	require.Contains(t, why["Odd"], "can't read")
	require.Contains(t, why["Workflow All of it"], "rollout")
	about := reasons(notes)["Saved job Deploy"]
	for _, text := range []string{"variable hidden", "api_token looks like a secret", "ansible_become", "on a schedule", "secret pin", "default of late", "more than 100 forks"} {
		require.Contains(t, about, text)
	}
	// Nothing may show the password in the address of the repository.
	require.NotContains(t, asText(t, left, notes), "hunter2")
}

func asText(t *testing.T, notes ...[]Note) string {
	t.Helper()
	text := ""
	for _, list := range notes {
		for _, note := range list {
			text += note.Text + strings.Join(note.Names, " ")
		}
	}
	return text
}

func TestTowerPlaybooksOnOtherBranches(t *testing.T) {
	fields := readExport(t, export)
	with := func(ref string) *tower {
		playbook := here[0]
		playbook.Ref = ref
		return convertTower(fields, "r", []followed{playbook})
	}
	require.Empty(t, with("dev").file.Jobs)
	converted := with("")
	require.Len(t, converted.file.Jobs, 1)
	require.Contains(t, reasons(converted.notes)["Saved job Deploy"], "follows the default branch of the repository here, and the branch main in Tower")
}

func TestRepository(t *testing.T) {
	for _, address := range []string{
		"https://git.example.com/ops/plays", "https://GIT.example.com:8443/ops/plays.git", "https://a:b@git.example.com/ops/plays/", "git@git.example.com:ops/plays.git",
		"ssh://git@git.example.com:7999/ops/plays.git",
	} {
		require.Equal(t, "git.example.com/ops/plays", repository(address), address)
	}
	require.NotContains(t, repository("token@"), "token")
}

// A thing with a problem must not keep the rest of an export of Tower from being imported.
func TestImportFromTowerLeavesOutWhatHasProblems(t *testing.T) {
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{SkipDefaultTransaction: true})
	require.NoError(t, err)

	mock.ExpectQuery(`SELECT \* FROM "inventories" WHERE user_id`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`INSERT INTO "inventories"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
	for range 2 {
		mock.ExpectQuery(`SELECT "id" FROM "credentials"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	}

	converted := convertTower(readExport(t, export), "runner1", here)
	importer := newImporter(t.Context(), database, model.AuthUser{ID: 3}, &notify.Notifier{}, saltaccess.Scope{}, false)
	importer.tower, importer.playbooks = converted, converted.playbooks
	require.NoError(t, importer.run(converted.file))
	require.NoError(t, mock.ExpectationsWereMet())
	require.Empty(t, importer.problems)
	require.Equal(t, []Item{{Kind: "inventory", Name: "Lobby", Action: created}}, importer.items)
	left, notes := converted.outcome()
	require.Contains(t, reasons(left)["Saved job Deploy"], "no credential called Pi login")
	require.NotContains(t, reasons(notes), "Saved job Deploy")
}

func TestImportFromTowerKeepsTheRunnerAndTheKeys(t *testing.T) {
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{SkipDefaultTransaction: true})
	require.NoError(t, err)
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"
	mock.ExpectQuery(`SELECT \* FROM "inventories" WHERE user_id`).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "tgt", "tgt_type", "max_runs", "devices"}).
		AddRow(5, "Lobby", "own-runner", "devices", 2, `{"devices":[{"name":"pi1","address":"192.0.2.1","host_keys":["`+key+`"]}]}`))

	converted := convertTower(readExport(t, `{"inventory": [{"name": "Lobby", "related": {"hosts": [{"name": "pi1", "variables": "ansible_host: 192.0.2.1"}]}}]}`), "runner1", nil)
	importer := newImporter(t.Context(), database, model.AuthUser{ID: 3}, &notify.Notifier{}, saltaccess.Scope{}, true)
	importer.tower = converted
	require.NoError(t, importer.run(converted.file))
	require.Equal(t, []Item{{Kind: "inventory", Name: "Lobby", Action: unchanged}}, importer.items)
}

// Importing again must not turn off what someone set up here, as the import doesn't take it over from Tower.
func TestImportFromTowerKeepsNotificationsAndOverlap(t *testing.T) {
	anything := sqlmock.AnyArg()
	for description, action := range map[string]string{"Old": unchanged, "New": updated} {
		connection, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer func() { _ = connection.Close() }()
		database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{SkipDefaultTransaction: true})
		require.NoError(t, err)
		mock.ExpectQuery(`SELECT \* FROM "job_templates" WHERE user_id`).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "job", "notify", "channels", "overlap"}).
			AddRow(5, "Ping", "Old", `{"client":"local","fun":"test.ping","tgt":"*","tgtType":"glob"}`, "failure", `["ops"]`, "refuse"))
		if action == updated {
			mock.ExpectExec(`UPDATE "job_templates" SET .*"notify"=.*"channels"=.*"overlap"=`).
				WithArgs("New", anything, anything, anything, anything, "failure", `["ops"]`, "refuse", nil, anything, 5).
				WillReturnResult(sqlmock.NewResult(0, 1))
		}

		importer := newImporter(t.Context(), database, model.AuthUser{ID: 3}, &notify.Notifier{}, saltaccess.Scope{}, true)
		importer.tower = &tower{}
		_, done, err := importer.storeJob(Job{Name: "Ping", Description: description, Command: &Command{Fun: "test.ping", Tgt: "*"}})
		require.NoError(t, err)
		require.Equal(t, action, done)
		require.NoError(t, mock.ExpectationsWereMet())
	}
}

func TestImportFromTowerKeepsTheAnsibleEnvironment(t *testing.T) {
	connection, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: connection}), &gorm.Config{SkipDefaultTransaction: true})
	require.NoError(t, err)
	stored, err := json.Marshal(model.PlaybookJob{PlaybookID: 4, Place: model.OnRunner, Tgt: "5", TgtType: model.TargetInventory, Environment: "2.16"})
	require.NoError(t, err)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`SELECT \* FROM "job_templates" WHERE user_id`).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "playbook"}).AddRow(6, "Deploy", string(stored)))
	mock.ExpectQuery(`SELECT "name" FROM "playbooks"`).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Site"))
	mock.ExpectQuery(`SELECT "name" FROM "inventories"`).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Lobby"))

	importer := newImporter(t.Context(), database, model.AuthUser{ID: 3}, &notify.Notifier{}, saltaccess.Scope{}, true)
	importer.tower = &tower{}
	importer.playbooks["Site"], importer.inventories["Lobby"] = 4, 5
	_, action, err := importer.storeJob(Job{Name: "Deploy", Playbook: &Run{Playbook: "Site", Place: model.OnRunner, Tgt: "Lobby", TgtType: model.TargetInventory}})
	require.NoError(t, err)
	require.Equal(t, unchanged, action)
	require.NoError(t, mock.ExpectationsWereMet())
}
