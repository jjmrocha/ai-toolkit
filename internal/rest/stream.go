package rest

import (
	"bufio"
	"io"
	"iter"
	"math"
	"strings"
	"sync/atomic"
	"time"
)

// IdleTimeout is how long the API clients let a streamed body send no data.
const IdleTimeout = 5 * time.Minute

// WithIdleTimeout wraps body so that a read that waits longer than timeout
// closes body and fails with [ErrIdleTimeout]. Closing the returned reader
// closes body.
func WithIdleTimeout(body io.ReadCloser, timeout time.Duration) io.ReadCloser {
	r := &idleReader{body: body, timeout: timeout}

	r.timer = time.AfterFunc(timeout, func() {
		r.expired.Store(true)
		_ = body.Close()
	})
	r.timer.Stop()

	return r
}

type idleReader struct {
	body    io.ReadCloser
	timeout time.Duration
	timer   *time.Timer
	expired atomic.Bool
}

func (r *idleReader) Read(p []byte) (int, error) {
	r.timer.Reset(r.timeout)
	n, err := r.body.Read(p)
	r.timer.Stop()

	if r.expired.Load() {
		return n, ErrIdleTimeout
	}

	return n, err
}

func (r *idleReader) Close() error {
	r.timer.Stop()
	return r.body.Close()
}

// Events reads body as server-sent events and yields the data of each event.
// The lines of a multi-line event are joined with newlines. Everything except
// data is skipped. A read error is yielded last.
func Events(body io.Reader) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		scanner := bufio.NewScanner(body)
		scanner.Buffer(nil, math.MaxInt)

		var data []string

		for scanner.Scan() {
			line := scanner.Text()
			if value, ok := strings.CutPrefix(line, "data:"); ok {
				data = append(data, strings.TrimPrefix(value, " "))
				continue
			}

			if line == "" && len(data) > 0 {
				if !yield(strings.Join(data, "\n"), nil) {
					return
				}

				data = nil
			}
		}

		if err := scanner.Err(); err != nil {
			yield("", err)
			return
		}

		if len(data) > 0 {
			yield(strings.Join(data, "\n"), nil)
		}
	}
}
