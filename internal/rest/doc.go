// Package rest is the HTTP code that the API clients share. [NewClient] returns
// a client with the common timeout and retry policy. [WithIdleTimeout] stops a
// streamed body that sends no data, and [Events] reads one as server-sent
// events.
package rest
