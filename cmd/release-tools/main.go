// Copyright © 2026 Michael Shields
// SPDX-License-Identifier: Apache-2.0

// Command release-tools runs the release steps of the Homebrew tap: planning
// the bottles of the pulled projects, bumping their formulae, guarding the pull
// requests that do it, and testing the formulae. Each step reads its inputs
// from the GitHub Actions environment and reports through its log and exit
// status.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"msrl.dev/homebrew-tap/internal/actions"
	"msrl.dev/homebrew-tap/internal/bump"
	"msrl.dev/homebrew-tap/internal/formulatest"
	"msrl.dev/homebrew-tap/internal/guard"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	job := &actions.Job{Getenv: os.Getenv, Log: log.New(os.Stdout, "", 0)}
	status := run(ctx, os.Args[1:], job, log.New(os.Stderr, "", 0))
	stop()
	os.Exit(status)
}

// run runs the subcommand named by args and returns the process exit status:
// 0 on success, 1 when the command fails, 2 on a usage error.
func run(ctx context.Context, args []string, job *actions.Job, errLog *log.Logger) int {
	var command func(context.Context, *actions.Job) error
	if len(args) == 1 {
		switch args[0] {
		case "bump":
			command = bump.Run
		case "bottle-plan":
			command = bump.Plan
		case "guard":
			command = guard.Run
		case "test-formulae":
			command = formulatest.Run
		default:
		}
	}
	if command == nil {
		errLog.Print("Usage: release-tools <bump|bottle-plan|guard|test-formulae>")

		return 2
	}
	if err := command(ctx, job); err != nil {
		errLog.Print(err)

		return 1
	}

	return 0
}
