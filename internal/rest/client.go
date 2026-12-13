package rest

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	headerTimeout    = 5 * time.Minute
	retryCount       = 5
	retryWaitTime    = 100 * time.Millisecond
	retryMaxWaitTime = 30 * time.Second
)

// NewClient returns a client for baseURL that retries 429 and 5xx responses up
// to 5 times with backoff. It honors a Retry-After in seconds, up to 30 seconds.
//
// A request fails if its response headers take more than 5 minutes. Reading the
// body has no deadline: bound a streamed body with [WithIdleTimeout], or the
// whole request with its context.
func NewClient(baseURL string) *resty.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout

	return resty.New().
		SetBaseURL(baseURL).
		SetTransport(transport).
		SetLogger(silentLogger{}).
		SetDisableWarn(true).
		SetRetryCount(retryCount).
		SetRetryWaitTime(retryWaitTime).
		SetRetryMaxWaitTime(retryMaxWaitTime).
		AddRetryCondition(shouldRetry).
		SetRetryAfter(func(_ *resty.Client, r *resty.Response) (time.Duration, error) {
			return retryAfterWait(r.Header().Get("Retry-After")), nil
		})
}

func shouldRetry(r *resty.Response, _ error) bool {
	if r == nil || (r.StatusCode() != http.StatusTooManyRequests && r.StatusCode() < http.StatusInternalServerError) {
		return false
	}

	BufferBody(r)

	return true
}

// BufferBody reads the rest of r's body into memory, closes it and returns what
// it read. The body can still be read from r afterwards.
func BufferBody(r *resty.Response) []byte {
	body := WithIdleTimeout(r.RawBody(), IdleTimeout)
	content, _ := io.ReadAll(body)
	_ = body.Close()
	r.RawResponse.Body = io.NopCloser(bytes.NewReader(content))

	return content
}

func retryAfterWait(header string) time.Duration {
	seconds, err := strconv.Atoi(header)
	if err != nil || seconds <= 0 {
		return 0
	}

	return min(time.Duration(seconds)*time.Second, retryMaxWaitTime)
}

type silentLogger struct{}

func (silentLogger) Errorf(string, ...any) {}
func (silentLogger) Warnf(string, ...any)  {}
func (silentLogger) Debugf(string, ...any) {}
