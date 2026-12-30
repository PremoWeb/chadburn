package middlewares

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PremoWeb/Chadburn/core"
)

const (
	pingTimeout  = 10 * time.Second
	pingBodySize = 10000
)

// PingConfig configuration for the Ping middleware
type PingConfig struct {
	PingURL string `gcfg:"ping-url" mapstructure:"ping-url"`
}

// NewPing returns a Ping middleware if the given configuration is not empty
func NewPing(c *PingConfig) core.Middleware {
	var m core.Middleware
	if !IsEmpty(c) {
		m = &Ping{PingConfig: *c, client: &http.Client{Timeout: pingTimeout}}
	}

	return m
}

// Ping middleware reports every execution of a job to a monitoring service
// that uses Healthchecks.io-style ping URLs: it requests <url>/start before
// the job runs, then <url> when it succeeds or <url>/fail when it fails.
// The service alerts when a ping reports a failure or does not arrive on time.
type Ping struct {
	PingConfig
	client *http.Client
}

// ContinueOnStop always returns true, the final status is always reported
func (m *Ping) ContinueOnStop() bool {
	return true
}

// Run sends the start ping, runs the job and sends the final ping
func (m *Ping) Run(ctx *core.Context) error {
	// A run skipped by an earlier middleware (overlap) is not a run: no /start, no result.
	if ctx.Execution.Skipped() {
		return ctx.Run()
	}
	m.ping(ctx, "/start", nil)

	err := ctx.Run()
	ctx.Stop(err)

	switch {
	case ctx.Execution.Skipped():
		// The previous execution is still running and will report its result.
	case ctx.Execution.Failed():
		m.ping(ctx, "/fail", m.failureBody(ctx))
	default:
		m.ping(ctx, "", nil)
	}

	return err
}

func (m *Ping) ping(ctx *core.Context, suffix string, body []byte) {
	target := strings.TrimRight(m.PingURL, "/") + suffix

	r, err := m.client.Post(target, "text/plain; charset=utf-8", bytes.NewReader(body))
	if err != nil {
		// *url.Error repeats the full URL in its message: log only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		ctx.Logger.Errorf("Ping error calling %q: %q", m.redacted(suffix), err)
		return
	}
	defer r.Body.Close()

	if r.StatusCode < 200 || r.StatusCode > 299 {
		ctx.Logger.Errorf("Ping error: status code %d calling %q", r.StatusCode, m.redacted(suffix))
	}
}

// redacted hides the ping URL, which usually contains a secret, from logs
func (m *Ping) redacted(suffix string) string {
	return "ping-url" + suffix
}

func (m *Ping) failureBody(ctx *core.Context) []byte {
	var b bytes.Buffer
	if e := ctx.Execution.Error(); e != nil {
		fmt.Fprintf(&b, "Job %q failed: %s\n", ctx.Job.GetName(), e)
	}
	if ctx.Execution.ErrorStream != nil {
		b.Write(ctx.Execution.ErrorStream.Bytes())
	}

	out := b.Bytes()
	if len(out) > pingBodySize {
		out = out[len(out)-pingBodySize:]
	}

	return out
}
