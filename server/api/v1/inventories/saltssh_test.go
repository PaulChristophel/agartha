package inventories

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const deviceList = `{"name":"Pis","tgt":"runner1","tgtType":"devices","devices":{"devices":[{"name":"pi1","address":"192.0.2.1"}]}`

func TestBindSaltSSH(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name      string
		body      string
		superuser bool
		stored    bool
		status    int
	}{
		{name: "superuser switches it on", body: deviceList + `,"saltSsh":true}`, superuser: true, status: http.StatusOK},
		{name: "others can't switch it on", body: deviceList + `,"saltSsh":true}`, status: http.StatusForbidden},
		{name: "others can't switch it off", body: deviceList + `,"saltSsh":false}`, stored: true, status: http.StatusForbidden},
		{name: "others keep it off", body: deviceList + `}`, status: http.StatusOK},
		{name: "superuser switches it off", body: deviceList + `}`, stored: true, superuser: true, status: http.StatusOK},
		{name: "only device lists", body: `{"name":"Web","tgt":"web*","tgtType":"glob","saltSsh":true}`, superuser: true, status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			user := model.AuthUser{ID: 2, IsSuperuser: test.superuser}
			access, err := teams.Load(context.Background(), nil, user, model.SharedInventory)
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPut, "/inventories/1", strings.NewReader(test.body))
			inventory := model.Inventory{ID: 1, UserID: 2, SaltSSH: test.stored}
			_, ok := bind(c, access, &inventory)
			if test.status == http.StatusOK {
				require.True(t, ok, recorder.Body.String())
				require.Equal(t, strings.Contains(test.body, `"saltSsh":true`), inventory.SaltSSH)
				return
			}
			require.False(t, ok)
			require.Equal(t, test.status, recorder.Code, recorder.Body.String())
			require.Equal(t, test.stored, inventory.SaltSSH)
		})
	}
}

func TestEditableWithSaltSSH(t *testing.T) {
	inventory := model.Inventory{ID: 1, UserID: 2, SaltSSH: true}
	owner, err := teams.Load(context.Background(), nil, model.AuthUser{ID: 2}, model.SharedInventory)
	require.NoError(t, err)
	shown := toInventory(inventory, owner)
	require.False(t, shown.Editable)
	require.False(t, shown.Manageable)
	superuser, err := teams.Load(context.Background(), nil, model.AuthUser{ID: 3, IsSuperuser: true}, model.SharedInventory)
	require.NoError(t, err)
	shown = toInventory(inventory, superuser)
	require.True(t, shown.Editable)
	require.True(t, shown.SaltSSH)
}
