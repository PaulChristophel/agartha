package live

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func mocked(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	return database, mock
}

func events(ids ...int) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"id", "tag", "master_id"})
	for _, id := range ids {
		rows.AddRow(id, "salt/auth", "master")
	}
	return rows
}

func TestReaderFindsLateEvents(t *testing.T) {
	database, mock := mocked(t)
	r := &reader{feed: &feed{database: database, table: "salt_events"}}
	next := func() []int64 {
		batch, err := r.next(t.Context())
		require.NoError(t, err)
		require.False(t, batch.Skipped)
		ids := []int64{}
		for _, event := range batch.Events {
			ids = append(ids, event.ID)
		}
		return ids
	}
	mock.ExpectQuery(`SELECT COALESCE\(MAX\(id\), 0\) FROM "salt_events"`).WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(1000))
	mock.ExpectQuery(`SELECT "id" FROM "salt_events"`).WithArgs(800, 1000).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(998).AddRow(1000))
	require.Empty(t, next())
	latest := `SELECT id, tag, master_id, alter_time FROM "salt_events" WHERE id > \$1 ORDER BY id DESC LIMIT \$2`
	mock.ExpectQuery(latest).WithArgs(800, maxRead).WillReturnRows(events(1002, 1000, 998))
	require.Equal(t, []int64{1002}, next())
	// 999 and 1001 were committed later than the ones after them.
	mock.ExpectQuery(latest).WithArgs(802, maxRead).WillReturnRows(events(1002, 1001, 1000, 999, 998))
	require.Equal(t, []int64{999, 1001}, next())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSlowClientsAreTold(t *testing.T) {
	f := &feed{listeners: map[*listener]struct{}{}}
	slow := &listener{batches: make(chan Batch, 1), wants: func(event Event) bool { return event.Tag == "salt/auth" }}
	f.listeners[slow] = struct{}{}
	batch := Batch{Events: []Event{{ID: 1, Tag: "salt/auth"}, {ID: 2, Tag: "minion_start"}}, last: 2}
	f.send(t.Context(), batch)
	f.send(t.Context(), batch)
	// The ID also covers the event that the client doesn't want.
	require.Equal(t, Batch{Events: []Event{{ID: 1, Tag: "salt/auth"}}, last: 2}, <-slow.batches)
	f.send(t.Context(), Batch{Events: []Event{{ID: 3, Tag: "minion_start"}}})
	require.True(t, (<-slow.batches).Skipped)
	f.send(t.Context(), Batch{Events: []Event{{ID: 4, Tag: "minion_start"}}})
	require.Empty(t, slow.batches)
}

func TestStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, mock := mocked(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery(`SELECT COALESCE`).WillReturnRows(sqlmock.NewRows([]string{"max"}).AddRow(5))
	mock.ExpectQuery(`SELECT "id" FROM`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`SELECT id, tag`).WithArgs(3, maxMissed).WillReturnRows(events(5, 4))
	stopping := make(chan struct{})
	router := gin.New()
	AddRoutes(router.Group(""), database, "salt_events", stopping, zap.NewNop())
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = 200 * time.Millisecond
	server.Start()
	defer server.Close()
	request, err := http.NewRequest(http.MethodGet, server.URL+"/salt_event/stream?tag=salt/*", nil)
	require.NoError(t, err)
	request.Header.Set("Last-Event-ID", "3")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	lines := bufio.NewScanner(response.Body)
	text := ""
	for !strings.Contains(text, "data:") && lines.Scan() {
		text += lines.Text() + "\n"
	}
	require.Regexp(t, regexp.MustCompile(`event: events\nid: 5\ndata: \{"events":\[\{"id":4,.*"id":5,.*"skipped":false`), text)
	// Agartha doesn't wait for open streams when it stops.
	close(stopping)
	for lines.Scan() {
		_ = lines.Text()
	}
	require.NoError(t, lines.Err())
}

func TestGlob(t *testing.T) {
	for _, test := range []struct {
		pattern, text string
		want          bool
	}{
		{"", "x", true}, {"salt/job/*/ret/*", "salt/job/1/ret/web1", true}, {"salt/job/*", "salt/auth", false},
		{"a.b", "axb", false}, {"web?", "web1", true}, {"web?", "web12", false}, {"[", "[", true},
	} {
		require.Equal(t, test.want, glob(test.pattern)(test.text), test.pattern)
	}
}
