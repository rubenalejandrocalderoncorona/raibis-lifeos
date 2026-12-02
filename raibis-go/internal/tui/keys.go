package tui

import "github.com/charmbracelet/bubbles/key"

// Keys holds global key bindings used across the Raibis LifeGame TUI.
var Keys = struct {
	Up      key.Binding
	Down    key.Binding
	Left    key.Binding
	Right   key.Binding
	TabNext key.Binding
	TabPrev key.Binding

	View1 key.Binding
	View2 key.Binding
	View3 key.Binding
	View4 key.Binding
	View5 key.Binding
	View6 key.Binding
	View7 key.Binding
	View8 key.Binding

	Capture key.Binding
	CoPilot key.Binding
	Filter  key.Binding
	Help    key.Binding
	Quit    key.Binding
}{
	Up:      key.NewBinding(key.WithKeys("k", "up")),
	Down:    key.NewBinding(key.WithKeys("j", "down")),
	Left:    key.NewBinding(key.WithKeys("h", "left")),
	Right:   key.NewBinding(key.WithKeys("l", "right")),
	TabNext: key.NewBinding(key.WithKeys("tab")),
	TabPrev: key.NewBinding(key.WithKeys("shift+tab")),

	View1: key.NewBinding(key.WithKeys("1")),
	View2: key.NewBinding(key.WithKeys("2")),
	View3: key.NewBinding(key.WithKeys("3")),
	View4: key.NewBinding(key.WithKeys("4")),
	View5: key.NewBinding(key.WithKeys("5")),
	View6: key.NewBinding(key.WithKeys("6")),
	View7: key.NewBinding(key.WithKeys("7")),
	View8: key.NewBinding(key.WithKeys("8")),

	Capture: key.NewBinding(key.WithKeys(" ", ":")),
	CoPilot: key.NewBinding(key.WithKeys("ctrl+h")),
	Filter:  key.NewBinding(key.WithKeys("/")),
	Help:    key.NewBinding(key.WithKeys("?")),
	Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c")),
}
