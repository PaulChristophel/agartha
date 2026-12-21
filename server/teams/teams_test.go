package teams

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestShare(t *testing.T) {
	const owner, member = uint(7), uint(8)
	web, db := Share{TeamID: 4, Team: "Web", Role: model.RoleEdit}, Share{TeamID: 5, Team: "DB", Role: model.RoleUse}
	for name, test := range map[string]struct {
		user    model.AuthUser
		kind    string
		shared  bool
		wanted  *[]Share
		found   []share
		note    string
		problem string
	}{
		"unchanged by a member":     {user: model.AuthUser{ID: member}},
		"same teams by a member":    {user: model.AuthUser{ID: member}, wanted: &[]Share{web}, found: []share{{Share: web, Mine: true}}},
		"everyone by a member":      {user: model.AuthUser{ID: member}, shared: true, problem: "Only the owner"},
		"no teams by a member":      {user: model.AuthUser{ID: member}, wanted: &[]Share{}, problem: "Only the owner"},
		"no teams by the owner":     {user: model.AuthUser{ID: owner}, wanted: &[]Share{}, note: ", no longer shared"},
		"another team of the owner": {user: model.AuthUser{ID: owner}, wanted: &[]Share{db}, found: []share{{Share: db, Mine: true}}, note: ", shared with DB (use)"},
		"a team without the owner":  {user: model.AuthUser{ID: owner}, wanted: &[]Share{db}, found: []share{{Share: db}}, problem: "your own teams"},
		"any team by a superuser":   {user: model.AuthUser{ID: 9, IsSuperuser: true}, wanted: &[]Share{db}, found: []share{{Share: db}}, note: ", shared with DB (use)"},
		"a team that is gone":       {user: model.AuthUser{ID: owner}, wanted: &[]Share{db}, problem: "your own teams"},
		"an unknown role":           {user: model.AuthUser{ID: owner}, wanted: &[]Share{{TeamID: 4, Role: "own"}}, problem: "must be use or edit"},
		"two roles of a team":       {user: model.AuthUser{ID: owner}, wanted: &[]Share{{TeamID: 4, Role: "use"}, {TeamID: 4, Role: "edit"}}, problem: "only one role"},
		"credentials to be edited":  {user: model.AuthUser{ID: owner}, kind: model.SharedCredential, wanted: &[]Share{web}, problem: "only the owner can edit"},
	} {
		t.Run(name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			if test.found != nil || name == "a team that is gone" {
				rows := sqlmock.NewRows([]string{"team_id", "team", "mine"})
				for _, item := range test.found {
					rows.AddRow(item.TeamID, item.Team, item.Mine)
				}
				mock.ExpectQuery(`FROM teams WHERE id IN`).WillReturnRows(rows)
			}
			access := Access{database: database, user: test.user, kind: test.kind, shares: map[uint][]share{3: {{Share: web, ObjectID: 3, Mine: true}}}}
			sharing, err := access.Share(t.Context(), 3, owner, false, test.shared, test.wanted)
			require.NoError(t, mock.ExpectationsWereMet())
			if test.problem != "" {
				require.ErrorContains(t, err, test.problem)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.note, sharing.Note)
		})
	}
}

func TestCanEdit(t *testing.T) {
	const owner, member = uint(7), uint(8)
	shares := func(role string, mine bool) map[uint][]share {
		return map[uint][]share{3: {{TeamID: 4, Role: role, Mine: mine}}}
	}
	for name, test := range map[string]struct {
		access       Access
		edit, manage bool
	}{
		"owner":     {Access{user: model.AuthUser{ID: owner}}, true, true},
		"superuser": {Access{user: model.AuthUser{ID: 9, IsSuperuser: true}}, true, true},
		"editor":    {Access{user: model.AuthUser{ID: member}, shares: shares(model.RoleEdit, true)}, true, false},
		"user":      {Access{user: model.AuthUser{ID: member}, shares: shares(model.RoleUse, true)}, false, false},
		"outsider":  {Access{user: model.AuthUser{ID: member}, shares: shares(model.RoleEdit, false)}, false, false},
	} {
		require.Equal(t, test.edit, test.access.CanEdit(3, owner), name)
		require.Equal(t, test.manage, test.access.CanManage(owner), name)
	}
}

func TestSetGroups(t *testing.T) {
	require.Equal(t, "web-admins", MatchGroup(" Web-Admins "))
	require.Equal(t, MatchGroup("CN=Web Admins, OU=Groups,DC=example"), MatchGroup("cn=web admins,ou=groups,dc=Example"))

	database, mock := mockDatabase(t)
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "directory_groups"`).WithArgs(7).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO "directory_groups"`).
		WithArgs(7, "cn=web admins,dc=example", "web admins").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, SetGroups(t.Context(), database, 7, []string{"CN=Web Admins,DC=example", "cn=web admins, dc=example", "not a name"}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func mockDatabase(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)
	return database, mock
}
