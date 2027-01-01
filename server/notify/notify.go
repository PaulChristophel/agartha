// Package notify tells people about the results of jobs, and about problems with minions, by email and through
// webhooks.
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
	"slices"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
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
	// Event is for programs: succeeded, failed, missed, approval, alert or test.
	Event string
	Title string
	Lines []string
	// Path is the page of Agartha to link to.
	Path string
}

// Notifier sends messages through the channels that the administrator configured.
type Notifier struct {
	get  func() config.NotificationOptions
	http *http.Client
}

// New creates a notifier with fixed options.
func New(options config.NotificationOptions) *Notifier {
	return Follow(func() config.NotificationOptions { return options })
}

// Follow creates a notifier that reads its options for each message, so that it follows changes.
func Follow(get func() config.NotificationOptions) *Notifier {
	return &Notifier{get: get, http: &http.Client{Timeout: timeout}}
}

// Channels lists what a user with the email address can choose.
func (n *Notifier) Channels(email string) []Channel {
	options := n.get()
	channels := []Channel{}
	if options.Email.Server != "" && email != "" {
		channels = append(channels, Channel{Name: OwnEmail, Type: config.ChannelEmail})
	}
	for _, channel := range options.Channels {
		channels = append(channels, Channel{Name: channel.Name, Type: channel.Type})
	}
	return channels
}

// Offers tells whether a user with the email address can choose the channel.
func (n *Notifier) Offers(email, name string) bool {
	return slices.ContainsFunc(n.Channels(email), func(channel Channel) bool { return channel.Name == name })
}

// Check returns what is wrong with when to tell which channels, or an empty text. The email address
// is that of the user who chooses. Channels that are known from before are left alone, because one
// that the administrator removed since then must not block other changes.
func (n *Notifier) Check(email, when string, channels, known []string) string {
	switch {
	case !slices.Contains([]string{model.NotifyNever, model.NotifyFailure, model.NotifyAlways}, when):
		return "Notify must be never, failure or always."
	case when != model.NotifyNever && len(channels) == 0:
		return "Choose where to send notifications."
	case slices.ContainsFunc(channels, func(name string) bool { return !slices.Contains(known, name) && !n.Offers(email, name) }):
		return "The notification channel is not known."
	}
	return ""
}

// Send sends a message through the named channel. The email address is that of the user.
func (n *Notifier) Send(ctx context.Context, name, email string, message Message) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// One message uses one version of the options, even if they change meanwhile.
	options := n.get()
	if name == OwnEmail {
		address, err := mail.ParseAddress(email)
		if err != nil {
			return errors.New("the account has no valid email address")
		}
		return n.email(ctx, options, []string{address.Address}, message)
	}
	for _, channel := range options.Channels {
		if channel.Name != name {
			continue
		}
		if channel.Type == config.ChannelEmail {
			return n.email(ctx, options, channel.To, message)
		}
		return n.post(ctx, channel.URL, payload(options, channel.Type, message))
	}
	return errors.New("this channel is no longer configured")
}

// Link returns the address of a page of Agartha, or nothing if its own address isn't configured.
func (n *Notifier) Link(path string) string {
	return link(n.get(), Message{Path: path})
}

func link(options config.NotificationOptions, message Message) string {
	if options.URL == "" || message.Path == "" {
		return ""
	}
	return strings.TrimRight(options.URL, "/") + message.Path
}

func text(options config.NotificationOptions, message Message) string {
	lines := append([]string{message.Title, ""}, message.Lines...)
	if link := link(options, message); link != "" {
		lines = append(lines, "", link)
	}
	return strings.Join(lines, "\n")
}

func payload(options config.NotificationOptions, kind string, message Message) any {
	switch kind {
	case config.ChannelTeams:
		return card(options, message)
	case config.ChannelSlack:
		// Slack reads these as markup.
		escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
		return map[string]string{"text": escape.Replace(text(options, message))}
	}
	return map[string]any{"event": message.Event, "title": message.Title, "lines": message.Lines, "url": link(options, message)}
}

// card is an Adaptive Card, which the workflows of Teams expect.
func card(options config.NotificationOptions, message Message) any {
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
	if link := link(options, message); link != "" {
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
