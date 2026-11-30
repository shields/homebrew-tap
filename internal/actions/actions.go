// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Package actions is the interface between a release tool and the GitHub
// Actions runner: environment variables, the log, and the working directory.
package actions

import (
	"fmt"
	"log"

	"msrl.dev/homebrew-tap/internal/github"
)

// Job is the environment of one subcommand run.
type Job struct {
	// Getenv looks up an environment variable. Unset and empty variables are
	// the same.
	Getenv func(string) string
	// Dir is the working directory of subprocesses and the root of relative
	// paths; empty means the process working directory.
	Dir string
	// Log receives the tool's log output.
	Log *log.Logger
}

// RequireEnv returns the value of an environment variable that must be set
// and non-empty.
func (j *Job) RequireEnv(key string) (string, error) {
	value := j.Getenv(key)
	if value == "" {
		return "", fmt.Errorf("Missing %s", key)
	}

	return value, nil
}

// GitHub returns a client for GITHUB_API_URL and GITHUB_SERVER_URL that
// authenticates with the token in the environment variable tokenVar.
func (j *Job) GitHub(tokenVar string) (*github.Client, error) {
	token, err := j.RequireEnv(tokenVar)
	if err != nil {
		return nil, err
	}

	return github.New(j.Getenv("GITHUB_API_URL"), j.Getenv("GITHUB_SERVER_URL"), token), nil
}
