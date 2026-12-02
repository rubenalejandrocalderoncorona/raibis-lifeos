package main

import (
	"fmt"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/raibis/raibis-go/internal/cmdutil"
	"github.com/raibis/raibis-go/internal/storage"
	"github.com/raibis/raibis-go/internal/tui"
	"github.com/raibis/raibis-go/internal/vault"
)

func main() {
	dbPath := cmdutil.DefaultDBPath()
	store, err := storage.Open(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "raibis: cannot open database %s: %v\n", dbPath, err)
		os.Exit(1)
	}
	defer store.Close()

	vlt, _ := vault.New(cmdutil.DefaultVaultPath())

	p := tea.NewProgram(
		tui.NewGame(store, vlt, dbPath, ""),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
