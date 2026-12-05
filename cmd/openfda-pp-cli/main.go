// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: restored entrypoint. The generator emitted this file, but the
// unanchored "openfda-pp-cli" line in .gitignore kept cmd/openfda-pp-cli/
// out of git, so `go build ./cmd/openfda-pp-cli` failed on a fresh clone.
// Body matches the Printing Press template used by sibling CLIs.

package main

import (
	"fmt"
	"os"

	"openfda-pp-cli/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(cli.ExitCode(err))
	}
}
