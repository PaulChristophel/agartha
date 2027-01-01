package teams

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestIsSaltGroup(t *testing.T) {
	for name, want := range map[string]bool{
		"agartha/web-restarts": true, "agartha/": false, "web-admins": false, "Agartha/web": false, "agartha/web%": false,
		"agartha/web ": false, "agartha/a\nb": false, "agartha/" + strings.Repeat("a", 250): false,
	} {
		require.Equal(t, want, IsSaltGroup(name), name)
	}
}

func TestChangeSignsOutWhoLosesPermissions(t *testing.T) {
	type rows [][2]any
	for name, test := range map[string]struct {
		before, after rows
		lost          []int64
	}{
		"no Salt groups":       {},
		"nothing lost":         {before: rows{{7, "agartha/web"}}, after: rows{{7, "agartha/web"}, {8, "agartha/web"}}},
		"a member left":        {before: rows{{7, "agartha/web"}, {8, "agartha/web"}}, after: rows{{8, "agartha/web"}}, lost: []int64{7}},
		"another group is not": {before: rows{{7, "agartha/web"}, {7, "agartha/db"}}, after: rows{{7, "agartha/db"}}, lost: []int64{7}},
		"the team is gone":     {before: rows{{7, "agartha/web"}, {7, "agartha/db"}, {8, "agartha/web"}}, lost: []int64{7, 8}},
	} {
		t.Run(name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			answer := func(found rows) *sqlmock.Rows {
				result := sqlmock.NewRows([]string{"user_id", "name"})
				for _, row := range found {
					result.AddRow(row[0], row[1])
				}
				return result
			}
			mock.ExpectBegin()
			mock.ExpectQuery(`FROM team_salt_groups`).WithArgs(4).WillReturnRows(answer(test.before))
			mock.ExpectExec(`DELETE FROM "team_members"`).WillReturnResult(sqlmock.NewResult(0, 1))
			if len(test.before) > 0 {
				mock.ExpectQuery(`FROM team_salt_groups`).WillReturnRows(answer(test.after))
			}
			switch len(test.lost) {
			case 1:
				mock.ExpectExec(`DELETE FROM "sessions" WHERE id IN \(SELECT "session_id" FROM "session_user_map" WHERE user_id IN`).
					WithArgs(test.lost[0]).WillReturnResult(sqlmock.NewResult(0, 1))
			case 2:
				mock.ExpectExec(`DELETE FROM "sessions"`).WithArgs(test.lost[0], test.lost[1]).WillReturnResult(sqlmock.NewResult(0, 2))
			}
			mock.ExpectCommit()
			require.NoError(t, Change(t.Context(), database, 4, func(tx *gorm.DB) error {
				return tx.Where("team_id = ?", 4).Delete(&model.TeamMember{}).Error
			}))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
