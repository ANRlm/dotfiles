package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-isatty"
)

func main() {
	once := flag.Bool("once", false, "render one topology snapshot to stdout and exit")
	demo := flag.Bool("demo", false, "use built-in demo fleet topology instead of reading ~/firstmate")
	listMode := flag.Bool("list", false, "start in fm-todos style vertical list view")
	width := flag.Int("width", 140, "canvas width used with --once")
	theme := flag.String("theme", "auto", "color theme: auto, dark or light")
	version := flag.Bool("version", false, "print the build version and exit")
	flag.Parse()

	if *version {
		fmt.Println("fm-todos " + buildVersion())
		return
	}
	switch *theme {
	case "dark", "light":
		// Overrides lipgloss detection so AdaptiveColor styles and the canvas palette agree.
		lipgloss.SetHasDarkBackground(*theme == "dark")
	case "auto":
	default:
		fmt.Fprintln(os.Stderr, "--theme must be auto, dark or light")
		os.Exit(2)
	}

	if *once || !isatty.IsTerminal(os.Stdout.Fd()) {
		var topo *FleetTopology
		if *demo {
			topo = DemoTopology()
		} else {
			topo = Collect(false)
		}
		sc := BuildScene(topo, DefaultPalette(), LayoutOptions{
			ViewWidth: *width,
			Collapsed: map[string]bool{},
			AnimFrame: 0,
			Now:       time.Now(),
		})
		fmt.Println(sc.Canvas.RenderFull())
		if !*demo && len(topo.Errors) > 0 {
			for _, e := range topo.Errors {
				fmt.Fprintf(os.Stderr, "⚠ %s: %s\n", e.Owner, e.Message)
			}
			os.Exit(1)
		}
		return
	}

	m := newModel(appConfig{
		Demo:     *demo,
		ListMode: *listMode,
	})
	p := tea.NewProgram(&m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// buildVersion reports the git commit Go stamped into the binary (go build inside the repo does this automatically).
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	var rev, at string
	dirty := false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.time":
			at = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "unknown"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		rev += "-dirty"
	}
	if at != "" {
		rev += " (" + at + ")"
	}
	return rev
}
