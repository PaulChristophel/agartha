// Package teams decides who may use and edit what users share. What may run on which minion is
// still up to the Salt permissions of whoever runs it.
package teams

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/go-ldap/ldap/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ByGroup finds the members that teams get from LDAP groups.
const ByGroup = `team_groups g JOIN directory_groups d ON g.match IN (d.dn, d.cn)`

// mine selects the teams of a user.
const mine = `SELECT team_id FROM team_members WHERE user_id = @user
	UNION SELECT g.team_id FROM ` + ByGroup + ` WHERE d.user_id = @user`

// Visible is the condition for what a user may see and use: what they own, what everyone may use,
// and what is shared with one of their teams.
func Visible(kind string, user uint) clause.Expression {
	return clause.NamedExpr{
		SQL:  `(user_id = @user OR shared OR id IN (SELECT object_id FROM team_shares WHERE kind = @kind AND team_id IN (` + mine + `)))`,
		Vars: []any{map[string]any{"user": user, "kind": kind}},
	}
}

// Of returns the teams of a user.
func Of(ctx context.Context, database *gorm.DB, user uint) ([]uint, error) {
	var ids []uint
	err := database.WithContext(ctx).Raw(mine, map[string]any{"user": user}).Scan(&ids).Error
	return ids, err
}

// Share is what a team may do with something.
type Share struct {
	TeamID uint   `json:"team_id" example:"4"`
	Team   string `json:"team" example:"Web team"`
	Role   string `json:"role" example:"use" enums:"use,edit"`
}

type share struct {
	Share
	ObjectID uint
	Mine     bool
}

// Access tells what a user may do with things of one kind, which they can see.
type Access struct {
	database *gorm.DB
	user     model.AuthUser
	kind     string
	shares   map[uint][]share
}

// Load reads with which teams things are shared.
func Load(ctx context.Context, database *gorm.DB, user model.AuthUser, kind string, ids ...uint) (Access, error) {
	access := Access{database: database, user: user, kind: kind, shares: map[uint][]share{}}
	if len(ids) == 0 {
		return access, nil
	}
	var found []share
	err := database.WithContext(ctx).Raw(`
		SELECT s.object_id, s.team_id, t.name AS team, s.role, s.team_id IN (`+mine+`) AS mine
		FROM team_shares s JOIN teams t ON t.id = s.team_id
		WHERE s.kind = @kind AND s.object_id IN @ids
		ORDER BY lower(t.name)`, map[string]any{"user": user.ID, "kind": kind, "ids": ids}).Scan(&found).Error
	for _, item := range found {
		access.shares[item.ObjectID] = append(access.shares[item.ObjectID], item)
	}
	return access, err
}

// Shares returns the teams that something is shared with.
func (a Access) Shares(id uint) []Share {
	shares := make([]Share, len(a.shares[id]))
	for i, item := range a.shares[id] {
		shares[i] = item.Share
	}
	return shares
}

// CanManage tells whether the user may delete something and share it: its owner and superusers.
func (a Access) CanManage(owner uint) bool {
	return owner == a.user.ID || a.user.IsSuperuser
}

// Superuser tells whether the user is a superuser.
func (a Access) Superuser() bool { return a.user.IsSuperuser }

// CanEdit tells whether the user may change something: besides those who manage it, the teams that
// may edit it.
func (a Access) CanEdit(id, owner uint) bool {
	return a.CanManage(owner) || slices.ContainsFunc(a.shares[id], func(item share) bool {
		return item.Mine && item.Role == model.RoleEdit
	})
}

// Refusal is a request to share that isn't allowed or not valid.
type Refusal struct {
	Status  int
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Sharing is with whom something is shared after a change.
type Sharing struct {
	Shared bool
	Teams  []Share
	// Note tells the audit log about a change. It is empty without one.
	Note string
}

// Share checks a change of who may use something. Without a list of teams, they stay as they are.
// It returns a Refusal if the user may not do that.
func (a Access) Share(ctx context.Context, id, owner uint, before, after bool, wanted *[]Share) (Sharing, error) {
	current := a.Shares(id)
	next := Sharing{Shared: after, Teams: current}
	if wanted != nil {
		var err error
		if next.Teams, err = a.check(ctx, current, *wanted); err != nil {
			return next, err
		}
	}
	if before == after && slices.Equal(current, next.Teams) {
		return next, nil
	}
	if !a.CanManage(owner) {
		return next, &Refusal{http.StatusForbidden, "Only the owner can change with whom this is shared."}
	}
	next.Note = describe(next)
	return next, nil
}

func (a Access) check(ctx context.Context, current, wanted []Share) ([]Share, error) {
	if len(wanted) == 0 {
		return []Share{}, nil
	}
	ids := make([]uint, len(wanted))
	for i, item := range wanted {
		switch {
		case item.Role != model.RoleUse && item.Role != model.RoleEdit:
			return nil, &Refusal{http.StatusBadRequest, "The role of a team must be use or edit."}
		case item.Role == model.RoleEdit && a.kind == model.SharedCredential:
			// Changed variables could run code with the rights of whoever uses them unattended.
			return nil, &Refusal{http.StatusBadRequest, "Teams can use credentials, but only the owner can edit them."}
		case slices.Contains(ids[:i], item.TeamID):
			return nil, &Refusal{http.StatusBadRequest, "A team can have only one role."}
		}
		ids[i] = item.TeamID
	}
	var found []share
	err := a.database.WithContext(ctx).Raw(`SELECT id AS team_id, name AS team, id IN (`+mine+`) AS mine
		FROM teams WHERE id IN @ids ORDER BY lower(name)`, map[string]any{"user": a.user.ID, "ids": ids}).Scan(&found).Error
	if err != nil {
		return nil, err
	}
	next := []Share{}
	for _, team := range found {
		known := slices.ContainsFunc(current, func(item Share) bool { return item.TeamID == team.TeamID })
		if team.Mine || known || a.user.IsSuperuser {
			team.Role = wanted[slices.Index(ids, team.TeamID)].Role
			next = append(next, team.Share)
		}
	}
	if len(next) != len(wanted) {
		return nil, &Refusal{http.StatusBadRequest, "You can only share with your own teams."}
	}
	return next, nil
}

func describe(sharing Sharing) string {
	names := []string{}
	if sharing.Shared {
		names = append(names, "everyone")
	}
	for _, item := range sharing.Teams {
		names = append(names, fmt.Sprintf("%s (%s)", item.Team, item.Role))
	}
	if len(names) == 0 {
		return ", no longer shared"
	}
	return ", shared with " + strings.Join(names, ", ")
}

// Save stores with which teams something is shared.
func Save(tx *gorm.DB, kind string, id uint, shares []Share) error {
	if err := Remove(tx, kind, id); err != nil || len(shares) == 0 {
		return err
	}
	rows := make([]model.TeamShare, len(shares))
	for i, item := range shares {
		rows[i] = model.TeamShare{Kind: kind, ObjectID: id, TeamID: item.TeamID, Role: item.Role}
	}
	return tx.Omit("Team").Create(&rows).Error
}

// Remove ends the sharing of something with teams.
func Remove(tx *gorm.DB, kind string, id uint) error {
	return tx.Where("kind = ? AND object_id = ?", kind, id).Delete(&model.TeamShare{}).Error
}

// maxName is the size of the columns that hold the names of LDAP groups.
const maxName = 1000

// MatchGroup writes the name of an LDAP group the way that groups are compared: a distinguished
// name, or otherwise a common name.
func MatchGroup(name string) string {
	name = strings.TrimSpace(name)
	if strings.Contains(name, "=") {
		if dn, err := ldap.ParseDN(name); err == nil {
			return strings.ToLower(dn.String())
		}
	}
	return strings.ToLower(name)
}

// SetGroups stores the LDAP groups that a user is in, given by their distinguished names.
func SetGroups(ctx context.Context, database *gorm.DB, user uint, names []string) error {
	rows := make([]model.DirectoryGroup, 0, len(names))
	for _, name := range names {
		dn, err := ldap.ParseDN(name)
		if err != nil || len(dn.RDNs) == 0 || len(dn.RDNs[0].Attributes) == 0 {
			continue
		}
		row := model.DirectoryGroup{UserID: user, DN: MatchGroup(name), CN: strings.ToLower(dn.RDNs[0].Attributes[0].Value)}
		known := slices.ContainsFunc(rows, func(other model.DirectoryGroup) bool { return other.DN == row.DN })
		if !known && len(row.DN) <= maxName && len(row.CN) <= maxName {
			rows = append(rows, row)
		}
	}
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", user).Delete(&model.DirectoryGroup{}).Error; err != nil || len(rows) == 0 {
			return err
		}
		// Two sign-ins of the same user can meet here.
		return tx.Omit("User").Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 500).Error
	})
}

// Held is the condition for what a user owns, or has through a team with one of the roles. Unlike
// Visible, it leaves out what is shared with everyone.
func Held(kind string, user uint, roles ...string) clause.Expression {
	return clause.NamedExpr{
		SQL:  `(user_id = @user OR id IN (SELECT object_id FROM team_shares WHERE kind = @kind AND role IN @roles AND team_id IN (` + mine + `)))`,
		Vars: []any{map[string]any{"user": user, "kind": kind, "roles": roles}},
	}
}
