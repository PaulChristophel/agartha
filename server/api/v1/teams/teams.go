// Package teams serves the teams that users share things with.
package teams

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	store "github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxGroups     = 50
	maxSaltGroups = 50
)

// Team is a team with its members.
type Team struct {
	ID          uint   `json:"id"`
	Name        string `json:"name" example:"Web team"`
	Description string `json:"description"`
	// Groups are LDAP groups whose users are members.
	Groups []string `json:"groups" example:"web-admins"`
	// SaltGroups are groups of Salt's external_auth whose permissions the members get.
	SaltGroups []string `json:"salt_groups" example:"agartha/web-restarts"`
	Members    []Member `json:"members"`
	// Member tells whether the caller is in the team.
	Member bool `json:"member"`
	// Editable tells whether the caller may change the team and its members.
	Editable  bool      `json:"editable"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Member is a user in a team.
type Member struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Admin    bool   `json:"admin"`
	// Added tells whether the user was added by hand.
	Added bool `json:"added"`
	// Directory tells whether the user is in one of the LDAP groups of the team.
	Directory bool `json:"directory"`
}

// Input creates or changes a team.
type Input struct {
	Name        string   `json:"name" example:"Web team"`
	Description string   `json:"description"`
	Groups      []string `json:"groups" example:"web-admins"`
}

// SaltGroupsInput chooses the groups of Salt's external_auth for a team.
type SaltGroupsInput struct {
	SaltGroups []string `json:"salt_groups" example:"agartha/web-restarts"`
}

// MemberInput adds a user to a team.
type MemberInput struct {
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
}

// User is someone who can be added to a team.
type User struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

type handler struct {
	database *gorm.DB
}

// AddRoutes registers the team routes.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	h := handler{database: database}
	rg.GET("/teams", h.list)
	rg.POST("/teams", middleware.AdministrationRequired(), h.create)
	rg.GET("/teams/:id", h.get)
	rg.PUT("/teams/:id", h.update)
	rg.DELETE("/teams/:id", middleware.AdministrationRequired(), h.remove)
	rg.PUT("/teams/:id/salt_groups", middleware.AdministrationRequired(), h.setSaltGroups)
	rg.GET("/teams/users", h.users)
	rg.POST("/teams/:id/members", h.addMember)
	rg.DELETE("/teams/:id/members/:user", h.removeMember)
}

// list retrieves teams with their members.
//
//	@Summary		List teams.
//	@Description	Returns the teams of the caller with their members. Superusers get all with all=true.
//	@Tags			Teams
//	@Produce		json
//	@Param			all	query		bool	false	"All teams, for superusers"
//	@Success		200	{array}		Team
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/teams [get]
//	@Security		Bearer
func (h handler) list(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	query := h.database.WithContext(c.Request.Context()).Order("lower(name)")
	if c.Query("all") == "true" {
		if !user.IsSuperuser {
			httputil.NewError(c, http.StatusForbidden, "Only superusers can see all teams.")
			return
		}
	} else {
		mine, err := store.Of(c.Request.Context(), h.database, user.ID)
		if err != nil {
			fail(c, "list", err)
			return
		}
		query = query.Where("id IN ?", mine)
	}
	var stored []model.Team
	if err := query.Find(&stored).Error; err != nil {
		fail(c, "list", err)
		return
	}
	teams, err := h.describe(c, user, stored)
	if err != nil {
		fail(c, "list", err)
		return
	}
	c.JSON(http.StatusOK, teams)
}

// get retrieves one team.
//
//	@Summary		Get a team.
//	@Description	Returns a team of the caller with its members. Superusers can get all teams.
//	@Tags			Teams
//	@Produce		json
//	@Param			id	path		int	true	"Team ID"
//	@Success		200	{object}	Team
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@Router			/api/v1/teams/{id} [get]
//	@Security		Bearer
func (h handler) get(c *gin.Context) {
	if user, team, _, ok := h.find(c); ok {
		h.answer(c, user, team, http.StatusOK)
	}
}

// create adds a team.
//
//	@Summary		Create a team.
//	@Description	Only superusers can create teams. Users in the LDAP groups become members at their next sign-in, or right away if they were in them at the last one.
//	@Tags			Teams
//	@Accept			json
//	@Produce		json
//	@Param			team	body		Input	true	"The team"
//	@Success		201		{object}	Team
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Router			/api/v1/teams [post]
//	@Security		Bearer
func (h handler) create(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	h.save(c, user, model.Team{}, input, http.StatusCreated)
}

// update changes a team.
//
//	@Summary		Change a team.
//	@Description	The admins of a team and superusers can change its name, description and LDAP groups.
//	@Tags			Teams
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int		true	"Team ID"
//	@Param			team	body		Input	true	"The team"
//	@Success		200		{object}	Team
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Router			/api/v1/teams/{id} [put]
//	@Security		Bearer
func (h handler) update(c *gin.Context) {
	user, team, ok := h.findEditable(c)
	if !ok {
		return
	}
	input, ok := bindInput(c)
	if !ok {
		return
	}
	h.save(c, user, team, input, http.StatusOK)
}

func (h handler) save(c *gin.Context, user model.AuthUser, team model.Team, input Input, status int) {
	groups := map[string]string{}
	for _, name := range input.Groups {
		if name = strings.TrimSpace(name); name != "" {
			groups[store.MatchGroup(name)] = name
		}
	}
	summary := input.Name
	if team.ID != 0 && team.Name != input.Name {
		summary = team.Name + ", now " + input.Name
	}
	if len(input.Groups) > 0 {
		summary += ", LDAP groups " + strings.Join(input.Groups, "; ")
	}
	audit.From(c).Describe("%s", summary)
	team.Name, team.Description, team.UpdatedAt = input.Name, input.Description, time.Now()
	err := store.Change(c.Request.Context(), h.database, team.ID, func(tx *gorm.DB) error {
		if err := tx.Save(&team).Error; err != nil {
			return err
		}
		if err := tx.Where("team_id = ?", team.ID).Delete(&model.TeamGroup{}).Error; err != nil || len(groups) == 0 {
			return err
		}
		rows := make([]model.TeamGroup, 0, len(groups))
		for match, name := range groups {
			rows = append(rows, model.TeamGroup{TeamID: team.ID, Match: match, Name: name})
		}
		return tx.Omit("Team").Create(&rows).Error
	})
	if problem, ok := errors.AsType[*pgconn.PgError](err); ok && problem.Code == "23505" {
		httputil.NewError(c, http.StatusBadRequest, "There is already a team with this name.")
		return
	}
	if err != nil {
		fail(c, "save", err)
		return
	}
	h.answer(c, user, team, status)
}

// setSaltGroups chooses what the members of a team may run in Salt.
//
//	@Summary		Choose the Salt groups of a team.
//	@Description	Gives the members of a team the permissions of groups in Salt's external_auth whose names start with "agartha/". Only superusers can do this. New permissions count from the next sign-in to Salt; members who lose some are signed out.
//	@Tags			Teams
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int				true	"Team ID"
//	@Param			groups	body		SaltGroupsInput	true	"The groups"
//	@Success		200		{object}	Team
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Router			/api/v1/teams/{id}/salt_groups [put]
//	@Security		Bearer
func (h handler) setSaltGroups(c *gin.Context) {
	user, team, ok := h.findEditable(c)
	if !ok {
		return
	}
	var input SaltGroupsInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&input); err != nil || input.SaltGroups == nil {
		httputil.NewError(c, http.StatusBadRequest, "The Salt groups are not valid JSON.")
		return
	}
	names := slices.Compact(slices.Sorted(slices.Values(input.SaltGroups)))
	if len(names) > maxSaltGroups {
		httputil.NewError(c, http.StatusBadRequest, "A team can have at most 50 Salt groups.")
		return
	}
	rows := make([]model.TeamSaltGroup, len(names))
	for i, name := range names {
		if !store.IsSaltGroup(name) {
			httputil.NewError(c, http.StatusBadRequest, "Only Salt groups whose names start with "+store.SaltPrefix+" can be given to a team.")
			return
		}
		rows[i] = model.TeamSaltGroup{TeamID: team.ID, Name: name}
	}
	audit.From(c).Describe("%s: %s", team.Name, cmp.Or(strings.Join(names, "; "), "none"))
	err := store.Change(c.Request.Context(), h.database, team.ID, func(tx *gorm.DB) error {
		if err := tx.Where("team_id = ?", team.ID).Delete(&model.TeamSaltGroup{}).Error; err != nil || len(rows) == 0 {
			return err
		}
		return tx.Omit("Team").Create(&rows).Error
	})
	if err != nil {
		fail(c, "change", err)
		return
	}
	h.answer(c, user, team, http.StatusOK)
}

// remove deletes a team.
//
//	@Summary		Delete a team.
//	@Description	Only superusers can delete teams. What was shared with the team stays with its owners.
//	@Tags			Teams
//	@Param			id	path	int	true	"Team ID"
//	@Success		204
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Router			/api/v1/teams/{id} [delete]
//	@Security		Bearer
func (h handler) remove(c *gin.Context) {
	_, team, ok := h.findEditable(c)
	if !ok {
		return
	}
	// The database deletes its members and shares too.
	err := store.Change(c.Request.Context(), h.database, team.ID, func(tx *gorm.DB) error {
		return tx.Delete(&model.Team{}, team.ID).Error
	})
	if err != nil {
		fail(c, "delete", err)
		return
	}
	c.Status(http.StatusNoContent)
}

// users lists who can be added to teams.
//
//	@Summary		List users to add to a team.
//	@Description	Returns everyone who signed in to Agartha before, for superusers and the admins of teams.
//	@Tags			Teams
//	@Produce		json
//	@Success		200	{array}		User
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Router			/api/v1/teams/users [get]
//	@Security		Bearer
func (h handler) users(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	database := h.database.WithContext(c.Request.Context())
	if !user.IsSuperuser {
		var administers int64
		if err := database.Model(&model.TeamMember{}).Where("user_id = ? AND admin", user.ID).Count(&administers).Error; err != nil {
			fail(c, "load", err)
			return
		}
		if administers == 0 {
			httputil.NewError(c, http.StatusForbidden, "Only team admins can see who can be added.")
			return
		}
	}
	var stored []model.AuthUser
	if err := database.Where("is_active").Order("lower(username)").Find(&stored).Error; err != nil {
		fail(c, "load", err)
		return
	}
	users := make([]User, len(stored))
	for i, item := range stored {
		users[i] = User{Username: item.Username, Name: strings.TrimSpace(item.FirstName + " " + item.LastName)}
	}
	c.JSON(http.StatusOK, users)
}

// addMember adds a user to a team by hand.
//
//	@Summary		Add a member to a team.
//	@Description	Adds a user, or changes whether a member is an admin of the team. The user must have signed in to Agartha before.
//	@Tags			Teams
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"Team ID"
//	@Param			member	body		MemberInput	true	"The member"
//	@Success		200		{object}	Team
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		403		{object}	httputil.HTTPError403
//	@Failure		404		{object}	httputil.HTTPError404
//	@Router			/api/v1/teams/{id}/members [post]
//	@Security		Bearer
func (h handler) addMember(c *gin.Context) {
	user, team, ok := h.findEditable(c)
	if !ok {
		return
	}
	var input MemberInput
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The member is not valid JSON.")
		return
	}
	role := "member"
	if input.Admin {
		role = "admin"
	}
	audit.From(c).Describe("%s: %s as %s", team.Name, input.Username, role)
	var added model.AuthUser
	database := h.database.WithContext(c.Request.Context())
	err := database.Where("username = ? AND is_active", input.Username).First(&added).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusBadRequest, "No active user has this name. Users appear once they signed in to Agartha.")
		return
	}
	if err == nil {
		err = database.Omit("Team", "User").
			Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "team_id"}, {Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"admin"})}).
			Create(&model.TeamMember{TeamID: team.ID, UserID: added.ID, Admin: input.Admin}).Error
	}
	if err != nil {
		fail(c, "change", err)
		return
	}
	h.answer(c, user, team, http.StatusOK)
}

// removeMember removes a user who was added by hand.
//
//	@Summary		Remove a member from a team.
//	@Description	Removes a member who was added by hand. Members can also remove themselves. Those who are in an LDAP group of the team stay members through it.
//	@Tags			Teams
//	@Param			id		path	int	true	"Team ID"
//	@Param			user	path	int	true	"User ID"
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		404	{object}	httputil.HTTPError404
//	@Router			/api/v1/teams/{id}/members/{user} [delete]
//	@Security		Bearer
func (h handler) removeMember(c *gin.Context) {
	user, team, editable, ok := h.find(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("user"), 10, 63)
	if err != nil {
		httputil.NewError(c, http.StatusNotFound, "Member not found.")
		return
	}
	if !editable && uint(id) != user.ID {
		httputil.NewError(c, http.StatusForbidden, "Only the admins of the team can remove others.")
		return
	}
	database := h.database.WithContext(c.Request.Context())
	var member model.AuthUser
	if err := database.Limit(1).Find(&member, id).Error; err != nil {
		fail(c, "change", err)
		return
	}
	audit.From(c).Describe("%s: %s", team.Name, member.Username)
	var removed int64
	err = store.Change(c.Request.Context(), h.database, team.ID, func(tx *gorm.DB) error {
		result := tx.Where("team_id = ? AND user_id = ?", team.ID, id).Delete(&model.TeamMember{})
		removed = result.RowsAffected
		return result.Error
	})
	switch {
	case err != nil:
		fail(c, "change", err)
	case removed == 0:
		httputil.NewError(c, http.StatusBadRequest, "This user wasn't added by hand. Members from an LDAP group leave with the group.")
	default:
		c.Status(http.StatusNoContent)
	}
}

// find loads the requested team and tells whether the caller may change it. A team that the caller
// isn't in looks like a missing one.
func (h handler) find(c *gin.Context) (model.AuthUser, model.Team, bool, bool) {
	var team model.Team
	user, ok := currentUser(c)
	if !ok {
		return user, team, false, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err != nil {
		httputil.NewError(c, http.StatusNotFound, "Team not found.")
		return user, team, false, false
	}
	database := h.database.WithContext(c.Request.Context())
	editable := user.IsSuperuser
	if !editable {
		mine, err := store.Of(c.Request.Context(), h.database, user.ID)
		if err != nil {
			fail(c, "load", err)
			return user, team, false, false
		}
		database = database.Where("id IN ?", mine)
	}
	err = database.First(&team, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httputil.NewError(c, http.StatusNotFound, "Team not found.")
		return user, team, false, false
	}
	if err == nil && !editable {
		var member model.TeamMember
		err = h.database.WithContext(c.Request.Context()).
			Where("team_id = ? AND user_id = ?", team.ID, user.ID).Limit(1).Find(&member).Error
		editable = member.Admin
	}
	if err != nil {
		fail(c, "load", err)
		return user, team, false, false
	}
	audit.From(c).Describe("%s", team.Name)
	return user, team, editable, true
}

func (h handler) findEditable(c *gin.Context) (model.AuthUser, model.Team, bool) {
	user, team, editable, ok := h.find(c)
	if ok && !editable {
		httputil.NewError(c, http.StatusForbidden, "Only the admins of the team can change it.")
		return user, team, false
	}
	return user, team, ok
}

func (h handler) answer(c *gin.Context, user model.AuthUser, team model.Team, status int) {
	teams, err := h.describe(c, user, []model.Team{team})
	if err != nil {
		fail(c, "load", err)
		return
	}
	c.JSON(status, teams[0])
}

// describe adds the groups and members to teams.
func (h handler) describe(c *gin.Context, user model.AuthUser, stored []model.Team) ([]Team, error) {
	teams := make([]Team, len(stored))
	if len(stored) == 0 {
		return teams, nil
	}
	ids, index := make([]uint, len(stored)), make(map[uint]*Team, len(stored))
	for i, team := range stored {
		ids[i] = team.ID
		teams[i] = Team{
			ID: team.ID, Name: team.Name, Description: team.Description, Groups: []string{}, SaltGroups: []string{}, Members: []Member{},
			Editable: user.IsSuperuser, CreatedAt: team.CreatedAt, UpdatedAt: team.UpdatedAt,
		}
		index[team.ID] = &teams[i]
	}
	database := h.database.WithContext(c.Request.Context())
	var groups []model.TeamGroup
	if err := database.Where("team_id IN ?", ids).Order("match").Find(&groups).Error; err != nil {
		return nil, err
	}
	for _, group := range groups {
		index[group.TeamID].Groups = append(index[group.TeamID].Groups, group.Name)
	}
	var saltGroups []model.TeamSaltGroup
	if err := database.Where("team_id IN ?", ids).Order("name").Find(&saltGroups).Error; err != nil {
		return nil, err
	}
	for _, group := range saltGroups {
		index[group.TeamID].SaltGroups = append(index[group.TeamID].SaltGroups, group.Name)
	}
	var members []struct {
		Member
		TeamID uint
	}
	err := database.Raw(`
		SELECT m.team_id, u.id AS user_id, u.username, trim(u.first_name || ' ' || u.last_name) AS name,
			bool_or(m.admin) AS admin, bool_or(m.added) AS added, bool_or(NOT m.added) AS directory
		FROM (
			SELECT team_id, user_id, admin, true AS added FROM team_members
			UNION ALL SELECT g.team_id, d.user_id, false, false FROM `+store.ByGroup+`
		) m JOIN auth_user u ON u.id = m.user_id
		WHERE m.team_id IN ? AND u.is_active
		GROUP BY m.team_id, u.id
		ORDER BY lower(u.username)`, ids).Scan(&members).Error
	if err != nil {
		return nil, err
	}
	for _, member := range members {
		team := index[member.TeamID]
		team.Members = append(team.Members, member.Member)
		if member.UserID == user.ID {
			team.Member = true
			team.Editable = team.Editable || member.Admin
		}
	}
	return teams, nil
}

func bindInput(c *gin.Context) (Input, bool) {
	var input Input
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The team is not valid JSON.")
		return input, false
	}
	input.Name, input.Description = strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)
	message := ""
	switch {
	case input.Name == "" || utf8.RuneCountInString(input.Name) > 100:
		message = "A name with at most 100 characters is required."
	case utf8.RuneCountInString(input.Description) > 1000:
		message = "The description has at most 1000 characters."
	case len(input.Groups) > maxGroups:
		message = "A team can have at most 50 LDAP groups."
	}
	for _, name := range input.Groups {
		if len(name) > 1000 || len(store.MatchGroup(name)) > 1000 || strings.ContainsAny(name, "\r\n\x00") {
			message = "The name of an LDAP group is not valid."
		}
	}
	if message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return input, false
	}
	return input, true
}

func currentUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
	}
	return user, ok
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" teams", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" teams.")
}
