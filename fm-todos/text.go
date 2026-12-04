package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	prURLRe           = regexp.MustCompile(`https://github\.com/[^/\s]+/[^/\s]+/pull/(\d+)`)
	prRefURLRe        = regexp.MustCompile(`(?i)(?:PR\s+)?https://github\.com/[^/\s]+/[^/\s]+/pull/(\d+)`)
	leadingPRPrefixRe = regexp.MustCompile(`(?i)^PR\s*#?(\d+)(?:\s*[·:：,-]\s*|\s+)`)
	answeredPrefixRe  = regexp.MustCompile(`(?i)^answered\s*[:：]\s*`)
	corrPrefixRe      = regexp.MustCompile(`(?i)^(?:corr=[A-Za-z0-9_-]+\s*)+`)
	viaHelperRe       = regexp.MustCompile(`\s*\([^)]*via-helper\)\s*$`)
	truncatedSuffixRe = regexp.MustCompile(`\s*\[truncated\]$`)
	runSuffixRe       = regexp.MustCompile(`\s*·\s*(?:earlier\s+)?run:\s*[A-Za-z0-9_-]+$`)
	childPrefixRe     = regexp.MustCompile(`(?i)^child\s+[A-Za-z0-9_.-]+\s+(?:done|working|paused|blocked|failed|resolved|pr\s+ready)\s*[:：]\s*`)
	mergedPrefixRe    = regexp.MustCompile(`(?i)^merged\s+[A-Za-z0-9_.-]+\s+`)
	kvMetaTailRe      = regexp.MustCompile(`\s+(?:pr=(?:https?://\S+|PR\s*#\d+)|mode=[A-Za-z0-9_-]+|yolo=(?:on|off))\b`)
	alertTagPrefixRe  = regexp.MustCompile(`(?i)^EXPOSURE\s+ALERT\s*(?:\([^)]*\))?\s*[:：]\s*`)
	spaceRe           = regexp.MustCompile(`\s+`)
	eventRe           = regexp.MustCompile(`(?s)^([a-z][a-z-]*)(?:\s+\[[^\]]+\])*\s*:\s*(.*)$`)
	eventAtRe         = regexp.MustCompile(`\[at=(\d+)\]`)
	ciWordRe          = regexp.MustCompile(`\bci\b`)
)

func isUnavailableProbeDetail(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" || low == "unknown" || low == "none" {
		return true
	}
	return strings.HasPrefix(low, "harness state unavailable") ||
		strings.Contains(low, "no current-state source available")
}

// alertRollupLabels derives consistent Chinese wording for rollup nodes (Captain / First Mate / Second Mate)
// directly from the actual underlying alert items so parent nodes never contradict child badges.
func alertRollupLabels(items []*TopoNode) (badgeWord, summaryPrefix, edgeLabel string) {
	if len(items) == 0 {
		return "待处理", "待处理：", "待你处理"
	}
	common := ""
	for i, it := range items {
		b := strings.TrimSpace(it.Badge)
		if b == BadgeDecision {
			b = BadgeDecide
		}
		if i == 0 {
			common = b
		} else if b != common {
			common = ""
			break
		}
	}
	switch common {
	case BadgeMerge:
		return BadgeMerge, "待合并：", BadgeMerge
	case BadgeDecide:
		return BadgeDecide, "待拍板：", BadgeDecide
	case BadgeBlocked:
		return BadgeBlocked, "已阻塞：", "阻塞上报"
	case BadgeFailed:
		return BadgeFailed, "已失败：", "异常上报"
	default:
		return "待处理", "待处理：", "待你处理"
	}
}

func actionBadgeForReason(reason string) string {
	low := strings.ToLower(reason)
	if strings.Contains(low, "merge") || strings.Contains(reason, "合并") {
		return BadgeMerge
	}
	return BadgeDecide
}

// cleanHumanSummary strips mechanical event scaffolding so card summaries read cleanly.
func cleanHumanSummary(s string) string {
	if s == "" {
		return ""
	}
	s = kvMetaTailRe.ReplaceAllString(s, "")
	s = compactText(s)
	s = childPrefixRe.ReplaceAllString(s, "")
	s = mergedPrefixRe.ReplaceAllString(s, "已合入 ")
	s = alertTagPrefixRe.ReplaceAllString(s, "暴露告警：")
	s = kvMetaTailRe.ReplaceAllString(s, "")
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

// IsStale reports whether an active node has gone quiet past its expected heartbeat window.
func (n *TopoNode) IsStale(now time.Time) bool {
	if n == nil || n.LastActivityAt.IsZero() {
		return false
	}
	age := now.Sub(n.LastActivityAt)
	switch n.Role {
	case RoleWorker:
		return n.Status == StatusActive && age >= 30*time.Minute
	case RoleFirstMate:
		return n.AgentAlive == "alive" && age >= 10*time.Minute
	default:
		return false
	}
}

func firstmateRoot() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "firstmate")
}

func firstmateHome() string {
	if v := os.Getenv("FM_HOME"); v != "" {
		return v
	}
	return firstmateRoot()
}

func routesScriptPath() string {
	exe, err := os.Executable()
	if err == nil {
		if resolved, err2 := filepath.EvalSymlinks(exe); err2 == nil {
			exe = resolved
		}
		candidate := filepath.Join(filepath.Dir(exe), "routes.sh")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "dotfiles/fm-todos/routes.sh")
}

func extractEventTime(text string) time.Time {
	m := eventAtRe.FindStringSubmatch(text)
	if len(m) < 2 {
		return time.Time{}
	}
	sec, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

func compactText(s string) string {
	if s == "" {
		return ""
	}
	s = prRefURLRe.ReplaceAllString(s, "PR #$1")
	s = viaHelperRe.ReplaceAllString(s, "")
	s = runSuffixRe.ReplaceAllString(s, "")
	s = truncatedSuffixRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	s = corrPrefixRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func cleanEventBody(body string) string {
	if body == "" {
		return ""
	}
	if answeredPrefixRe.MatchString(body) {
		rest := strings.TrimSpace(answeredPrefixRe.ReplaceAllString(body, ""))
		if rest != "" {
			return "已答复 · " + rest
		}
	}
	return body
}

func parseEvent(text string) (string, string) {
	t := strings.TrimSpace(text)
	if t == "" {
		return "", ""
	}
	m := eventRe.FindStringSubmatch(t)
	if len(m) < 3 {
		return "", cleanEventBody(compactText(t))
	}
	return m[1], cleanEventBody(compactText(m[2]))
}

func extractPRNum(url string) string {
	if url == "" {
		return ""
	}
	m := prURLRe.FindStringSubmatch(url)
	if len(m) < 2 {
		return ""
	}
	return "#" + m[1]
}

func stripLeadingPR(detail, prNum string) string {
	if detail == "" || prNum == "" {
		return detail
	}
	num := strings.TrimPrefix(prNum, "#")
	m := leadingPRPrefixRe.FindStringSubmatchIndex(detail)
	if len(m) < 4 || detail[m[2]:m[3]] != num {
		return detail
	}
	stripped := strings.TrimSpace(detail[m[1]:])
	if stripped == "" {
		return detail
	}
	return stripped
}

func shortenRepo(repo, project string) string {
	if repo != "" {
		return repo
	}
	if project != "" {
		return filepath.Base(project)
	}
	return ""
}

func formatAge(t time.Time, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// canonicalPRURL reduces a GitHub PR link to owner/repo/pull/N so links with suffixes or fragments compare equal.
func canonicalPRURL(u string) string {
	if m := prURLRe.FindString(u); m != "" {
		return strings.ToLower(m)
	}
	return ""
}

// agoText is formatAge with an explicit "前" so a bare "59m" on a card reads as elapsed time.
func agoText(t, now time.Time) string {
	if a := formatAge(t, now); a != "" {
		return a + "前"
	}
	return ""
}
