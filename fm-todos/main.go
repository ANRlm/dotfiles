package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
)

func main() {
	once := flag.Bool("once", false, "print one snapshot and exit")
	flag.Parse()

	if *once || !isatty.IsTerminal(os.Stdout.Fd()) {
		data := Collect(false)
		fmt.Print(formatOnce(data))
		if len(data.Errors) > 0 {
			os.Exit(1)
		}
		return
	}

	m := newModel()
	p := tea.NewProgram(&m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
