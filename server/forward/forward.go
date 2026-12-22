// Package forward sends the audit log and the results of runs to other systems as they happen.
// Each event is one JSON object. Sending never holds up a request: events wait in a queue, and
// when the queue is full, new ones are dropped and counted in the server log.
package forward

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/syslog"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
	"go.uber.org/zap"
)

const (
	queueSize = 1000
	timeout   = 10 * time.Second
)

// Event is one thing that happened.
type Event struct {
	// Type is audit or run.
	Type string    `json:"type"`
	Time time.Time `json:"time"`
	Data any       `json:"data"`
}

// Forwarder sends events to the configured places.
type Forwarder struct {
	options config.ForwardOptions
	queue   chan Event
	client  *http.Client
	stdout  io.Writer
	log     *zap.Logger
	dropped atomic.Int64
	syslog  *syslog.Writer
	done    sync.WaitGroup
}

var current atomic.Pointer[Forwarder]

// Start begins forwarding events, if the options name a place for them. Stop ends it.
func Start(options config.ForwardOptions, log *zap.Logger) *Forwarder {
	if !options.Enabled() {
		return nil
	}
	f := &Forwarder{
		options: options, queue: make(chan Event, queueSize), log: log, stdout: os.Stdout,
		client: &http.Client{Timeout: timeout},
	}
	f.done.Add(1)
	go f.work()
	current.Store(f)
	return f
}

// Stop sends what is queued and ends forwarding.
func (f *Forwarder) Stop() {
	if f == nil {
		return
	}
	current.CompareAndSwap(f, nil)
	close(f.queue)
	f.done.Wait()
	if f.syslog != nil {
		_ = f.syslog.Close()
	}
}

// Send queues an event, if forwarding is on.
func Send(kind string, data any) {
	f := current.Load()
	if f == nil {
		return
	}
	f.send(Event{Type: kind, Time: time.Now().UTC(), Data: data})
}

func (f *Forwarder) send(event Event) {
	defer func() {
		// The queue closed while the server stops.
		_ = recover()
	}()
	select {
	case f.queue <- event:
	default:
		if f.dropped.Add(1)%100 == 1 {
			f.log.Warn("The forwarding queue is full; events are dropped", zap.Int64("dropped", f.dropped.Load()))
		}
	}
}

func (f *Forwarder) work() {
	defer f.done.Done()
	for event := range f.queue {
		line, err := json.Marshal(event)
		if err != nil {
			f.log.Error("Failed to encode an event to forward", zap.Error(err))
			continue
		}
		if f.options.Stdout {
			_, _ = f.stdout.Write(append(line, '\n'))
		}
		if f.options.URL != "" {
			if err := f.post(line); err != nil {
				f.log.Warn("Failed to forward an event", zap.String("type", event.Type), zap.Error(err))
			}
		}
		if f.options.Syslog != "" {
			if err := f.toSyslog(line); err != nil {
				f.log.Warn("Failed to send an event to syslog", zap.String("type", event.Type), zap.Error(err))
			}
		}
	}
}

func (f *Forwarder) post(line []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.options.URL, bytes.NewReader(line))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if f.options.Authorization != "" {
		request.Header.Set("Authorization", f.options.Authorization)
	}
	response, err := f.client.Do(request)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	_ = response.Body.Close()
	if response.StatusCode >= 300 {
		return fmt.Errorf("the server answered %s", response.Status)
	}
	return nil
}

func (f *Forwarder) toSyslog(line []byte) error {
	if f.syslog == nil {
		address, err := url.Parse(f.options.Syslog)
		if err != nil {
			return err
		}
		writer, err := syslog.Dial(address.Scheme, address.Host, syslog.LOG_INFO|syslog.LOG_AUTH, "agartha")
		if err != nil {
			return err
		}
		f.syslog = writer
	}
	if err := f.syslog.Info(string(line)); err != nil {
		// Connect again with the next event.
		_ = f.syslog.Close()
		f.syslog = nil
		return err
	}
	return nil
}
