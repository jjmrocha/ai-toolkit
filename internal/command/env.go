package command

import (
	"os"
	"slices"
	"strings"

	"github.com/jjmrocha/go-algo/sets"
)

var defaultEnvNames = []string{
	"HOME",
	"LOGNAME",
	"PATH",
	"SHELL",
	"TERM",
	"USER",
	"TMPDIR",
	"LANG",
	"TZ",
	"SSL_CERT_DIR",
	"SSL_CERT_FILE",
	"HTTP_PROXY",
	"HTTPS_PROXY",
	"NO_PROXY",
	"http_proxy",
	"https_proxy",
	"no_proxy",
}

// InheritedEnv returns a child's environment with only the basic variables:
// those for the user, the tools, TLS, proxies and locale, and the ones named in
// extra. The child does not get the credentials in the caller's environment.
//
// A variable that is not set is skipped. The result is sorted, and never nil,
// because a nil Env passes the caller's whole environment.
func InheritedEnv(extra []string) []string {
	allowed := sets.New(defaultEnvNames...)
	allowed.Add(extra...)

	env := make([]string, 0)

	for _, entry := range os.Environ() {
		name, _, found := strings.Cut(entry, "=")
		if !found {
			continue
		}

		if allowed.Contains(name) || strings.HasPrefix(name, "LC_") {
			env = append(env, entry)
		}
	}

	slices.Sort(env)

	return env
}
