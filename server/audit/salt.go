package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"gopkg.in/yaml.v3"
)

const (
	maxCommandBody = 8 << 20
	maxCommands    = 50
	maxArguments   = 1000
	maxJIDs        = 50
	// Hidden stands for a secret.
	Hidden = "[hidden]"
)

const secretWords = `(?:passw|passphrase|chpass|secret|token|credential|api[_-]?key|private[_-]?key)`

var (
	secretName = regexp.MustCompile(`(?i)` + secretWords)
	// secretText finds "password=x", "password: x" and "--password x".
	secretText = regexp.MustCompile(`(?i)([\w-]*` + secretWords + `[\w-]*["']?\s*[=:]\s*|--[\w-]*` + secretWords + `[\w-]*\s+)("[^"]*"|'[^']*'|[^\s"',;&]+)`)
)

// background lists what the pages of Agartha ask Salt for on their own. These only read.
var background = []model.AuditCommand{
	{Client: "wheel", Function: "key.list_all"},
	{Client: "runner", Function: "salt_version.version"},
	{Client: "runner", Function: "doc.runner"},
	{Client: "runner", Function: "doc.wheel"},
	{Client: "local", Function: "sys.doc"},
}

// SaltCommands describes the commands in a request to salt-api and leaves its body readable. It
// saves the entry right away, because a command can take longer than the server lives.
func (r *Record) SaltCommands(request *http.Request) {
	if r == nil || request.Body == nil {
		return
	}
	original := request.Body
	body, err := io.ReadAll(io.LimitReader(original, maxCommandBody+1))
	rest := io.Reader(original)
	if err != nil {
		rest = failedReader{err}
	}
	request.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(body), rest), original}

	commands, isJSON := []map[string]any(nil), false
	if err == nil && len(body) <= maxCommandBody {
		commands, isJSON = parseCommands(body, request.Header.Get("Content-Type"))
	}
	if len(commands) == 0 {
		r.Describe("Salt commands that couldn't be read")
		r.Save()
		return
	}

	described := make([]model.AuditCommand, 0, min(len(commands), maxCommands))
	summaries := make([]string, 0, cap(described))
	// Only a body that Salt surely reads in the same way may stay out of the log.
	onlyBackground := isJSON
	for _, command := range commands {
		onlyBackground = onlyBackground && isBackground(command)
		if len(described) < maxCommands {
			next := describeCommand(command)
			described = append(described, next)
			summaries = append(summaries, summarize(next))
		}
		if client, _ := command["client"].(string); strings.HasPrefix(client, "wheel") {
			if function, _ := command["fun"].(string); strings.HasPrefix(function, "key.") {
				r.entry.Action = keyAction(function)
			}
		}
	}
	if onlyBackground {
		r.Skip()
		return
	}
	if more := len(commands) - len(described); more > 0 {
		summaries = append([]string{fmt.Sprintf("%d commands", len(commands))}, summaries...)
	}
	r.entry.Details.Commands = described
	r.Describe("%s", strings.Join(summaries, "; "))
	r.Save()
}

// AddJob notes the ID that Agartha chose for a job, before Salt gets it.
func (r *Record) AddJob(jid string) {
	if r != nil && len(r.entry.Details.JIDs) < maxJIDs {
		r.entry.Details.JIDs = append(r.entry.Details.JIDs, jid)
	}
}

// SetJobs notes the job IDs in an answer from salt-api.
func (r *Record) SetJobs(answer []byte) {
	if r == nil {
		return
	}
	var parsed struct {
		Return []json.RawMessage `json:"return"`
	}
	if json.Unmarshal(answer, &parsed) != nil {
		return
	}
	for _, returned := range parsed.Return {
		var job struct {
			JID string `json:"jid"`
		}
		if json.Unmarshal(returned, &job) == nil && job.JID != "" && len(r.entry.Details.JIDs) < maxJIDs {
			r.entry.Details.JIDs = append(r.entry.Details.JIDs, clean(job.JID, 64))
		}
	}
}

// keyAction joins the variants of a function, such as key.accept and key.accept_dict.
func keyAction(function string) string {
	for _, name := range []string{"key.accept", "key.reject", "key.delete"} {
		if strings.HasPrefix(function, name) {
			return name
		}
	}
	return "key.run"
}

// parseCommands reads the formats that salt-api accepts. It also tells whether the body is JSON.
func parseCommands(body []byte, contentType string) ([]map[string]any, bool) {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType == "application/x-www-form-urlencoded" {
		values, err := url.ParseQuery(string(body))
		if err != nil || len(values) == 0 {
			return nil, false
		}
		command := make(map[string]any, len(values))
		for name, value := range values {
			command[name] = value
			if len(value) == 1 {
				command[name] = value[0]
			}
		}
		return []map[string]any{command}, false
	}

	var value any
	isJSON := json.Unmarshal(body, &value) == nil
	if !isJSON && yaml.Unmarshal(body, &value) != nil {
		return nil, false
	}
	items, isList := value.([]any)
	if !isList {
		items = []any{value}
	}
	commands := make([]map[string]any, 0, len(items))
	for _, item := range items {
		command, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		commands = append(commands, command)
	}
	return commands, isJSON && mediaType == "application/json"
}

func isBackground(command map[string]any) bool {
	return slices.ContainsFunc(background, func(known model.AuditCommand) bool {
		return command["client"] == known.Client && command["fun"] == known.Function
	})
}

func describeCommand(command map[string]any) model.AuditCommand {
	described := model.AuditCommand{
		Client:     clean(text(command["client"]), 64),
		Function:   clean(text(command["fun"]), 255),
		Target:     clean(targets(command["tgt"]), 500),
		TargetType: clean(text(command["tgt_type"]), 64),
	}
	arguments := make(map[string]any)
	for name, value := range command {
		switch name {
		case "client", "fun", "tgt", "tgt_type", "username", "password", "eauth", "token":
		default:
			arguments[name] = value
		}
	}
	if len(arguments) == 0 {
		return described
	}
	if secretName.MatchString(described.Function) {
		described.Arguments = Hidden
		return described
	}
	described.Arguments = clean(text(HideSecrets(arguments)), maxArguments)
	return described
}

// IsSecret tells whether a name is that of a secret, or of a function that takes one.
func IsSecret(name string) bool {
	return secretName.MatchString(name)
}

// HideSecrets replaces what looks like a secret in arguments, by its name.
func HideSecrets(value any) any {
	switch value := value.(type) {
	case map[string]any:
		safe := make(map[string]any, len(value))
		for name, item := range value {
			if secretName.MatchString(name) {
				safe[name] = Hidden
			} else {
				safe[name] = HideSecrets(item)
			}
		}
		return safe
	case []any:
		safe := make([]any, 0, min(len(value), maxArguments))
		for _, item := range value[:min(len(value), maxArguments)] {
			safe = append(safe, HideSecrets(item))
		}
		return safe
	case string:
		return secretText.ReplaceAllString(clean(value, maxArguments), "${1}"+Hidden)
	default:
		return value
	}
}

func summarize(command model.AuditCommand) string {
	summary := command.Function
	if summary == "" {
		summary = "No function"
	}
	if command.Target != "" {
		return summary + " on " + command.Target
	}
	return summary + " (" + command.Client + ")"
}

// targets joins a list of minions.
func targets(value any) string {
	items, ok := value.([]any)
	if !ok {
		return text(value)
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = text(item)
	}
	return strings.Join(names, ", ")
}

// text returns a string as it is and anything else as JSON.
func text(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return fmt.Sprint(value)
	}
	return strings.TrimSpace(encoded.String())
}

type failedReader struct{ err error }

func (r failedReader) Read([]byte) (int, error) { return 0, r.err }
