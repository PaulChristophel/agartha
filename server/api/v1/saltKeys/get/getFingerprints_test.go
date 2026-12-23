package saltKeys

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/PaulChristophel/agartha/server/config"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	pem = "-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkq\nhkiG9w0BAQEF\n-----END PUBLIC KEY-----"
	// These come from salt.utils.crypt.pem_finger of Salt 3008.
	pemFinger = "b1:6a:3a:7c:ad:c8:1e:54:8c:76:3a:fe:84:7d:79:ab:94:53:62:b8:b4:be:6d:d8:a9:d7:1a:24:ca:27:a9:88"
	rawFinger = "ed:ea:af:f3:f1:77:4a:d2:88:86:73:77:0c:6d:64:09:7e:39:1b:c3:62:d7:d6:fb:34:98:2d:df:0e:fd:18:cb"
	cutFinger = "8f:35:34:77:54:5b:71:55:3b:67:95:6c:8a:55:b5:d9:f6:93:98:b5:fb:fc:21:68:8f:64:52:5e:f3:d3:6e:a6"
)

func TestFingerprintEqualsThatOfSalt(t *testing.T) {
	for name, test := range map[string]struct{ key, want string }{
		"PEM":                  {pem, pemFinger},
		"with a last newline":  {pem + "\n", pemFinger},
		"Windows line endings": {strings.ReplaceAll(pem, "\n", "\r\n") + "\r\n", pemFinger},
		"with empty lines":     {"\n" + pem + "\n\n", pemFinger},
		"not PEM":              {"abc\n", rawFinger},
		"without an end":       {"-----BEGIN PUBLIC KEY-----\nabc", cutFinger},
	} {
		t.Run(name, func(t *testing.T) { require.Equal(t, test.want, fingerprint(test.key)) })
	}
}

func TestGetFingerprintsGroupsKeysByState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	database, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}),
		&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	previous := db.DB
	db.DB = database
	SetOptions(config.SaltDBTables{SaltKeys: "salt_keys"})
	t.Cleanup(func() { db.DB = previous; _ = sqlDB.Close() })

	key := strings.ReplaceAll(pem, "\n", `\n`)
	mock.ExpectQuery(`information_schema`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT \* FROM "salt_keys" WHERE bank IN \(\$1,\$2\) AND psql_key IN \(\$3,\$4\)`).
		WithArgs(keysBank, deniedBank, "web1", "new1").
		WillReturnRows(sqlmock.NewRows([]string{"bank", "psql_key", "data"}).
			AddRow(keysBank, "web1", []byte(`{"state":"accepted","pub":"`+key+`"}`)).
			AddRow(keysBank, "new1", []byte(`{"state":"pending","pub":"`+key+`"}`)).
			AddRow(deniedBank, "web1", []byte(`["abc\n","`+key+`"]`)))

	router := gin.New()
	router.POST("/", GetFingerprints)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"minions":["web1","new1"]}`)))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.JSONEq(t, `{"minions":{"web1":"`+pemFinger+`"},"minions_pre":{"new1":"`+pemFinger+`"},"minions_rejected":{},
		"minions_denied":{"web1":["`+rawFinger+`","`+pemFinger+`"]}}`, response.Body.String())
	require.NoError(t, mock.ExpectationsWereMet())
}
