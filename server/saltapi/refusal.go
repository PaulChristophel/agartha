package saltapi

import (
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

// RefusedError tells why Salt didn't accept a command, for users to read.
type RefusedError string

func (e RefusedError) Error() string { return string(e) }

// maxRefusal limits how much of an error page is read.
const maxRefusal = 64 << 10

var (
	// salt-api answers errors with a page of CherryPy, which has the message in its only paragraph.
	refusalText    = regexp.MustCompile(`(?s)<p>(.*?)</p>`)
	disabledClient = regexp.MustCompile(`^Client disabled: '([a-z_]+)'`)
)

// Refusal reads from an answer with status 400 why Salt didn't accept a command. It is empty if the
// answer doesn't tell.
func Refusal(body io.Reader) string {
	page, err := io.ReadAll(io.LimitReader(body, maxRefusal))
	if err != nil {
		return ""
	}
	found := refusalText.FindSubmatch(page)
	if found == nil {
		return ""
	}
	text := strings.TrimSpace(html.UnescapeString(string(found[1])))
	if client := disabledClient.FindStringSubmatch(text); client != nil {
		return fmt.Sprintf("Salt doesn't allow the client %[1]q. Whoever looks after Salt has to add %[1]s to netapi_enable_clients in the configuration of the Salt master, and then restart salt-api.", client[1])
	}
	if text == "" {
		return ""
	}
	return "Salt didn't accept this: " + text
}
