package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// cmdCopy puts text on the macOS clipboard.
func cmdCopy(text, label string) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return actionResultMsg{err: fmt.Errorf("复制失败: %w", err)}
		}
		return actionResultMsg{text: "已复制 " + label}
	}
}

// copyTarget picks the most useful text to copy for a node: PR link, then report path, then task ID.
func copyTarget(n *TopoNode) (text, label string) {
	switch {
	case n == nil:
		return "", ""
	case n.PRURL != "":
		return n.PRURL, "PR 链接"
	case n.ReportAbsPath != "":
		return n.ReportAbsPath, "报告路径"
	case n.Role == RoleWorker || n.Role == RoleSecondMate:
		return n.ID, "ID " + n.ID
	}
	return "", ""
}

// cmdJumpTerminal focuses the terminal tab/pane the agent runs in.
func cmdJumpTerminal(t TermTarget, label string) tea.Cmd {
	return func() tea.Msg {
		if err := jumpTerminal(t); err != nil {
			return actionResultMsg{err: fmt.Errorf("跳转失败: %w", err)}
		}
		return actionResultMsg{text: "已跳到 " + label + " 的终端"}
	}
}

func jumpTerminal(t TermTarget) error {
	switch t.Backend {
	case "rex":
		return jumpRex(t)
	case "herdr":
		cmd := exec.Command("herdr", "tab", "focus", t.Target, "--session", t.Session)
		cmd.Env = append(os.Environ(), "HERDR_SESSION="+t.Session)
		return runQuiet(cmd)
	case "tmux":
		// switch-client moves this client when fm-todos itself runs inside tmux; otherwise
		// select-window makes it the active window for whoever attaches to that session.
		verb := "select-window"
		if os.Getenv("TMUX") != "" {
			verb = "switch-client"
		}
		return runQuiet(exec.Command("tmux", verb, "-t", t.Target))
	}
	return errors.New("没有记录终端位置")
}

func jumpRex(t TermTarget) error {
	base := []string{}
	if t.Server != "" {
		base = append(base, "-S", t.Server)
	}
	if t.Session != "" {
		// A Rex app shows one session at a time, so switch the apps to the task's session first.
		ls := append(append([]string{}, base...), "client", "ls", "--json")
		if b := os.Getenv("REX_BLOCK"); b != "" {
			ls = append(ls, "-s", b)
		}
		out, err := exec.Command("rex", ls...).Output()
		if err != nil {
			return fmt.Errorf("rex client ls: %w", err)
		}
		var res struct {
			Clients []struct {
				ID   string `json:"client_id"`
				Info struct {
					Kind string `json:"kind"`
				} `json:"info"`
			} `json:"clients"`
		}
		if err := json.Unmarshal(out, &res); err != nil {
			return fmt.Errorf("rex client ls: %w", err)
		}
		for _, c := range res.Clients {
			if c.Info.Kind != "app" {
				continue
			}
			args := append(append([]string{}, base...), "-C", c.ID, "do", "session.select", "session_id="+t.Session)
			if err := runQuiet(exec.Command("rex", args...)); err != nil {
				return err
			}
		}
	}
	args := append(append([]string{}, base...), "focus")
	if t.Session != "" {
		args = append(args, "-s", t.Session)
	}
	return runQuiet(exec.Command("rex", append(args, t.Target)...))
}

func runQuiet(cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%s: %s", cmd.Args[0], firstLine(msg))
		}
		return err
	}
	return nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
