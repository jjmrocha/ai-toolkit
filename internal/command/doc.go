// Package command runs child processes.
//
// [Run] runs a command and returns its output and exit status. [Process] is a
// running child whose output arrives line by line. [InheritedEnv] builds an
// environment for a child without the caller's credentials.
package command
