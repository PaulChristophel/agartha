// Package webhooks reads the webhooks that Git servers send for pushes and new tags. It knows the
// format of GitHub, GitLab, Gitea and Forgejo.
package webhooks

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"regexp"
	"strings"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

// Names are what the answers of a schedule can take from a webhook, as {{ commit }}.
var Names = []string{"commit", "branch", "tag", "repository"}

var (
	// The values can end up in commands, so nothing that a shell would act on gets through.
	safeName   = regexp.MustCompile(`^\w[\w./+@-]{0,254}$`)
	commitHash = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)
)

// ErrUnsafe tells that a name can't go into a command.
var ErrUnsafe = errors.New("the name of the branch, tag or repository has characters that aren't allowed in commands")

// NewID returns the random part of the address of a webhook.
func NewID() (string, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	return hex.EncodeToString(id), nil
}

// Secret returns the secret of a webhook. It comes from the key of the server and the ID, so the
// database doesn't hold it.
func Secret(key []byte, id string) string {
	return hex.EncodeToString(sign(key, []byte("agartha webhook\n"+id)))
}

func sign(key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return mac.Sum(nil)
}

// Verify tells whether the sender of a request knows the secret.
func Verify(header http.Header, body []byte, secret string) bool {
	if signature := header.Get("X-Hub-Signature-256"); signature != "" {
		sent, err := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
		return err == nil && hmac.Equal(sent, sign([]byte(secret), body))
	}
	return hmac.Equal([]byte(header.Get("X-Gitlab-Token")), []byte(secret))
}

// Parse returns the event that a webhook tells about: push or tag, and the values for the answers.
// The event is empty for everything else, such as deleted branches and tests of the connection.
func Parse(header http.Header, body []byte) (string, map[string]string, error) {
	if kind := cmp.Or(header.Get("X-GitHub-Event"), header.Get("X-Gitea-Event")); kind != "" && kind != "push" {
		return "", nil, nil
	}
	var payload struct {
		Kind       string `json:"object_kind"`
		Ref        string `json:"ref"`
		After      string `json:"after"`
		Checkout   string `json:"checkout_sha"`
		HeadCommit *struct {
			ID string `json:"id"`
		} `json:"head_commit"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Project struct {
			Path string `json:"path_with_namespace"`
		} `json:"project"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", nil, errors.New("the webhook must send JSON (application/json)")
	}
	if payload.Kind != "" && payload.Kind != "push" && payload.Kind != "tag_push" {
		return "", nil, nil
	}
	event, name := "", ""
	if branch, ok := strings.CutPrefix(payload.Ref, "refs/heads/"); ok {
		event, name = model.WebhookPush, branch
	} else if tag, ok := strings.CutPrefix(payload.Ref, "refs/tags/"); ok {
		event, name = model.WebhookTag, tag
	}
	if event == "" || strings.Trim(payload.After, "0") == "" {
		return "", nil, nil
	}
	// For a tag with a message, "after" is the tag itself.
	commit := cmp.Or(payload.Checkout, payload.After)
	if payload.HeadCommit != nil {
		commit = cmp.Or(payload.HeadCommit.ID, commit)
	}
	repository := cmp.Or(payload.Repository.FullName, payload.Project.Path)
	if !commitHash.MatchString(commit) || !safeName.MatchString(name) || (repository != "" && !safeName.MatchString(repository)) {
		return "", nil, ErrUnsafe
	}
	values := map[string]string{"commit": commit, "repository": repository}
	if event == model.WebhookPush {
		values["branch"] = name
	} else {
		values["tag"] = name
	}
	return event, values, nil
}

// Matches tells whether a webhook starts the job: it has the right event, on a matching branch or tag.
func Matches(webhook model.Webhook, event string, values map[string]string) bool {
	if event == "" || event != webhook.Event {
		return false
	}
	if webhook.Pattern == "" {
		return true
	}
	matched, err := path.Match(webhook.Pattern, cmp.Or(values["branch"], values["tag"]))
	return err == nil && matched
}

// Validate returns what is wrong with a webhook, or an empty text.
func Validate(webhook model.Webhook) string {
	if webhook.Event != model.WebhookPush && webhook.Event != model.WebhookTag {
		return "The webhook must be for push or tag."
	}
	if _, err := path.Match(webhook.Pattern, ""); err != nil || len(webhook.Pattern) > 255 {
		return "The pattern for branches or tags is not valid."
	}
	return ""
}

// Describe names what a webhook told about.
func Describe(values map[string]string) string {
	text := "push to " + values["branch"]
	if values["tag"] != "" {
		text = "tag " + values["tag"]
	}
	if values["repository"] != "" {
		text += " of " + values["repository"]
	}
	return text + ", commit " + values["commit"][:min(len(values["commit"]), 8)]
}
