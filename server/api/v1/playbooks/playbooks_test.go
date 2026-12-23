package playbooks

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/gitsource"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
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
		follows    bool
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
		{name: "keeps the contents of what follows a repository", owner: callerID, follows: true, content: newYAML, wantStatus: 400, wantBody: "follows a Git repository"},
		{name: "rejects what isn't a playbook", owner: callerID, content: "a: b", wantStatus: 400, wantBody: "A playbook must be a list of plays."},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := mockDatabase(t)
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username", "is_active", "is_superuser"}).AddRow(callerID, "caller", true, test.superuser))
			now := time.Now()
			mock.ExpectQuery(`SELECT \* FROM "playbooks" WHERE \(+user_id = \$1 OR shared OR id IN .*\) AND "playbooks"."id" = \$5`).
				WithArgs(callerID, model.SharedPlaybook, callerID, callerID, 3, 1).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "shared", "version", "created_at", "updated_at"}).
					AddRow(3, "Old", test.owner, test.shared, 2, now, now))
			sources := sqlmock.NewRows([]string{"playbook_id", "url", "user_id"})
			if test.follows {
				sources.AddRow(3, "https://git.example/a/b", otherID)
			}
			mock.ExpectQuery(`SELECT \* FROM "playbook_sources"`).WillReturnRows(sources)
			if test.follows {
				mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			}
			mock.ExpectQuery(`SELECT \* FROM "auth_user"`).WillReturnRows(
				sqlmock.NewRows([]string{"id", "username"}).AddRow(test.owner, "owner"))
			shares := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"object_id", "team_id", "team", "role", "mine"}) }
			mock.ExpectQuery(`FROM team_shares`).WillReturnRows(shares())
			if test.wantStatus == 200 || test.wantStatus == 409 || test.follows {
				mock.ExpectBegin()
				mock.ExpectQuery(`SELECT \* FROM "playbook_versions" WHERE playbook_id = \$1 AND version = \$2`).
					WillReturnRows(sqlmock.NewRows([]string{"playbook_id", "version", "content"}).AddRow(3, 2, oldYAML))
			}
			if test.follows {
				mock.ExpectRollback()
			} else if test.wantStatus == 200 || test.wantStatus == 409 {
				mock.ExpectExec(`UPDATE "playbooks" SET .* WHERE version = \$6 AND "id" = \$7`).
					WillReturnResult(sqlmock.NewResult(0, test.matched))
				if test.shared && test.matched > 0 {
					// The request doesn't share it any more.
					mock.ExpectExec(`DELETE FROM "team_shares"`).WithArgs(model.SharedPlaybook, 3).WillReturnResult(sqlmock.NewResult(0, 0))
				}
				if test.wantStatus == 409 {
					mock.ExpectRollback()
				} else {
					if test.content != oldYAML {
						mock.ExpectQuery(`INSERT INTO "playbook_versions"`).
							WithArgs(3, 3, newYAML, sqlmock.AnyArg(), "", "", callerID).
							WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
					}
					mock.ExpectCommit()
					mock.ExpectQuery(`FROM team_shares`).WillReturnRows(shares())
				}
			}

			router := gin.New()
			AddRoutes(router.Group("", func(c *gin.Context) {
				c.Set("user_id", uint(callerID))
				c.Set("username", "caller")
			}, middleware.ActiveUserRequired(database)), database, NewSyncer(&gitsource.Follower{Database: database, Client: gitsource.NewClient(nil), Log: zap.NewNop()}), func() string { return "" })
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

func TestAnalyze(t *testing.T) {
	found := analyze("", "- hosts: all\n- hosts: [web, localhost]\n- hosts: 'db:!old,web'\n", nil)
	require.Equal(t, []string{"web", "db", "old"}, found.groups)
	require.Empty(t, found.warnings)

	found = analyze("", "- hosts: '{{ target }}'\n  roles: [nginx]\n- import_playbook: other.yml\n- hosts: web*\n", nil)
	require.Empty(t, found.groups)
	require.Len(t, found.warnings, 4)
	require.Contains(t, found.warnings[0], "Line 1: Agartha can't tell")
	require.Contains(t, found.warnings[1], "roles aren't copied")
	require.Contains(t, found.warnings[2], "Upload the whole project")

	site := "- import_playbook: plays/db.yml\n- import_playbook: gone.yml\n- hosts: web\n  roles: [nginx]\n"
	files := &project{files: map[string]projectFile{
		"site.yml":                     {data: []byte(site)},
		"plays/db.yml":                 {data: []byte("- hosts: db\n- import_playbook: ../site.yml\n")},
		"requirements.yml":             {data: []byte("collections: [{name: a.b}]\nroles: [{src: c.d}]\n")},
		"plays/roles/requirements.yml": {data: []byte("- src: e.f\n")},
		"roles/requirements.yaml":      {data: []byte("collections: []\n")},
		"roles/web/requirements.yml":   {data: []byte("- src: g.h\n")},
		"collections/requirements.yml": {data: []byte(": [")},
	}}
	found = analyze("site.yml", site, files)
	require.Equal(t, []string{"db", "web"}, found.groups)
	require.Equal(t, []Requirement{{"requirements.yml", "role"}, {"requirements.yml", "collection"}}, found.requirements)
	require.Len(t, found.warnings, 4)
	require.Contains(t, found.warnings[0], "site.yml, line 2: the imported playbook isn't in the project")
	require.Contains(t, found.warnings[1], "collections/requirements.yml isn't installed, because it's not valid YAML")
	require.Contains(t, found.warnings[2], "plays/roles/requirements.yml isn't installed, because it's neither")
	require.Contains(t, found.warnings[3], "roles/web/requirements.yml isn't installed, because it's neither")

	requirements, _ := files.requirements("plays/db.yml")
	require.Equal(t, Requirement{"plays/roles/requirements.yml", "role"}, requirements[0])
}

func TestProject(t *testing.T) {
	role := "- template: {src: t.j2, dest: /tmp/t}\n"
	imported, err := importProject("repo", zipFile(t, map[string]string{
		"repo-abc/":                         "",
		"repo-abc/other.yml":                oldYAML,
		"repo-abc/site.yml":                 newYAML,
		"repo-abc/with space.yml":           newYAML,
		"repo-abc/roles/web/tasks/main.yml": role,
		"repo-abc/.git/config":              "x",
		"repo-abc/link@":                    "/etc/passwd",
	}), "")
	require.NoError(t, err)
	require.Equal(t, "site.yml", imported.Entry)
	require.Equal(t, newYAML, imported.Content)
	require.Equal(t, []string{"site.yml", "other.yml"}, imported.Entries)
	require.Equal(t, []string{"other.yml", "roles/web/tasks/main.yml", "site.yml", "with space.yml"}, imported.Files)
	require.Contains(t, imported.Warnings[0], "Left out 1 symbolic links")

	input := Input{Archive: imported.Archive, Entry: "other.yml", Content: "ignored"}
	require.NoError(t, input.normalize())
	require.Equal(t, oldYAML, input.Content)
	require.Equal(t, imported.Archive, input.Archive, "saving must not change the archive")
	for _, entry := range []string{"", "gone.yml", "with space.yml", "roles/web/tasks/main.yml"} {
		input.Entry = entry
		require.Error(t, input.normalize(), entry)
	}

	// A folder that holds everything stays when the project is saved.
	nested, err := importProject("", zipFile(t, map[string]string{"top/ansible/site.yml": oldYAML}), "")
	require.NoError(t, err)
	require.Equal(t, "ansible/site.yml", nested.Entry)
	require.NoError(t, (&Input{Archive: nested.Archive, Entry: nested.Entry}).normalize())
	nested, err = importProject("", zipFile(t, map[string]string{"top/ansible/site.yml": oldYAML, "top/x": "x"}), "/ansible/")
	require.NoError(t, err)
	require.Equal(t, []string{"site.yml"}, nested.Files)

	noise := make([]byte, maxArchiveSize+1)
	_, err = rand.Read(noise)
	require.NoError(t, err)
	for message, files := range map[string]map[string]string{
		"unsafe path":             {"../site.yml": oldYAML, "x": ""},
		"holds no playbook":       {"tasks.yml": role},
		"at most 300 KB":          {"site.yml": oldYAML, "big": string(noise)},
		"is larger than 10 MB":    {"site.yml": oldYAML, "zeros": strings.Repeat("0", maxProjectSize)},
		"no files in that folder": {},
	} {
		_, err := importProject("", zipFile(t, files), "")
		require.ErrorContains(t, err, message)
	}
	_, err = importProject("", []byte("text"), "")
	require.ErrorContains(t, err, "not a valid zip archive")
}

func TestChangeProjectFiles(t *testing.T) {
	text := func(value string) *string { return &value }
	original := &project{files: map[string]projectFile{
		"site.yml":          {data: []byte(oldYAML)},
		"hello.sh":          {data: []byte("#!/bin/sh\n"), executable: true},
		"roles/web/old.txt": {data: []byte("x")},
	}}
	archive, err := original.pack()
	require.NoError(t, err)

	input := Input{Archive: archive, Entry: "site.yml", Changes: map[string]*string{
		"site.yml":          text(newYAML),
		"hello.sh":          text("echo changed\n"),
		"roles/web/old.txt": nil,
		"roles/web/new.sh":  text("#!/bin/sh\n"),
		"group_vars/é.yml":  text(""),
	}}
	require.NoError(t, input.normalize())
	require.Equal(t, newYAML, input.Content)
	changed, err := readProject(input.Archive, false, "")
	require.NoError(t, err)
	require.Equal(t, []string{"group_vars/é.yml", "hello.sh", "roles/web/new.sh", "site.yml"}, changed.names())
	require.Equal(t, projectFile{data: []byte("echo changed\n"), executable: true}, changed.files["hello.sh"])
	require.True(t, changed.files["roles/web/new.sh"].executable)
	require.False(t, changed.files["site.yml"].executable)

	for message, changes := range map[string]map[string]*string{
		"can't be used as a file name":        {"../x": text("")},
		"\"/etc/x\" can't be used":            {"/etc/x": text("")},
		"\".git/config\" can't be used":       {".git/config": text("")},
		"hello.sh can't be both":              {"hello.sh/x": text("")},
		"roles can't be both":                 {"roles": text("")},
		"choose a playbook from the project":  {"site.yml": nil},
		"site.yml: a playbook must be a list": {"site.yml": text("a: b")},
		"the project is larger than 10 MB":    {"big": text(strings.Repeat("0", maxProjectSize))},
	} {
		input := Input{Archive: archive, Entry: "site.yml", Changes: changes}
		require.ErrorContains(t, input.normalize(), message)
	}
}

// zipFile makes an archive. Names that end in @ become symbolic links.
func zipFile(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if strings.HasSuffix(name, "@") {
			header.SetMode(fs.ModeSymlink | 0o777)
		}
		file, err := writer.CreateHeader(header)
		require.NoError(t, err)
		_, err = file.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	return buffer.Bytes()
}

func TestRepositoryArchive(t *testing.T) {
	for source, want := range map[string]string{
		"https://github.com/o/r":                        "/o/r/archive/HEAD.zip ",
		"https://github.com/o/r.git":                    "/o/r/archive/HEAD.zip ",
		"https://github.com/o/r/tree/main/a/b":          "/o/r/archive/main.zip /a/b",
		"https://gitlab.com/g/s/p":                      "/g/s/p/-/archive/HEAD/p.zip ",
		"https://gitlab.com/g/s/p/-/tree/v1/a":          "/g/s/p/-/archive/v1/p.zip /a",
		"https://git.example.test/g/p/-/tree/v1":        "/g/p/-/archive/v1/p.zip ",
		"https://github.com/o/r/blob/main/site.yml":     "",
		"https://raw.githubusercontent.com/o/r/m/s.yml": "",
		"https://github.com/o":                          "",
	} {
		address, err := url.Parse(source)
		require.NoError(t, err)
		got := ""
		if archive := repositoryArchive(address); archive != nil {
			got = archive.address.Path + " " + archive.folder
		}
		require.Equal(t, want, got, source)
	}
}

func TestImporter(t *testing.T) {
	var server *httptest.Server
	archive := zipFile(t, map[string]string{"repo-main/README": "x", "repo-main/deploy/site.yml": oldYAML})
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/owner/repo/raw/main/site.yml":
			_, _ = w.Write([]byte(oldYAML))
		case "/owner/repo/archive/main.zip":
			_, _ = w.Write(archive)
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

	imported, err := i.load(t.Context(), server.URL+"/owner/repo/blob/main/site.yml#L3")
	require.NoError(t, err)
	require.Equal(t, Imported{Name: "site", Content: oldYAML}, imported)

	imported, err = i.load(t.Context(), server.URL+"/owner/repo/tree/main/deploy")
	require.NoError(t, err)
	require.Equal(t, "repo", imported.Name)
	require.Equal(t, []string{"site.yml"}, imported.Files)

	for source, message := range map[string]string{
		server.URL + "/away":                                 "importing from 169.254.169.254 is not allowed",
		server.URL + "/plain":                                "must start with https://",
		server.URL + "/page":                                 "a playbook must be a list of plays",
		server.URL + "/missing":                              "404",
		"https://localhost/site.yml":                         "not allowed",
		"file:///etc/passwd":                                 "must start with https://",
		strings.Replace(server.URL, "://", "://user:pw@", 1): "no credentials",
	} {
		_, err := i.load(t.Context(), source)
		require.ErrorContains(t, err, message, source)
	}
	_, err = newImporter(nil).load(t.Context(), server.URL)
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

func TestParseNeedsUTF8(t *testing.T) {
	_, err := parse("\xff\xfe-\x00 \x00h\x00o\x00s\x00t\x00s\x00:\x00 \x00a\x00l\x00l\x00")
	require.ErrorContains(t, err, "UTF-8")
}
