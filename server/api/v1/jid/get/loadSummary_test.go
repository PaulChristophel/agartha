package jid

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestGetJIDsSummarizesLoads(t *testing.T) {
	alterTime := time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)
	for name, jsonb := range map[string]bool{"jsonb": true, "text": false} {
		t.Run(name, func(t *testing.T) {
			_, mock := installJIDMockDatabase(t, jsonb)
			mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
			mock.ExpectQuery(`SELECT "jid","alter_time" FROM "jids" .*ORDER BY alter_time desc, jid desc LIMIT`).
				WillReturnRows(sqlmock.NewRows([]string{"jid", "alter_time"}).AddRow("2", alterTime).AddRow("1", alterTime))
			mock.ExpectQuery(`SELECT jid, .*load FROM "jids" WHERE jid IN \(\$1,\$2\)`).
				WithArgs("2", "1").
				WillReturnRows(sqlmock.NewRows([]string{"jid", "load"}).
					AddRow("1", `{"tgt":"master","return":{"fun":"runner.state.orch","user":"bob","fun_args":["deploy"]}}`).
					AddRow("2", `{"fun":"test.ping","user":"ann","arg":["web",{"__kwarg__":true,"password":"abc","test":true}],"tgt":["a","b","c","d"],"tgt_type":"list"}`))

			response := serveJIDRequest("/jid?load_summary=true")

			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.JSONEq(t, `{
				"paging":{"per_page":50,"num_pages":1,"count":2,"next":"","previous":""},
				"results":[
					{"jid":"2","alter_time":"2026-08-31T12:00:00Z","load":{"fun":"test.ping","arguments":"web password=[hidden] test=True","user":"ann","tgt":["a","b","c"],"tgt_type":"list","tgt_count":4}},
					{"jid":"1","alter_time":"2026-08-31T12:00:00Z","load":{"fun":"runner.state.orch","arguments":"deploy","user":"bob","tgt":"master"}}
				]
			}`, response.Body.String())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGetJIDsReturnsDatabaseErrors(t *testing.T) {
	_, mock := installJIDMockDatabase(t, true)
	mock.ExpectQuery(`SELECT count`).WillReturnError(errors.New("connection lost"))
	response := serveJIDRequest("/jid")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.NotContains(t, response.Body.String(), "connection lost")
}

func TestSummaryTellsSaltSSH(t *testing.T) {
	load := map[string]any{"jid": "1", "tgt": "pi*", "tgt_type": "glob", "user": "root", "fun": "test.ping", "arg": []any{}}
	summary := map[string]any{"tgt": "pi*", "tgt_type": "glob", "user": "root", "fun": "test.ping", "salt_ssh": true}
	require.Equal(t, summary, summarizeLoad(load))
	// As the database summarizes JSONB.
	require.Equal(t, summary, summarizeLoad(map[string]any{"tgt": "pi*", "tgt_type": "glob", "user": "root", "fun": "test.ping", "arg": []any{}, "salt_ssh": true}))
	load["cmd"] = "publish"
	require.NotContains(t, summarizeLoad(load), "salt_ssh")
}
