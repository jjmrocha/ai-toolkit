// Package rest builds the HTTP client the toolkit's API clients share, and
// reads the bodies they stream back. [NewClient] returns a client for a base
// URL with the timeout and retry policy every provider uses. [WithIdleTimeout]
// bounds how long a streamed body may go quiet, and [Events] reads it as
// server-sent events.
package rest
