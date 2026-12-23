package saltargs

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestText(t *testing.T) {
	for _, test := range []struct{ functions, arguments, want string }{
		{`"state.apply"`, `["gtad",{"__kwarg__":true,"test":true}]`, "gtad test=True"},
		{`"state.apply"`, `["gtad","test=True"]`, "gtad test=True"},
		{`"state.apply"`, `[]`, ""},
		{`"state.apply"`, `null`, ""},
		{`"cmd.run"`, `[5,null,1.5,["a","b"]]`, "5 None 1.5 [a, b]"},
		{`"cmd.run"`, `["uptime\nls\n"]`, "uptime …"},
		{`"state.apply"`, `["web",{"__kwarg__":true,"pillar":{"pw":"x"},"saltenv":"base"}]`, "web pillar={…} saltenv=base"},
		{`["state.sls","cmd.run"]`, `[["web"],["uptime"]]`, "state.sls: web; cmd.run: uptime"},
		{`"{state.sls,test.ping}"`, `[["web"],[]]`, "state.sls: web"},
		// Secrets
		{`"shadow.set_password"`, `["root","abc"]`, "[hidden]"},
		{`["test.echo","shadow.set_password"]`, `[["hi"],["root","abc"]]`, "test.echo: hi; shadow.set_password: [hidden]"},
		{`["test.echo","shadow.set_password"]`, `["root","abc"]`, "[hidden]"},
		{`"user.add"`, `["ann",{"password":"abc"}]`, "ann password=[hidden]"},
		{`"cmd.run"`, `["mysql --password abc -u ann"]`, "mysql --password [hidden] -u ann"},
		{`"cmd.run"`, `["mysql","--password","abc"]`, "mysql --password [hidden]"},
	} {
		var functions, arguments any
		require.NoError(t, json.Unmarshal([]byte(test.functions), &functions))
		require.NoError(t, json.Unmarshal([]byte(test.arguments), &arguments))
		require.Equal(t, test.want, Text(Functions(functions), arguments), test.arguments)
	}
}

func TestTextIsShort(t *testing.T) {
	text := Text([]string{"cmd.run"}, []any{strings.Repeat("é", 500)})
	require.Equal(t, maxLength, utf8.RuneCountInString(text))
	require.True(t, strings.HasSuffix(text, "…"))
}
