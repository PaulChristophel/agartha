package playbooks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	callerID = 7
	otherID  = 8
	oldYAML  = "- hosts: all\n  tasks: []\n"
	newYAML  = "- hosts: localhost\n  tasks: []\n"
)

func TestUpdatePlaybook(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, err := logger.InitLogger(gin.TestMode)
	require.NoError(t, err)

	for _, test := range []struct {
		name       string
		owner      int
		shared     bool
		superuser  bool
		content    string
		matched    int64
		wantStatus int
		wantBody   string
	}{
		{name: "stores changed contents as a new version", owner: callerID, content: newYAML, matched: 1, wantStatus: 200, wantBody: `"content_version":3`},
		{name: "keeps the version when only the name changes", owner: callerID, content: oldYAML, matched: 1, wantStatus: 200, wantBody: `"content_version":2`},
		{name: "refuses to overwrite a newer version", owner: callerID, content: newYAML, matched: 0, wantStatus: 409},
		{name: "keeps shared playbooks of others read-only", owner: otherID, shared: true, wantStatus: 403},
		{name: "lets superusers change shared playbooks", owner: otherID, shared: true, superuser: true, content: newYAML, matched: 1, wantStatus: 200},
		{name: "rejects what isn't a playbook", owner: callerID, content: "a: b", wantStatus: 400, wantBody: "A playbook must be a list of plays."},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username", "is_active", "is_superuser"}).AddRow(callerID, "caller", true, test.superuser))
			now := time.Now()
			mock.ExpectQuery(`SELECT \* FROM "playbooks" WHERE \(user_id = \$1 OR shared\) AND "playbooks"."id" = \$2`).
				WithArgs(callerID, 3, 1).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "shared", "version", "created_at", "updated_at"}).
					AddRow(3, "Old", test.owner, test.shared, 2, now, now))
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username"}).AddRow(test.owner, "owner"))
			if test.wantStatus == 200 || test.wantStatus == 409 {
				mock.ExpectBegin()
				mock.ExpectQuery(`SELECT \* FROM "playbook_versions" WHERE playbook_id = \$1 AND version = \$2`).
					WillReturnRows(sqlmock.NewRows([]string{"playbook_id", "version", "content"}).AddRow(3, 2, oldYAML))
				mock.ExpectExec(`UPDATE "playbooks" SET .* WHERE version = \$6 AND "id" = \$7`).
					WillReturnResult(sqlmock.NewResult(0, test.matched))
				if test.wantStatus == 409 {
					mock.ExpectRollback()
				} else {
					if test.content != oldYAML {
						mock.ExpectQuery(`INSERT INTO "playbook_versions"`).
							WithArgs(3, 3, newYAML, callerID).
							WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
					}
					mock.ExpectCommit()
				}
			}

			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("user_id", uint(callerID))
				c.Set("username", "caller")
			}, middleware.ActiveUserRequired(database)), database, nil)
			body, err := json.Marshal(Input{Name: "New", Content: test.content, Version: 2})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/playbooks/3", strings.NewReader(string(body))))

			require.Equal(t, test.wantStatus, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), test.wantBody)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestParse(t *testing.T) {
	for content, message := range map[string]string{
		"":                             "the playbook is empty",
		"- hosts: [":                   "not valid YAML",
		"- debug: {msg: hi}":           "line 1: a play needs hosts",
		"- hosts: all\n- text":         "line 2: a play must be a mapping",
		strings.Repeat("#", 512<<10+1): "larger than 512 KB",
	} {
		_, err := parse(content)
		require.ErrorContains(t, err, message)
	}
	_, err := parse("- hosts: all\n  vars: {secret: !vault text}\n- import_playbook: other.yml\n")
	require.NoError(t, err)
}

func TestWarnings(t *testing.T) {
	require.Empty(t, warnings("- hosts: all\n- hosts: [web, localhost]\n- hosts: '{{ target }}'\n- hosts: web:all\n"))
	found := warnings("- hosts: webservers\n  roles: [nginx]\n- import_playbook: other.yml\n")
	require.Len(t, found, 3)
	require.Contains(t, found[0], "hosts must be all or localhost")
	require.Contains(t, found[1], "roles")
	require.Contains(t, found[2], "imports another playbook")
}

func TestImporter(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owner/repo/raw/main/site.yml":
			_, _ = w.Write([]byte(oldYAML))
		case "/away":
			http.Redirect(w, r, "https://169.254.169.254/latest", http.StatusFound)
		case "/plain":
			http.Redirect(w, r, strings.Replace(server.URL, "https", "http", 1), http.StatusFound)
		case "/page":
			_, _ = w.Write([]byte("<html></html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	i := newImporter([]string{address.Host})
	i.client.Transport = server.Client().Transport

	name, content, err := i.download(t.Context(), server.URL+"/owner/repo/blob/main/site.yml#L3")
	require.NoError(t, err)
	require.Equal(t, "site", name)
	require.Equal(t, oldYAML, content)

	for source, message := range map[string]string{
		server.URL + "/away":                                 "importing from 169.254.169.254 is not allowed",
		server.URL + "/plain":                                "must start with https://",
		server.URL + "/page":                                 "a playbook must be a list of plays",
		server.URL + "/missing":                              "404",
		"https://localhost/site.yml":                         "not allowed",
		"file:///etc/passwd":                                 "must start with https://",
		strings.Replace(server.URL, "://", "://user:pw@", 1): "no credentials",
	} {
		_, _, err := i.download(t.Context(), source)
		require.ErrorContains(t, err, message, source)
	}
	_, _, err = newImporter(nil).download(t.Context(), server.URL)
	require.ErrorContains(t, err, "turned off")
}

func mockDatabase(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, sqlDB.Close()) })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	return database, mock
}
