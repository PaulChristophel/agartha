package netapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/gin-gonic/gin"
)

const (
	// jobHeader tells the browser the IDs of the jobs that Agartha chose, in the order of the commands.
	jobHeader = "X-Salt-Jid"
	// maxSSHBody is the largest request that is looked into.
	maxSSHBody = 8 << 20
)

// nameSSHJobs gives commands for salt-ssh an ID, because the answer of Salt doesn't tell it. So the
// browser can link to the job, and the audit log knows who started it. Everything else in the request
// stays as it is, and so does a request that isn't a JSON list of commands.
func nameSSHJobs(c *gin.Context) {
	if mediaType, _, _ := mime.ParseMediaType(c.ContentType()); mediaType != "application/json" || c.Request.Body == nil {
		return
	}
	original := c.Request.Body
	body, err := io.ReadAll(io.LimitReader(original, maxSSHBody+1))
	rest := io.Reader(original)
	if err != nil {
		rest = brokenReader{err}
	}
	restore := func(content []byte, rest io.Reader) {
		c.Request.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(content), rest), original}
	}
	restore(body, rest)
	var commands []map[string]json.RawMessage
	if err != nil || len(body) > maxSSHBody || json.Unmarshal(body, &commands) != nil {
		return
	}
	var jids []string
	for _, command := range commands {
		var client string
		if _, chosen := command["jid"]; chosen || json.Unmarshal(command["client"], &client) != nil || client != "ssh" {
			continue
		}
		jid := saltapi.NextJID(time.Now())
		command["jid"] = json.RawMessage(`"` + jid + `"`)
		jids = append(jids, jid)
	}
	if len(jids) == 0 {
		return
	}
	named, err := json.Marshal(commands)
	if err != nil {
		return
	}
	restore(named, bytes.NewReader(nil))
	c.Request.ContentLength = int64(len(named))
	c.Request.Header.Del("Content-Length")
	record := audit.From(c)
	for _, jid := range jids {
		record.AddJob(jid)
	}
	// Who looks at the job while it runs sees who started it.
	record.Save()
	c.Header(jobHeader, strings.Join(jids, ","))
}

type brokenReader struct{ err error }

func (r brokenReader) Read([]byte) (int, error) { return 0, r.err }
