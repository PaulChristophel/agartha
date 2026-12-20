package notify

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"

	"github.com/PaulChristophel/agartha/server/config"
	"github.com/stretchr/testify/require"
)

var message = Message{Event: "failed", Title: "Patch [1] failed", Lines: []string{"Minions with problems (1): web_1"}, Path: "/job/7"}

func TestWebhooks(t *testing.T) {
	var body string
	status := http.StatusAccepted
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, _ := io.ReadAll(r.Body)
		body = string(content)
		w.WriteHeader(status)
	}))
	defer server.Close()
	notifier := New(config.NotificationOptions{URL: "https://agartha.test/", Channels: []config.NotificationChannel{
		{Name: "t", Type: config.ChannelTeams, URL: server.URL + "/secret"},
		{Name: "s", Type: config.ChannelSlack, URL: server.URL + "/secret"},
		{Name: "w", Type: config.ChannelWebhook, URL: server.URL + "/secret"},
	}})
	require.Equal(t, []Channel{{Name: "t", Type: "teams"}, {Name: "s", Type: "slack"}, {Name: "w", Type: "webhook"}}, notifier.Channels("me@example.com"))

	require.NoError(t, notifier.Send(t.Context(), "t", "", message))
	require.Contains(t, body, `Patch \\[1\\] failed`)
	require.Contains(t, body, `"url":"https://agartha.test/job/7"`)
	require.NoError(t, notifier.Send(t.Context(), "s", "", message))
	var slack map[string]string
	require.NoError(t, json.Unmarshal([]byte(body), &slack))
	require.Equal(t, "Patch [1] failed\n\nMinions with problems (1): web_1\n\nhttps://agartha.test/job/7", slack["text"])
	require.NoError(t, notifier.Send(t.Context(), "w", "", message))
	require.JSONEq(t, `{"event":"failed","title":"Patch [1] failed","lines":["Minions with problems (1): web_1"],"url":"https://agartha.test/job/7"}`, body)

	status = http.StatusNotFound
	require.ErrorContains(t, notifier.Send(t.Context(), "w", "", message), "status 404")
	server.Close()
	err := notifier.Send(t.Context(), "w", "", message)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret")
	require.Error(t, notifier.Send(t.Context(), "gone", "", message))
}

func TestEmail(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	received := make(chan string, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = connection.Close() }()
		reader := bufio.NewReader(connection)
		reply := func(text string) { _, _ = connection.Write([]byte(text + "\r\n")) }
		reply("220 test")
		var log strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			switch command := strings.ToUpper(line[:4]); command {
			case "DATA":
				reply("354 go")
				for {
					line, _ := reader.ReadString('\n')
					if line == ".\r\n" {
						break
					}
					log.WriteString(line)
				}
				received <- log.String()
				reply("250 ok")
			case "QUIT":
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()
	notifier := New(config.NotificationOptions{Email: config.EmailOptions{
		Server: listener.Addr().String(), Security: config.EmailPlain, From: "Agartha <agartha@example.com>",
	}})
	require.Equal(t, []Channel{{Name: OwnEmail, Type: "email"}}, notifier.Channels("me@example.com"))
	require.Empty(t, notifier.Channels(""))
	require.Error(t, notifier.Send(t.Context(), OwnEmail, "not an address", message))

	tricky := message
	tricky.Title = "Patch\r\nBcc: other@example.com ü"
	require.NoError(t, notifier.Send(t.Context(), OwnEmail, "me@example.com", tricky))
	parsed, err := mail.ReadMessage(strings.NewReader(<-received))
	require.NoError(t, err)
	require.Equal(t, "me@example.com", parsed.Header.Get("To"))
	require.Empty(t, parsed.Header.Get("Bcc"))
}
