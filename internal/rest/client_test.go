package rest

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Run("returns an error when the request cannot be built", func(t *testing.T) {
		// given
		client := NewClient("http://bad host")
		// when
		_, err := client.R().SetContext(t.Context()).Get("/models")
		// then
		assert.Error(t, err)
	})

	t.Run("uses one connection when it retries a streamed request", func(t *testing.T) {
		// given
		var requests, result atomic.Int32
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if requests.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
			}

			_, _ = io.WriteString(w, strings.Repeat("overloaded ", 10_000))
		}))
		server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
			if state == http.StateNew {
				result.Add(1)
			}
		}
		server.Start()
		t.Cleanup(server.Close)
		client := NewClient(server.URL)
		// when
		resp, err := client.R().SetContext(t.Context()).SetDoNotParseResponse(true).Get("/chat")
		// then
		require.NoError(t, err)
		t.Cleanup(func() { _ = resp.RawBody().Close() })
		require.Equal(t, int32(2), requests.Load())
		assert.Equal(t, int32(1), result.Load())
	})

	t.Run("keeps the body of the last failed try of a streamed request", func(t *testing.T) {
		// given
		expected := "the model is overloaded"
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, expected)
		}))
		t.Cleanup(server.Close)
		client := NewClient(server.URL).SetRetryCount(1)
		// when
		resp, err := client.R().SetContext(t.Context()).SetDoNotParseResponse(true).Get("/chat")
		// then
		require.NoError(t, err)
		result, err := io.ReadAll(resp.RawBody())
		require.NoError(t, err)
		assert.Equal(t, expected, string(result))
	})
}

func TestRetryAfterWait(t *testing.T) {
	t.Run("parses a seconds value", func(t *testing.T) {
		// when
		result := retryAfterWait("3")
		// then
		assert.Equal(t, 3*time.Second, result)
	})

	t.Run("caps the wait at the retry maximum", func(t *testing.T) {
		// when
		result := retryAfterWait("300")
		// then
		assert.Equal(t, retryMaxWaitTime, result)
	})

	testCases := []struct {
		name  string
		input string
	}{
		{name: "returns zero for a missing header", input: ""},
		{name: "returns zero for a header that is not a number", input: "later"},
		{name: "returns zero for a negative number of seconds", input: "-1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			input := tc.input
			// when
			result := retryAfterWait(input)
			// then
			assert.Zero(t, result)
		})
	}
}
