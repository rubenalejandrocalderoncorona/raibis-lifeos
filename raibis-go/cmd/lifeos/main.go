package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "server":
		runServer(os.Args[2:])
	case "tui":
		runTUI(os.Args[2:])
	case "agent":
		runAgent(os.Args[2:])
	case "mcp":
		runMCP(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %q\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage: lifeos <command> [flags]

Commands:
  tui      Launch the Raibis LifeGame RPG Terminal UI
           --db       <path>   SQLite database path    (default: ~/.local/share/raibis/lifeos.db)
           --vault    <path>   Vault root directory    (default: ~/LifeOS_Vault)
           --preview          Preview locked designs without saving or buying
           --theme   <name>   Override the saved color palette (try graphite)
           --harness  <name>   AI Agent Harness        (default: hermes; supports claude, codex, gemini, opencode, custom)

  agent    Headless CLI for AI Harnesses (Hermes, Claude, Codex, Gemini, etc.)
           lifeos agent status --json
           lifeos agent <goal|project|sprint|task|habit|character|sanctuary|harness> <action> [--json]

  mcp      Start stdio JSON-RPC 2.0 MCP server for any MCP-capable AI Harness
           --db       <path>   SQLite database path    (default: ~/.local/share/raibis/lifeos.db)

  server   Start the HTTP API server (listens on a Unix socket by default)
           --socket   <path>   Unix domain socket path (default: ~/.local/share/raibis/lifeos.sock)
           --db       <path>   SQLite database path    (default: ~/.local/share/raibis/lifeos.db)
           --vault    <path>   Vault root directory    (default: ~/LifeOS_Vault)
           --port     <port>   Also bind TCP port for the web GUI (e.g. 3344)`)
}
