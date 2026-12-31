package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAPITokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = APITokenPrefix + "abc"
	tokens := `SELECT \* FROM "api_tokens" WHERE hash = \$1 AND \(expires_at IS NULL OR expires_at > now\(\)\)`
	for _, test := range []struct {
		name, method, path, header string
		maxDays                    int
		expect                     func(sqlmock.Sqlmock)
		wantStatus                 int
		wantUser                   string
	}{
		{
			name: "only start and follow jobs", method: http.MethodDelete, path: "/api/v1/tokens/1",
			header: "Bearer " + secret, wantStatus: http.StatusForbidden,
		},
		{
			name: "unknown or expired", method: http.MethodPost, path: "/api/v1/runs", header: "Bearer " + secret,
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(tokens).WithArgs(HashAPIToken(secret), 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "older than the limit", method: http.MethodPost, path: "/api/v1/runs", header: "Bearer " + secret, maxDays: 30,
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(`FROM "api_tokens" WHERE .*expires_at > now\(\).* AND created_at > now\(\) - make_interval\(days => \$2\)`).
					WithArgs(HashAPIToken(secret), 30, 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "signs in as the owner", method: http.MethodPost, path: "/api/v1/runs", header: "Bearer " + secret,
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery(tokens).WithArgs(HashAPIToken(secret), 1).
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name", "access"}).AddRow(4, 7, "CI", "run"))
				mock.ExpectQuery(`SELECT \* FROM "auth_user" WHERE "auth_user"."id" = \$1`).WithArgs(7).
					WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(7, "alice"))
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "api_tokens" SET "last_used_at"=now\(\)`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantStatus: http.StatusNoContent, wantUser: "alice CI",
		},
		{
			name: "leaves sign-in tokens to AuthRequired", method: http.MethodPost, path: "/api/v1/runs",
			header: "Bearer eyJ.x.y", wantStatus: http.StatusNoContent, wantUser: " ",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, mock := authorizationTestDatabase(t)
			if test.expect != nil {
				test.expect(mock)
			}
			router := gin.New()
			user := ""
			handle := func(c *gin.Context) {
				name, _ := APITokenName(c)
				user = c.GetString("username") + " " + name
				c.Status(http.StatusNoContent)
			}
			group := router.Group("/api/v1", APITokenAuth(database, func() int { return test.maxDays }))
			group.POST("/runs", handle)
			group.DELETE("/tokens/:id", handle)
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("Authorization", test.header)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, test.wantStatus, response.Code, response.Body.String())
			require.Equal(t, test.wantUser, user)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAPITokenAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = APITokenPrefix + "abc"
	runs := `SELECT count\(\*\) FROM "job_runs" WHERE \(saved_job_id IN \(\$1,\$2\) OR parent_id IN \(SELECT id FROM job_runs WHERE saved_job_id IN \(\$3,\$4\)\)\)`
	for _, test := range []struct {
		access, jobs, method, route, path string
		found                             int
		want                              bool
	}{
		{access: "run", method: "POST", route: "/runs", path: "/runs", want: true},
		{access: "run", method: "POST", route: "/schedules/:id/run", path: "/schedules/1/run", want: true},
		{access: "run", method: "GET", route: "/salt_minion", path: "/salt_minion"},
		{access: "read", method: "GET", route: "/salt_minion", path: "/salt_minion", want: true},
		{access: "read", method: "GET", route: "/runs/:id", path: "/runs/9", want: true},
		{access: "read", method: "POST", route: "/runs", path: "/runs"},
		{access: "read", method: "POST", route: "/schedules/:id/run", path: "/schedules/1/run"},
		{access: "read", method: "GET", route: "/credentials", path: "/credentials"},
		{access: "", method: "GET", route: "/runs", path: "/runs"},
		{access: "actions", method: "GET", route: "/runs", path: "/runs"},
		{access: "actions", method: "GET", route: "/salt_minion", path: "/salt_minion"},
		{access: "run", jobs: "[3,5]", method: "POST", route: "/runs", path: "/runs", want: true},
		{access: "run", jobs: "[3,5]", method: "POST", route: "/saved_jobs/:id/resolve", path: "/saved_jobs/5/resolve", want: true},
		{access: "run", jobs: "[3,5]", method: "POST", route: "/saved_jobs/:id/resolve", path: "/saved_jobs/4/resolve"},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/saved_jobs/:id", path: "/saved_jobs/3", want: true},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/saved_jobs/:id", path: "/saved_jobs/4"},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/schedules/:id", path: "/schedules/1"},
		{access: "read", method: "GET", route: "/schedules/:id", path: "/schedules/1", want: true},
		{access: "run", jobs: "[3,5]", method: "POST", route: "/schedules/:id/run", path: "/schedules/1/run"},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/schedules", path: "/schedules"},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/runs/:id", path: "/runs/x"},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/runs/:id", path: "/runs/9", found: 1, want: true},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/runs/:id", path: "/runs/8", found: -1},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/runs/:id/stream", path: "/runs/9/stream", found: 1, want: true},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/runs/:id/stream", path: "/runs/8/stream", found: -1},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/jobs/:jid", path: "/jobs/2026", found: 1, want: true},
		{access: "run", jobs: "[3,5]", method: "GET", route: "/jobs/:jid", path: "/jobs/2025", found: -1},
	} {
		t.Run(test.access+test.jobs+" "+test.method+" "+test.path, func(t *testing.T) {
			database, mock := authorizationTestDatabase(t)
			known := runRoutes[test.method+" /api/v1"+test.route] || readRoutes[test.method+" /api/v1"+test.route]
			if known {
				var jobs any
				if test.jobs != "" {
					jobs = []byte(test.jobs)
				}
				mock.ExpectQuery(`FROM "api_tokens"`).WillReturnRows(
					sqlmock.NewRows([]string{"id", "user_id", "name", "access", "saved_job_ids"}).AddRow(4, 7, "CI", test.access, jobs))
				mock.ExpectQuery(`FROM "auth_user"`).WillReturnRows(sqlmock.NewRows([]string{"id", "username"}).AddRow(7, "alice"))
			}
			if test.found != 0 {
				mock.ExpectQuery(runs).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(max(test.found, 0)))
			}
			if test.want {
				mock.ExpectBegin()
				mock.ExpectExec(`UPDATE "api_tokens"`).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			router := gin.New()
			var jobs []uint
			router.Group("/api/v1", APITokenAuth(database, func() int { return 0 })).Handle(test.method, test.route, func(c *gin.Context) {
				jobs = TokenJobs(c)
				c.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(test.method, "/api/v1"+test.path, nil)
			request.Header.Set("Authorization", "Bearer "+secret)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			want := http.StatusForbidden
			if test.want {
				want = http.StatusNoContent
			}
			require.Equal(t, want, response.Code, response.Body.String())
			if test.want && test.jobs != "" {
				require.Equal(t, []uint{3, 5}, jobs)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestReadTokensOnlyRead(t *testing.T) {
	for route := range readRoutes {
		require.Regexp(t, "^GET ", route)
	}
	for route := range jobRoutes {
		require.True(t, runRoutes[route], route)
	}
}
