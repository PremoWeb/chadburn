package middlewares

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/PremoWeb/Chadburn/core"

	. "gopkg.in/check.v1"
)

type SuitePing struct {
	BaseSuite
}

var _ = Suite(&SuitePing{})

type pingRecorder struct {
	mu     sync.Mutex
	paths  []string
	bodies []string
}

func (p *pingRecorder) server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.paths = append(p.paths, r.URL.Path)
		p.bodies = append(p.bodies, string(body))
		p.mu.Unlock()
	}))
}

func (s *SuitePing) TestNewPingEmpty(c *C) {
	c.Assert(NewPing(&PingConfig{}), IsNil)
}

func (s *SuitePing) TestRunSuccess(c *C) {
	rec := &pingRecorder{}
	ts := rec.server()
	defer ts.Close()

	m := NewPing(&PingConfig{PingURL: ts.URL + "/ping/abc"})
	c.Assert(m.Run(s.ctx), IsNil)
	c.Assert(rec.paths, DeepEquals, []string{"/ping/abc/start", "/ping/abc"})
}

func (s *SuitePing) TestRunFailed(c *C) {
	rec := &pingRecorder{}
	ts := rec.server()
	defer ts.Close()

	s.ctx.Stop(errors.New("foo"))

	m := NewPing(&PingConfig{PingURL: ts.URL + "/ping/abc/"})
	c.Assert(m.Run(s.ctx), NotNil)
	c.Assert(rec.paths, DeepEquals, []string{"/ping/abc/start", "/ping/abc/fail"})
	c.Assert(strings.Contains(rec.bodies[1], "foo"), Equals, true)
}

func (s *SuitePing) TestRunSkipped(c *C) {
	rec := &pingRecorder{}
	ts := rec.server()
	defer ts.Close()

	s.ctx.Stop(core.ErrSkippedExecution)

	m := NewPing(&PingConfig{PingURL: ts.URL + "/ping/abc"})
	c.Assert(m.Run(s.ctx), Equals, core.ErrSkippedExecution)
	c.Assert(rec.paths, DeepEquals, []string(nil))
}

func (s *SuitePing) TestRunUnreachable(c *C) {
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()

	m := NewPing(&PingConfig{PingURL: ts.URL + "/secret-uuid"})
	logger := &pingLogger{}
	s.ctx.Logger = logger
	c.Assert(m.Run(s.ctx), IsNil)
	c.Assert(len(logger.lines) > 0, Equals, true)
	for _, l := range logger.lines {
		c.Assert(strings.Contains(l, "secret-uuid"), Equals, false)
	}
}

type pingLogger struct {
	TestLogger
	lines []string
}

func (l *pingLogger) Errorf(format string, args ...interface{}) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
