// Package notify tells people about the results of scheduled jobs by email and through webhooks.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
)

// OwnEmail is the channel that reaches the email address in the user's account.
const OwnEmail = "@me"

const timeout = 30 * time.Second

// Channel is a way to reach people. Its address stays secret.
type Channel struct {
	Name string `json:"name" example:"operations"`
	Type string `json:"type" example:"teams" enums:"email,teams,slack,webhook"`
}

// Message is what to tell.
type Message struct {
	// Event is for programs: succeeded, failed, missed, approval or test.
	Event string
	Title string
	Lines []string
	// Path is the page of Agartha to link to.
	Path string
}

// Notifier sends messages through the channels that the administrator configured.
type Notifier struct {
	options config.NotificationOptions
	http    *http.Client
}

// New creates a notifier.
func New(options config.NotificationOptions) *Notifier {
	return &Notifier{options: options, http: &http.Client{Timeout: timeout}}
}

// Channels lists what a user with the email address can choose.
func (n *Notifier) Channels(email string) []Channel {
	channels := []Channel{}
	if n.options.Email.Server != "" && email != "" {
		channels = append(channels, Channel{Name: OwnEmail, Type: config.ChannelEmail})
	}
	for _, channel := range n.options.Channels {
		channels = append(channels, Channel{Name: channel.Name, Type: channel.Type})
	}
	return channels
}

// Send sends a message through the named channel. The email address is that of the user.
func (n *Notifier) Send(ctx context.Context, name, email string, message Message) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if name == OwnEmail {
		address, err := mail.ParseAddress(email)
		if err != nil {
			return errors.New("the account has no valid email address")
		}
		return n.email(ctx, []string{address.Address}, message)
	}
	for _, channel := range n.options.Channels {
		if channel.Name != name {
			continue
		}
		if channel.Type == config.ChannelEmail {
			return n.email(ctx, channel.To, message)
		}
		return n.post(ctx, channel.URL, n.payload(channel.Type, message))
	}
	return errors.New("this channel is no longer configured")
}

func (n *Notifier) link(message Message) string {
	if n.options.URL == "" || message.Path == "" {
		return ""
	}
	return strings.TrimRight(n.options.URL, "/") + message.Path
}

func (n *Notifier) text(message Message) string {
	lines := append([]string{message.Title, ""}, message.Lines...)
	if link := n.link(message); link != "" {
		lines = append(lines, "", link)
	}
	return strings.Join(lines, "\n")
}

func (n *Notifier) payload(kind string, message Message) any {
	switch kind {
	case config.ChannelTeams:
		return n.card(message)
	case config.ChannelSlack:
		// Slack reads these as markup.
		escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
		return map[string]string{"text": escape.Replace(n.text(message))}
	}
	return map[string]any{"event": message.Event, "title": message.Title, "lines": message.Lines, "url": n.link(message)}
}

// card is an Adaptive Card, which the workflows of Teams expect.
func (n *Notifier) card(message Message) any {
	// Cards read Markdown, in which names of minions and jobs could otherwise turn into links.
	escape := strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "*", `\*`, "_", `\_`)
	body := []any{map[string]any{"type": "TextBlock", "text": escape.Replace(message.Title), "weight": "Bolder", "size": "Medium", "wrap": true}}
	for _, line := range message.Lines {
		body = append(body, map[string]any{"type": "TextBlock", "text": escape.Replace(line), "wrap": true, "spacing": "Small"})
	}
	card := map[string]any{
		"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
		"type":    "AdaptiveCard", "version": "1.4", "body": body,
	}
	if link := n.link(message); link != "" {
		card["actions"] = []any{map[string]any{"type": "Action.OpenUrl", "title": "Open in Agartha", "url": link}}
	}
	return map[string]any{"type": "message", "attachments": []any{map[string]any{
		"contentType": "application/vnd.microsoft.card.adaptive", "content": card,
	}}}
}

// post must not return the address in errors, because whoever knows it can post there.
func (n *Notifier) post(ctx context.Context, address string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode the message: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return errors.New("the address of the webhook is not valid")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := n.http.Do(request)
	if err != nil {
		if failure, ok := errors.AsType[*url.Error](err); ok {
			err = failure.Err
		}
		return fmt.Errorf("the webhook can't be reached: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("the webhook answered with status %d", response.StatusCode)
	}
	return nil
}
