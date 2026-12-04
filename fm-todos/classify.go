package main

import (
	"strings"
)

// Worker badges: the display label is also the badge identity, so compare against these, never literals.
const (
	BadgeWorking    = "进行中"
	BadgeRunning    = "运行中"
	BadgeScouting   = "调研中"
	BadgeValidating = "验证中"
	BadgeFixing     = "修复中"
	BadgeCI         = "CI 中"
	BadgeDecide     = "待拍板"
	BadgeDecision   = "待决策"
	BadgeMerge      = "待合并"
	BadgeReview     = "待评审"
	BadgeWrapUp     = "待收尾"
	BadgeUpstream   = "等上游"
	BadgeBlockedBy  = "等依赖"
	BadgePaused     = "已暂停"
	BadgeBlocked    = "已阻塞"
	BadgeFailed     = "已失败"
	BadgeUnsynced   = "待同步"
	BadgeSyncing    = "同步中"
)

func classifyWaitBadge(text, prNum string) (string, StatusKind, bool) {
	low := strings.ToLower(text)
	for _, tok := range []string{"upstream", "maintainer", "full-ci", "上游", "维护者"} {
		if strings.Contains(low, tok) {
			return BadgeUpstream, StatusWait, true
		}
	}
	hasReview := strings.Contains(low, "review") || strings.Contains(low, "评审")
	hasMerge := strings.Contains(low, "merge") || strings.Contains(low, "合并") || strings.Contains(low, "合入")
	if hasReview && hasMerge {
		return BadgeReview, StatusWait, true
	}
	if hasMerge || (strings.Contains(low, "部署") && prNum != "") {
		return BadgeMerge, StatusWait, true
	}
	if hasReview && prNum != "" {
		return BadgeReview, StatusWait, true
	}
	for _, tok := range []string{"依赖", "blocked", "waiting for", "等待生产"} {
		if strings.Contains(low, tok) {
			return BadgeBlockedBy, StatusWait, true
		}
	}
	return "", StatusWait, false
}

func classifyWorker(row *rawRecord, task *rawTask, fastOnly bool) (badge string, st StatusKind, summary, fullDetail, prNum, prURL string) {
	if row != nil {
		prURL = row.PRURL
	}
	if task != nil && task.PR != nil && task.PR.URL != "" {
		prURL = task.PR.URL
	}
	prNum = extractPRNum(prURL)
	var blocked []string
	var kind string
	actionable := false
	if row != nil {
		blocked = row.UnresolvedBlockerIDs
		kind = row.Kind
		actionable = row.CaptainActionable && row.State != "done"
	}
	if task != nil && task.Kind != "" {
		kind = task.Kind
	}

	if fastOnly {
		switch {
		case actionable:
			badge, st = BadgeDecide, StatusAlert
			if row != nil {
				summary = compactText(row.HoldReason)
			}
		case len(blocked) > 0:
			badge, st = BadgeBlockedBy, StatusWait
			if row != nil && row.BlockedReason != "" {
				summary = compactText(row.BlockedReason)
			} else {
				summary = "等待 " + strings.Join(blocked, ", ")
			}
		default:
			badge, st = BadgeSyncing, StatusLoading
		}
		fullDetail = summary
		return
	}

	var rawState, csDetail, eventVerb, eventBody string
	if task != nil && task.CurrentState != nil {
		rawState = task.CurrentState.State
		csDetail = compactText(task.CurrentState.Detail)
	}
	if task != nil && task.Hints != nil {
		eventVerb, eventBody = parseEvent(task.Hints.LastEventText)
		if task.Hints.PendingDecision {
			actionable = true
		}
	}
	authoritative := rawState != "" && rawState != "unknown"

	if authoritative {
		switch rawState {
		case "failed":
			badge, st = BadgeFailed, StatusAlert
		case "blocked":
			badge, st = BadgeBlocked, StatusAlert
		case "working":
			low := strings.ToLower(csDetail)
			switch {
			case strings.Contains(low, "validat"):
				badge, st = BadgeValidating, StatusActive
			case strings.Contains(low, "fixing"):
				badge, st = BadgeFixing, StatusActive
			case ciWordRe.MatchString(low):
				badge, st = BadgeCI, StatusActive
			case kind == "scout":
				badge, st = BadgeScouting, StatusActive
			default:
				badge, st = BadgeWorking, StatusActive
			}
		case "paused", "parked":
			if len(blocked) > 0 {
				badge, st = BadgeBlockedBy, StatusWait
			} else if b, s, ok := classifyWaitBadge(csDetail+" "+eventBody, prNum); ok {
				badge, st = b, s
			} else {
				badge, st = BadgePaused, StatusWait
			}
		case "done":
			if len(blocked) > 0 {
				badge, st = BadgeBlockedBy, StatusWait
			} else if prNum != "" {
				badge, st = BadgeMerge, StatusDone
			} else {
				badge, st = BadgeWrapUp, StatusDone
			}
		default:
			badge, st = rawState, StatusWait
		}
	} else {
		switch {
		case actionable:
			reason := ""
			if row != nil {
				reason = row.HoldReason
			}
			badge, st = actionBadgeForReason(reason), StatusAlert
		case len(blocked) > 0:
			badge, st = BadgeBlockedBy, StatusWait
		case eventVerb == "needs-decision":
			badge, st = BadgeDecision, StatusAlert
		case eventVerb == "blocked":
			badge, st = BadgeBlocked, StatusAlert
		case eventVerb == "failed":
			badge, st = BadgeFailed, StatusAlert
		case eventVerb == "working" || eventVerb == "resolved":
			if kind == "scout" {
				badge, st = BadgeScouting, StatusActive
			} else {
				badge, st = BadgeWorking, StatusActive
			}
		case eventVerb == "paused" || eventVerb == "parked":
			if b, s, ok := classifyWaitBadge(eventBody, prNum); ok {
				badge, st = b, s
			} else {
				badge, st = BadgePaused, StatusWait
			}
		case eventVerb == "done":
			if b, s, ok := classifyWaitBadge(eventBody, prNum); ok {
				badge, st = b, s
			} else if prNum != "" {
				badge, st = BadgeMerge, StatusDone
			} else {
				badge, st = BadgeWrapUp, StatusDone
			}
		default:
			if task != nil && task.Endpoint != nil && task.Endpoint.Exists != nil && *task.Endpoint.Exists {
				badge, st = BadgeRunning, StatusActive
			} else {
				badge, st = BadgeUnsynced, StatusIdle
			}
		}
	}

	if actionable && st != StatusAlert {
		reason := ""
		if row != nil {
			reason = row.HoldReason
		}
		badge, st = actionBadgeForReason(reason), StatusAlert
	}

	// Build concise summary and full detail.
	switch {
	case authoritative && !isUnavailableProbeDetail(csDetail):
		lowD := strings.ToLower(csDetail)
		genericBusy := rawState == "working" && (lowD == "working" || lowD == "busy" || strings.HasPrefix(lowD, "harness busy"))
		if genericBusy {
			if eventBody != "" {
				summary = eventBody
			}
		} else {
			summary = csDetail
		}
	case len(blocked) > 0:
		if row != nil && row.BlockedReason != "" {
			summary = compactText(row.BlockedReason)
		} else {
			summary = "等待 " + strings.Join(blocked, ", ")
		}
	case eventBody != "":
		summary = eventBody
	case row != nil && row.HoldReason != "":
		summary = compactText(row.HoldReason)
	}
	fullDetail = summary
	if eventBody != "" && eventBody != summary && !strings.Contains(fullDetail, eventBody) {
		if fullDetail == "" {
			fullDetail = eventBody
		} else {
			fullDetail += "\n最新事件：" + eventBody
		}
	}
	summary = cleanHumanSummary(stripLeadingPR(summary, prNum))
	return
}

func isLandedRecord(row rawRecord) bool {
	if row.State != "done" || !row.Structured {
		return false
	}
	if row.Kind == "scout" && row.ReportPath != "" {
		return true
	}
	if row.Kind != "scout" && row.Kind != "captain" && row.HoldKind != "captain" {
		verb := ""
		if row.Completion != nil {
			verb = row.Completion.Verb
		}
		if verb == "merged" && row.PRURL != "" {
			return true
		}
		if verb == "done" && row.LocalNote != "" {
			return true
		}
		if row.PRURL == "" && row.ReportPath == "" && row.LocalNote == "" {
			return true
		}
	}
	return false
}
