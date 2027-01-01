package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// loads are as Salt 3008 stores them, and whether salt-ssh did.
var loads = map[string]bool{
	`{"jid":"1","tgt":"pi*","tgt_type":"glob","user":"root","fun":"test.ping","arg":[]}`:                                          true,
	`{"jid":"1","tgt":["pi1","pi2"],"tgt_type":"list","user":"root","fun":"state.apply","arg":["a"]}`:                             true,
	`{"jid":"1","tgt":"*","tgt_type":"glob","user":"ann","fun":"test.ping","arg":[],"cmd":"publish","ret":"","kwargs":{}}`:        false,
	`{"jid":"1","tgt":"web1","tgt_type":"glob","fun":"test.ping","arg":[],"id":"web1","cmd":"_return","return":true,"retcode":0}`: false,
	`{"jid":"1","tgt":"master","user":"ann","fun":"runner.test.arg","id":"master","return":{"fun":"runner.test.arg"}}`:            false,
	`{"jid":"1","tgt":"*","tgt_type":"glob","user":"ann","fun":"test.ping","arg":[],"Minions":["web1"]}`:                          false,
	`{"fun":"test.ping"}`: false,
	`[]`:                  false,
	`null`:                false,
}

func TestViaSSH(t *testing.T) {
	for text, want := range loads {
		var load any
		require.NoError(t, json.Unmarshal([]byte(text), &load))
		require.Equal(t, want, ViaSSH(load), text)
	}
}
