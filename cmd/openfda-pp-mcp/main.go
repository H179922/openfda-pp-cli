// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: restored entrypoint. The generator emitted this file, but the
// unanchored "openfda-pp-mcp" line in .gitignore kept cmd/openfda-pp-mcp/
// out of git, so `go build ./cmd/openfda-pp-mcp` failed on a fresh clone.
// Body matches the Printing Press stdio template used by sibling CLIs.

package main

import (
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/server"
	mcptools "openfda-pp-cli/internal/mcp"
)

func main() {
	s := server.NewMCPServer(
		"OpenFDA",
		"1.0.0",
		server.WithToolCapabilities(false),
	)

	mcptools.RegisterTools(s)

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
		os.Exit(1)
	}
}
