//go:build integration

package tokens

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const jobsSchema = "service_job_tokens_test"

// Tokens of service accounts reach the jobs that the account can use, whatever the superuser sees.
func TestServiceAccountJobTokens(t *testing.T) {
	address := os.Getenv("AGARTHA_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("AGARTHA_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "/agartha_migration_test", parsed.Path, "only a disposable database may be used")
	query := parsed.Query()
	query.Set("search_path", jobsSchema)
	parsed.RawQuery = query.Encode()
	database, err := gorm.Open(postgres.Open(parsed.String()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	reset := func() { require.NoError(t, database.Exec("DROP SCHEMA IF EXISTS "+jobsSchema+" CASCADE").Error) }
	reset()
	t.Cleanup(func() {
		reset()
		if pool, err := database.DB(); err == nil {
			_ = pool.Close()
		}
	})
	require.NoError(t, database.Exec("CREATE SCHEMA "+jobsSchema).Error)
	require.NoError(t, database.AutoMigrate(&model.AuthUser{}, &model.UserSettings{}, &model.APIToken{}, &model.JobTemplate{},
		&model.Team{}, &model.TeamMember{}, &model.TeamGroup{}, &model.DirectoryGroup{}, &model.TeamShare{}))

	user := func(name string, service bool) model.AuthUser {
		account := model.AuthUser{Username: name, IsActive: true, TwoFactorExempt: service}
		require.NoError(t, database.Create(&account).Error)
		require.NoError(t, database.Omit("User").Create(&model.UserSettings{UserID: account.ID, Token: "t", SaltPermissions: "[]"}).Error)
		return account
	}
	root, cloud, person := user("root", false), user("cloud", true), user("ann", false)
	require.NoError(t, database.Model(&root).Update("is_superuser", true).Error)
	job := func(name string, owner uint, shared bool) uint {
		stored := model.JobTemplate{Name: name, UserID: owner, Shared: shared}
		require.NoError(t, database.Omit("User", "EditedBy").Create(&stored).Error)
		return stored.ID
	}
	hidden := job("Private of root", root.ID, false)
	own, everyone, team := job("own", cloud.ID, false), job("Everyone", root.ID, true), job("team", root.ID, false)
	require.NoError(t, database.Exec("INSERT INTO teams (id, name) VALUES (1, 'services')").Error)
	require.NoError(t, database.Exec("INSERT INTO team_members (team_id, user_id) VALUES (1, ?)", cloud.ID).Error)
	require.NoError(t, database.Exec("INSERT INTO team_shares (team_id, kind, object_id, role) VALUES (1, ?, ?, 'use')", model.SharedJob, team).Error)

	gin.SetMode(gin.TestMode)
	send := func(as model.AuthUser, method, path, body string) *httptest.ResponseRecorder {
		router := gin.New()
		AddRoutes(router.Group("", func(c *gin.Context) { c.Set("auth_user", as) }), database,
			func() config.APITokenOptions { return config.APITokenOptions{MaxDays: 365} })
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		return response
	}
	create := func(as, owner model.AuthUser, job uint) *httptest.ResponseRecorder {
		return send(as, http.MethodPost, "/tokens", fmt.Sprintf(`{"name":"CI","days":30,"access":"run","user_id":%d,"saved_job_ids":[%d]}`, owner.ID, job))
	}

	list := fmt.Sprintf("/tokens/jobs?user_id=%d", cloud.ID)
	response := send(root, http.MethodGet, list, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var offered []Job
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &offered))
	require.Equal(t, []Job{{ID: everyone, Name: "Everyone"}, {ID: own, Name: "own"}, {ID: team, Name: "team"}}, offered)
	require.Equal(t, http.StatusForbidden, send(person, http.MethodGet, list, "").Code)
	require.Equal(t, http.StatusBadRequest, send(root, http.MethodGet, "/tokens/jobs", "").Code)
	require.Equal(t, http.StatusBadRequest, send(root, http.MethodGet, fmt.Sprintf("/tokens/jobs?user_id=%d", person.ID), "").Code)

	for _, job := range offered {
		response := create(root, cloud, job.ID)
		require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	}
	// Seeing a job doesn't let the superuser give it to an account that can't use it.
	response = create(root, cloud, hidden)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "isn't shared with cloud")
	require.Equal(t, http.StatusCreated, create(root, root, hidden).Code)
	require.Equal(t, http.StatusBadRequest, create(root, person, everyone).Code)
	require.Equal(t, http.StatusForbidden, create(person, cloud, everyone).Code)

	var tokens []model.APIToken
	require.NoError(t, database.Where("user_id = ?", cloud.ID).Order("id").Find(&tokens).Error)
	require.Len(t, tokens, 3)
	require.Equal(t, model.TokenRuns, tokens[0].Access)
	require.Equal(t, []uint{everyone}, tokens[0].SavedJobIDs)
}
