package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/raibis/raibis-go/internal/cmdutil"
	"github.com/raibis/raibis-go/internal/storage"
	"github.com/raibis/raibis-go/internal/tui"
	st "github.com/raibis/raibis-go/internal/tui/styles"
	"github.com/raibis/raibis-go/internal/vault"
)

func runTUI(args []string) {
	fs := flag.NewFlagSet("tui", flag.ExitOnError)
	dbFlag := fs.String("db", cmdutil.DefaultDBPath(), "SQLite database path")
	vaultFlag := fs.String("vault", cmdutil.DefaultVaultPath(), "Vault root directory")
	previewFlag := fs.Bool("preview", false, "Temporarily preview locked wardrobe and Sanctuary items")
	harnessFlag := fs.String("harness", "", "AI Agent Harness (default: hermes; supports claude, codex, gemini, opencode, custom)")
	var theme string
	themeChoices := strings.Join(st.ThemeKeys(), ", ")
	fs.Func("theme", "Override the saved color palette for this session ("+themeChoices+")", func(value string) error {
		if _, ok := st.Themes[value]; !ok {
			return fmt.Errorf("unknown theme %q; choose from %s", value, themeChoices)
		}
		theme = value
		return nil
	})
	fs.Parse(args) //nolint:errcheck — ExitOnError handles it

	store, err := storage.Open(*dbFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lifeos tui: cannot open database %s: %v\n", *dbFlag, err)
		os.Exit(1)
	}
	defer store.Close()

	vlt, _ := vault.New(*vaultFlag)

	app := tui.NewGame(store, vlt, *dbFlag, *harnessFlag)
	app.SetDesignPreview(*previewFlag)
	app.SetThemeOverride(theme)
	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
