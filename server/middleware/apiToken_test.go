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
					WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "name"}).AddRow(4, 7, "CI"))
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
