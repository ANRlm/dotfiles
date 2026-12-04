package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

func buildWorkersFromHome(owner, parentKey string, hs cachedHome, fastOnly bool, skipIDs map[string]bool) (workers []*TopoNode, queued []*TopoNode, landed []*TopoNode, needYou []*TopoNode) {
	if hs.Snap == nil {
		return nil, nil, nil, nil
	}
	snap := hs.Snap
	tasksByID := make(map[string]*rawTask, len(snap.Tasks))
	for i := range snap.Tasks {
		t := &snap.Tasks[i]
		if t.ID != "" && t.Kind != "secondmate" && !skipIDs[t.ID] {
			tasksByID[t.ID] = t
		}
	}

	titleByID := make(map[string]string, len(snap.Backlog.Records))
	titleByPR := make(map[string]string)
	repoByID := make(map[string]string)
	for _, r := range snap.Backlog.Records {
		title := r.Title
		if title == "" {
			title = r.Raw
		}
		if title == "" {
			title = r.ID
		}
		if r.ID != "" && title != "" {
			titleByID[r.ID] = title
		}
		if r.ID != "" && r.Repo != "" {
			repoByID[r.ID] = r.Repo
		}
		if pr := extractPRNum(r.PRURL); pr != "" && title != "" {
			titleByPR[pr] = title
		}
	}
	for id, t := range tasksByID {
		if t.PR != nil {
			if pr := extractPRNum(t.PR.URL); pr != "" && titleByID[id] != "" {
				titleByPR[pr] = titleByID[id]
			}
		}
	}

	seenTaskIDs := make(map[string]bool)
	seenNeedYou := make(map[string]bool)
	workersByID := make(map[string]*TopoNode)
	for i := range snap.Backlog.Records {
		row := &snap.Backlog.Records[i]
		title := row.Title
		if title == "" {
			title = row.Raw
		}
		if title == "" {
			title = row.ID
		}
		if title == "" {
			continue
		}
		task := tasksByID[row.ID]
		actionable := row.CaptainActionable && row.State != "done"

		// Capture landed done items for vertical list view; only keep in active workers if live endpoint exists.
		if row.State == "done" {
			hasLiveEP := task != nil && task.Endpoint != nil && task.Endpoint.Exists != nil && *task.Endpoint.Exists
			if isLandedRecord(*row) {
				date := ""
				if row.Completion != nil {
					date = row.Completion.Date
				}
				repAbs := ""
				if row.ReportPath != "" {
					if filepath.IsAbs(row.ReportPath) {
						repAbs = row.ReportPath
					} else if !hs.Source.Remote {
						repAbs = filepath.Join(hs.Source.Home, row.ReportPath)
					}
				}
				var landedAt time.Time
				if row.ID != "" {
					if at, ok := hs.OutcomeTimes[row.ID]; ok {
						landedAt = at
					} else if tc, ok := hs.Timelines[row.ID]; ok {
						landedAt = tc.Newest
					}
				}
				if landedAt.IsZero() && repAbs != "" {
					if info, err := os.Stat(repAbs); err == nil {
						landedAt = info.ModTime()
					}
				}
				landed = append(landed, &TopoNode{
					Key:            fmt.Sprintf("landed:%s:%s", owner, row.ID+"-"+title),
					ID:             row.ID,
					Role:           RoleWorker,
					Owner:          owner,
					ParentKey:      parentKey,
					Title:          title,
					Summary:        compactText(row.LocalNote),
					FullDetail:     compactText(row.LocalNote),
					Badge:          "已完成",
					Status:         StatusDone,
					Date:           date,
					Kind:           row.Kind,
					Repo:           shortenRepo(row.Repo, ""),
					PRNum:          extractPRNum(row.PRURL),
					PRURL:          row.PRURL,
					ReportPath:     row.ReportPath,
					ReportAbsPath:  repAbs,
					LastActivityAt: landedAt,
					IsLanded:       true,
				})
			}
			if !hasLiveEP {
				continue
			}
		}

		isActiveWorker := row.State == "in_flight" && row.CurrentRole != "program" && (row.CurrentRole != "held" || (task != nil && task.CurrentState != nil && task.CurrentState.State == "working"))
		isQueued := (row.State == "queued" || (row.State == "in_flight" && row.CurrentRole == "held" && !isActiveWorker)) && !actionable

		if !isActiveWorker && !actionable && !isQueued {
			continue
		}
		if row.ID != "" {
			seenTaskIDs[row.ID] = true
		}

		node := makeWorkerNode(owner, parentKey, row, task, hs, fastOnly, isQueued)
		if isQueued {
			queued = append(queued, node)
		} else {
			workers = append(workers, node)
			if node.ID != "" {
				workersByID[node.ID] = node
			}
			if node.Actionable {
				needYou = append(needYou, node)
				if row.ID != "" {
					seenNeedYou[row.ID] = true
				}
			}
		}
	}

	// Include live tasks present in snap.Tasks that aren't in backlog in_flight.
	for i := range snap.Tasks {
		t := &snap.Tasks[i]
		if t.ID == "" || t.Kind == "secondmate" || skipIDs[t.ID] || seenTaskIDs[t.ID] {
			continue
		}
		node := makeWorkerNode(owner, parentKey, nil, t, hs, fastOnly, false)
		workers = append(workers, node)
		if node.ID != "" {
			workersByID[node.ID] = node
		}
		if node.Actionable {
			needYou = append(needYou, node)
			seenNeedYou[t.ID] = true
		}
	}

	// The backlog is authoritative for completion. The contribution ledger works off cached PR
	// observations and can keep asking for a merge after the PR merged (e.g. merged by a script
	// that never triggers a re-check), so landed tasks and their PRs never become captain items.
	landedIDs := make(map[string]bool)
	landedPRs := make(map[string]bool)
	for _, r := range snap.Backlog.Records {
		if !isLandedRecord(r) {
			continue
		}
		if r.ID != "" {
			landedIDs[r.ID] = true
		}
		if u := canonicalPRURL(r.PRURL); u != "" {
			landedPRs[u] = true
		}
	}

	// Contributions captain items not already captured (aligned with fm-todos/snapshot.go).
	if snap.Contributions != nil {
		for _, c := range snap.Contributions.Captain {
			id := c.Task
			if id == "" {
				id = c.ID
			}
			if id != "" && seenNeedYou[id] {
				continue
			}
			if (id != "" && landedIDs[id]) || landedPRs[canonicalPRURL(c.URL)] {
				continue
			}
			prNum := extractPRNum(c.URL)
			title := c.Title
			if title == "" && id != "" {
				title = titleByID[id]
			}
			if title == "" && prNum != "" {
				title = titleByPR[prNum]
			}
			if title == "" && prNum != "" {
				title = "PR " + prNum
			}
			if title == "" {
				title = id
			}
			if title == "" {
				title = compactText(c.URL)
			}
			if title == "" {
				continue
			}
			reason := compactText(c.Reason)
			badge := actionBadgeForReason(reason)
			repo := repoByID[id]
			var wtPath, harness, model, effort string
			var term TermTarget
			if t := tasksByID[id]; t != nil {
				if repo == "" {
					repo = shortenRepo("", t.Project)
				}
				if t.Paths != nil && t.Paths.Worktree != nil {
					wtPath = t.Paths.Worktree.Path
				}
				harness = t.Harness
				model = t.Model
			}
			if mi, ok := hs.MetaByID[id]; ok {
				if harness == "" {
					harness = mi.Harness
				}
				if model == "" {
					model = mi.Model
				}
				effort = mi.Effort
				term = mi.Term
			}
			var timeline []StatusEvent
			var lastAct time.Time
			if tc, ok := hs.Timelines[id]; ok {
				timeline = tc.Events
				lastAct = tc.Newest
			}
			keyID := id
			if keyID == "" {
				keyID = prNum
			}
			if keyID == "" {
				keyID = title
			}
			n := &TopoNode{
				Key:            fmt.Sprintf("worker:%s:contrib:%s", owner, keyID),
				ID:             id,
				Role:           RoleWorker,
				Owner:          owner,
				ParentKey:      parentKey,
				Title:          title,
				Summary:        reason,
				FullDetail:     reason,
				Badge:          badge,
				Status:         StatusAlert,
				Harness:        harness,
				Term:           term,
				Model:          model,
				Effort:         effort,
				Repo:           repo,
				PRNum:          prNum,
				PRURL:          c.URL,
				WorktreePath:   wtPath,
				HomePath:       hs.Source.Home,
				LastActivityAt: lastAct,
				Timeline:       timeline,
				Actionable:     true,
				IsContrib:      true,
			}
			needYou = append(needYou, n)
			if id != "" {
				seenNeedYou[id] = true
			}
			// Avoid duplicating a worker card in the architecture diagram when the same task ID is already active.
			if existing, dup := workersByID[id]; dup && existing != nil {
				existing.Actionable = true
				if existing.Status != StatusActive {
					existing.Status = StatusAlert
					existing.Badge = badge
				}
				if existing.Summary == "" && reason != "" {
					existing.Summary = reason
				}
				if existing.FullDetail == "" && reason != "" {
					existing.FullDetail = reason
				}
				if existing.PRNum == "" && prNum != "" {
					existing.PRNum = prNum
					existing.PRURL = c.URL
				}
			} else {
				workers = append(workers, n)
			}
		}
	}

	statusRank := func(s StatusKind) int {
		switch s {
		case StatusAlert:
			return 0
		case StatusActive:
			return 1
		case StatusWait:
			return 2
		case StatusLoading:
			return 3
		case StatusDone:
			return 4
		case StatusOffline:
			return 5
		default:
			return 6
		}
	}
	sort.SliceStable(workers, func(i, j int) bool {
		ri, rj := statusRank(workers[i].Status), statusRank(workers[j].Status)
		if ri != rj {
			return ri < rj
		}
		return workers[i].ID < workers[j].ID
	})
	sort.SliceStable(landed, func(i, j int) bool {
		return landed[i].Date > landed[j].Date
	})

	return workers, queued, landed, needYou
}

func makeWorkerNode(owner, parentKey string, row *rawRecord, task *rawTask, hs cachedHome, fastOnly bool, isQueued bool) *TopoNode {
	var id, title, kind, repo, wtPath, repPath, repAbs string
	var blocked []string
	var actionable bool
	if row != nil {
		id = row.ID
		title = row.Title
		if title == "" {
			title = row.Raw
		}
		kind = row.Kind
		repo = row.Repo
		repPath = row.ReportPath
		blocked = row.UnresolvedBlockerIDs
		actionable = row.CaptainActionable && row.State != "done"
	}
	if task != nil {
		if id == "" {
			id = task.ID
		}
		if title == "" {
			title = task.ID
		}
		if kind == "" {
			kind = task.Kind
		}
		repo = shortenRepo(repo, task.Project)
		if task.Paths != nil {
			if task.Paths.Worktree != nil {
				wtPath = task.Paths.Worktree.Path
			}
			if task.Paths.Report != nil && task.Paths.Report.Path != "" && repPath == "" {
				repPath = task.Paths.Report.Path
			}
		}
	}
	if title == "" {
		title = id
	}
	if repPath != "" {
		if filepath.IsAbs(repPath) {
			repAbs = repPath
		} else if !hs.Source.Remote {
			repAbs = filepath.Join(hs.Source.Home, repPath)
		}
	}

	var badge string
	var st StatusKind
	var summary, fullDetail, prNum, prURL string
	if isQueued && row != nil {
		st = StatusWait
		prURL = row.PRURL
		prNum = extractPRNum(prURL)
		holdReason := compactText(row.HoldReason)
		blockedReason := compactText(row.BlockedReason)
		switch {
		case row.HoldBucket == "blocked" || len(row.UnresolvedBlockerIDs) > 0:
			badge = "等依赖"
			base := holdReason
			if base == "" {
				base = blockedReason
			}
			blockerNote := ""
			if len(row.UnresolvedBlockerIDs) > 0 {
				blockerNote = "等待 " + strings.Join(row.UnresolvedBlockerIDs, ", ")
			}
			if blockerNote != "" && base != "" && !strings.Contains(base, blockerNote) {
				summary = blockerNote + ": " + base
			} else if base != "" {
				summary = base
			} else {
				summary = blockerNote
			}
		case row.HoldBucket == "dated":
			badge = "定时等"
			if row.HoldUntil != "" && holdReason != "" {
				summary = "至 " + row.HoldUntil + " · " + holdReason
			} else if row.HoldUntil != "" {
				summary = "至 " + row.HoldUntil
			} else {
				summary = holdReason
			}
		case row.HoldBucket == "aged":
			badge = "已暂缓"
			prefix := "已暂缓"
			if row.HoldAgeDays != nil {
				prefix = fmt.Sprintf("已暂缓 %dd", *row.HoldAgeDays)
			}
			if holdReason != "" {
				summary = prefix + " · " + holdReason
			} else {
				summary = prefix
			}
		case holdReason != "":
			badge = "等待中"
			summary = holdReason
		default:
			badge = "待排期"
			summary = ""
		}
		fullDetail = summary
	} else {
		badge, st, summary, fullDetail, prNum, prURL = classifyWorker(row, task, fastOnly)
	}

	var harness, model, effort string
	var term TermTarget
	if task != nil {
		harness = task.Harness
		model = task.Model
	}
	if mi, ok := hs.MetaByID[id]; ok {
		if harness == "" {
			harness = mi.Harness
		}
		if model == "" {
			model = mi.Model
		}
		effort = mi.Effort
		term = mi.Term
	}

	var lastAct time.Time
	var timeline []StatusEvent
	if task != nil && task.Hints != nil {
		lastAct = extractEventTime(task.Hints.LastEventText)
	}
	if tc, ok := hs.Timelines[id]; ok {
		timeline = tc.Events
		if lastAct.IsZero() {
			lastAct = tc.Newest
		}
	}

	epExists := false
	agentAlive := ""
	rawState := ""
	stateSource := ""
	if task != nil {
		if task.Endpoint != nil {
			if task.Endpoint.Exists != nil {
				epExists = *task.Endpoint.Exists
			}
			agentAlive = task.Endpoint.AgentAlive
		}
		if task.CurrentState != nil {
			rawState = task.CurrentState.State
			stateSource = task.CurrentState.Source
		}
	}

	var date string
	if row != nil {
		date = row.Since
	}
	var reportExcerpt []string
	if repAbs != "" && !fastOnly && !hs.Source.Remote {
		reportExcerpt = readReportExcerpt(repAbs, 10)
	}

	keyID := id
	if keyID == "" {
		keyID = title
	}
	return &TopoNode{
		Key:            fmt.Sprintf("worker:%s:%s", owner, keyID),
		ID:             id,
		Role:           RoleWorker,
		Owner:          owner,
		ParentKey:      parentKey,
		Title:          title,
		Summary:        summary,
		FullDetail:     fullDetail,
		Badge:          badge,
		Status:         st,
		RawState:       rawState,
		StateSource:    stateSource,
		Date:           date,
		Harness:        harness,
		Term:           term,
		Model:          model,
		Effort:         effort,
		Kind:           kind,
		Repo:           repo,
		PRNum:          prNum,
		PRURL:          prURL,
		AgentAlive:     agentAlive,
		EndpointExists: epExists,
		WorktreePath:   wtPath,
		ReportPath:     repPath,
		ReportAbsPath:  repAbs,
		ReportExcerpt:  reportExcerpt,
		HomePath:       hs.Source.Home,
		Remote:         hs.Source.Remote,
		LastActivityAt: lastAct,
		Timeline:       timeline,
		BlockedBy:      blocked,
		Actionable:     actionable,
		IsQueued:       isQueued,
	}
}

func Collect(fastOnly bool) *FleetTopology {
	return CollectFrom(firstmateRoot(), firstmateHome(), fastOnly, nil)
}

func CollectIncremental(prev *FleetTopology) *FleetTopology {
	return CollectFrom(firstmateRoot(), firstmateHome(), false, prev)
}

func CollectFrom(root, home string, fastOnly bool, prev *FleetTopology) *FleetTopology {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	regFP := computeRegistryFingerprint(home)
	var sources []sourceSpec
	var errs []SourceError

	reuseSources := !fastOnly && prev != nil && !prev.FastOnly && len(prev.Homes) > 0 && prev.RegistryFP == regFP
	if reuseSources {
		if mainHS, ok := prev.Homes["main"]; ok {
			sources = append(sources, mainHS.Source)
			for _, grp := range prev.SecondMates {
				if hs, ok2 := prev.Homes[grp.Mate.ID]; ok2 {
					sources = append(sources, hs.Source)
				} else {
					reuseSources = false
					break
				}
			}
		} else {
			reuseSources = false
		}
	}
	if !reuseSources {
		sources, errs = discoverSources(ctx, root, home)
	}

	now := time.Now()
	preHomeFP := make([]string, len(sources))
	needFetch := make([]bool, len(sources))
	for i, src := range sources {
		if !src.Remote {
			preHomeFP[i] = computeHomeFingerprint(src.Home)
		}
		if fastOnly || !reuseSources {
			needFetch[i] = true
			continue
		}
		cached, ok := prev.Homes[src.Owner]
		if !ok || cached.Err != nil || cached.Snap == nil {
			needFetch[i] = true
			continue
		}
		if src.Remote {
			needFetch[i] = now.Sub(cached.UpdatedAt) >= 15*time.Second
		} else {
			needFetch[i] = preHomeFP[i] != cached.Fingerprint || now.Sub(cached.UpdatedAt) >= 60*time.Second
		}
	}

	homes := make(map[string]cachedHome, len(sources))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, src := range sources {
		if !needFetch[i] {
			homes[src.Owner] = prev.Homes[src.Owner]
			continue
		}
		wg.Add(1)
		go func(s sourceSpec, fp string) {
			defer wg.Done()
			snap, metas, tls, otimes, err := fetchRawSnapshot(ctx, root, home, s, fastOnly)
			mu.Lock()
			homes[s.Owner] = cachedHome{
				Source:       s,
				Snap:         snap,
				MetaByID:     metas,
				Timelines:    tls,
				OutcomeTimes: otimes,
				Err:          err,
				Fingerprint:  fp,
				UpdatedAt:    time.Now(),
			}
			mu.Unlock()
		}(src, preHomeFP[i])
	}
	wg.Wait()

	var localHomes []string
	hasRemote := false
	var fpBuf strings.Builder
	fmt.Fprintf(&fpBuf, "reg:%s;", regFP)
	for i, src := range sources {
		if src.Remote {
			hasRemote = true
		} else {
			localHomes = append(localHomes, src.Home)
			fmt.Fprintf(&fpBuf, "%s=[%s];", src.Home, preHomeFP[i])
		}
		if hs := homes[src.Owner]; hs.Err != nil {
			errs = append(errs, SourceError{Owner: src.Owner, Message: hs.Err.Error()})
		}
	}

	mainHS := homes["main"]
	smTaskByID := make(map[string]*rawTask)
	smCurByID := make(map[string]*rawSecondMateCurrent)
	if mainHS.Snap != nil {
		for i := range mainHS.Snap.Tasks {
			t := &mainHS.Snap.Tasks[i]
			if t.Kind == "secondmate" && t.ID != "" {
				smTaskByID[t.ID] = t
			}
		}
		if mainHS.Snap.SecondMateCurrent != nil {
			for i := range mainHS.Snap.SecondMateCurrent.Records {
				r := &mainHS.Snap.SecondMateCurrent.Records[i]
				if r.ID != "" {
					smCurByID[r.ID] = r
				}
			}
		}
	}

	registeredSMs := make(map[string]bool, len(sources))
	owners := make([]string, 0, len(sources))
	for _, src := range sources {
		owners = append(owners, src.Owner)
		if src.Owner != "main" {
			registeredSMs[src.Owner] = true
		}
	}
	regMeta := readSecondMateRegistryDetails(home)

	// Build Direct Workers under First Mate (main home).
	directWorkers, directQueued, directLanded, mainNeedYou := buildWorkersFromHome("main", "firstmate", mainHS, fastOnly, registeredSMs)

	// Build Second Mates and their Workers.
	var secondMates []*SecondMateGroup
	allNeedYou := append([]*TopoNode{}, mainNeedYou...)
	totalStats := NodeStats{}
	for _, w := range directWorkers {
		countWorkerStat(&totalStats, w)
	}
	totalStats.Queued += len(directQueued)

	for _, src := range sources {
		if src.Owner == "main" {
			continue
		}
		totalStats.TotalMates++
		hs := homes[src.Owner]
		smKey := "sm:" + src.Owner
		smTask := smTaskByID[src.Owner]
		smCur := smCurByID[src.Owner]
		meta := mainHS.MetaByID[src.Owner]

		workers, queued, landed, smNeedYou := buildWorkersFromHome(src.Owner, smKey, hs, fastOnly, nil)
		allNeedYou = append(allNeedYou, smNeedYou...)

		var smStats NodeStats
		for _, w := range workers {
			countWorkerStat(&smStats, w)
			countWorkerStat(&totalStats, w)
		}
		smStats.Queued = len(queued)
		totalStats.Queued += len(queued)

		smNode := buildSecondMateNode(src, smKey, smTask, smCur, meta, mainHS.Timelines[src.Owner], smStats, smNeedYou, workers, hs.Err, fastOnly)
		if rm, ok := regMeta[src.Owner]; ok {
			smNode.Scope = rm.Scope
			smNode.Projects = rm.Projects
		}
		if smNode.AgentAlive == "alive" || smNode.Status == StatusActive || smNode.Status == StatusWait || smNode.Status == StatusIdle || smNode.Status == StatusDone {
			if smNode.Status != StatusOffline {
				totalStats.OnlineMates++
			}
		}

		errMsg := ""
		if hs.Err != nil {
			errMsg = hs.Err.Error()
		}
		secondMates = append(secondMates, &SecondMateGroup{
			Mate:    smNode,
			Workers: workers,
			Queued:  queued,
			Landed:  landed,
			Err:     errMsg,
		})
	}

	alertWord, alertPrefix, alertEdge := alertRollupLabels(allNeedYou)

	// Build First Mate node from main pulse + fleet rollup.
	pulse := readFirstMatePulse(home)
	fmStatus := StatusActive
	fmBadge := "值守中"
	if fastOnly {
		fmStatus = StatusLoading
		fmBadge = "同步中"
	} else if !pulse.Alive && pulse.LastBeatAt.IsZero() && len(secondMates) == 0 {
		fmStatus = StatusOffline
		fmBadge = "未运行"
	} else if len(allNeedYou) > 0 {
		fmStatus = StatusAlert
		fmBadge = fmt.Sprintf("%d %s", len(allNeedYou), alertWord)
	} else if totalStats.Working > 0 {
		fmStatus = StatusActive
		fmBadge = fmt.Sprintf("协调 %d 项", totalStats.Working)
	} else if pulse.Alive || (!pulse.LastBeatAt.IsZero() && now.Sub(pulse.LastBeatAt) < 10*time.Minute) {
		fmStatus = StatusIdle
		fmBadge = "在线待命"
	} else {
		fmStatus = StatusWait
		fmBadge = "静默"
	}

	// Without Second Mates the online ratio is always 0/0; show what First Mate actually owns.
	crewSummary := fmt.Sprintf("%d/%d 二副在线", totalStats.OnlineMates, totalStats.TotalMates)
	if totalStats.TotalMates == 0 {
		crewSummary = fmt.Sprintf("直属 %d 项", len(directWorkers))
	}
	fmSummaryParts := []string{crewSummary}
	if !pulse.LastBeatAt.IsZero() {
		fmSummaryParts = append(fmSummaryParts, "心跳 "+formatAge(pulse.LastBeatAt, now)+"前")
	}
	fmFull := strings.Join(fmSummaryParts, " · ")
	if pulse.Alive && pulse.PID > 0 {
		fmFull += fmt.Sprintf(" · PID %d", pulse.PID)
	}
	if len(directWorkers) > 0 {
		fmFull += fmt.Sprintf("\n主 home 直属任务：%d 个", len(directWorkers))
	}
	fmNode := &TopoNode{
		Key:            "firstmate",
		ID:             "firstmate",
		Role:           RoleFirstMate,
		Owner:          "main",
		ParentKey:      "captain",
		Title:          "First Mate",
		Summary:        strings.Join(fmSummaryParts, " · "),
		FullDetail:     fmFull,
		Badge:          fmBadge,
		Status:         fmStatus,
		AlertLabel:     alertWord,
		HomePath:       home,
		PID:            pulse.PID,
		BeatSource:     pulse.BeatSource,
		AgentAlive:     boolAlive(pulse.Alive),
		LastActivityAt: pulse.LastBeatAt,
		Stats:          totalStats,
	}

	// Build Captain node (Level 0).
	capStatus := StatusIdle
	capBadge := "自主航行"
	capSummary := fmt.Sprintf("%d 二副 · %d 活跃 Worker · 无需介入", totalStats.TotalMates, totalStats.Working)
	if totalStats.TotalMates == 0 {
		capSummary = crewSummary + " · 无需介入"
	}
	if fastOnly {
		capStatus = StatusLoading
		capBadge = "同步中"
		capSummary = "正在采集舰队状态…"
	} else if len(allNeedYou) > 0 {
		capStatus = StatusAlert
		capBadge = fmt.Sprintf("%d %s", len(allNeedYou), alertWord)
		var labels []string
		for i, item := range allNeedYou {
			if i >= 2 {
				break
			}
			label := item.Owner + "/" + item.ID
			if item.PRNum != "" {
				label += " " + item.PRNum
			}
			labels = append(labels, label)
		}
		capSummary = alertPrefix + strings.Join(labels, "、")
		if len(allNeedYou) > 2 {
			capSummary += fmt.Sprintf(" 等 %d 项", len(allNeedYou))
		}
	} else if totalStats.Working > 0 {
		capStatus = StatusActive
		capBadge = fmt.Sprintf("%d 运行中", totalStats.Working)
		capSummary = fmt.Sprintf("%s · %d 进行中 · %d 等待", crewSummary, totalStats.Working, totalStats.Waiting)
	}
	capFull := capSummary
	if len(allNeedYou) > 0 {
		var lines []string
		for _, it := range allNeedYou {
			lines = append(lines, fmt.Sprintf("• [%s · %s] %s — %s", it.Owner, it.Badge, it.Title, it.Summary))
		}
		capFull = strings.Join(lines, "\n")
	}

	captainNode := &TopoNode{
		Key:            "captain",
		ID:             "captain",
		Role:           RoleCaptain,
		Owner:          "captain",
		Title:          "Captain",
		Summary:        capSummary,
		FullDetail:     capFull,
		Badge:          capBadge,
		Status:         capStatus,
		AlertLabel:     alertWord,
		EdgeLabel:      alertEdge,
		LastActivityAt: now,
		Stats:          totalStats,
	}

	return &FleetTopology{
		Captain:       captainNode,
		FirstMate:     fmNode,
		DirectWorkers: directWorkers,
		DirectQueued:  directQueued,
		DirectLanded:  directLanded,
		SecondMates:   secondMates,
		NeedYouItems:  allNeedYou,
		Owners:        owners,
		Errors:        errs,
		LocalHomes:    localHomes,
		HasRemote:     hasRemote,
		FastOnly:      fastOnly,
		UpdatedAt:     now,
		RegistryFP:    regFP,
		Fingerprint:   fpBuf.String(),
		Homes:         homes,
	}
}

func boolAlive(b bool) string {
	if b {
		return "alive"
	}
	return "unknown"
}

func countWorkerStat(st *NodeStats, w *TopoNode) {
	st.TotalWorkers++
	if w.Actionable {
		st.NeedYou++
		return
	}
	switch w.Status {
	case StatusActive:
		st.Working++
	case StatusWait:
		st.Waiting++
	case StatusDone:
		st.Done++
	}
}

func buildSecondMateNode(src sourceSpec, key string, smTask *rawTask, smCur *rawSecondMateCurrent, meta metaInfo, tl timelineCache, stats NodeStats, needYou []*TopoNode, workers []*TopoNode, homeErr error, fastOnly bool) *TopoNode {
	harness := meta.Harness
	model := meta.Model
	effort := meta.Effort
	agentAlive := ""
	epExists := false
	rawState := ""
	detail := ""
	var lastAct time.Time

	if smTask != nil {
		if harness == "" {
			harness = smTask.Harness
		}
		if model == "" {
			model = smTask.Model
		}
		if smTask.Endpoint != nil {
			agentAlive = smTask.Endpoint.AgentAlive
			if smTask.Endpoint.Exists != nil {
				epExists = *smTask.Endpoint.Exists
			}
		}
		if smTask.CurrentState != nil {
			rawState = smTask.CurrentState.State
			cand := compactText(smTask.CurrentState.Detail)
			if rawState != "unknown" && !isUnavailableProbeDetail(cand) {
				detail = cand
			}
		}
		if smTask.Hints != nil {
			lastAct = extractEventTime(smTask.Hints.LastEventText)
			if detail == "" && smTask.Hints.LastEventText != "" {
				_, body := parseEvent(smTask.Hints.LastEventText)
				if !isUnavailableProbeDetail(body) {
					detail = body
				}
			}
		}
	}
	if detail == "" && smCur != nil && smCur.ParentEvent != nil {
		cand := compactText(smCur.ParentEvent.Note)
		if !isUnavailableProbeDetail(cand) {
			detail = cand
		}
	}
	if detail == "" && len(tl.Events) > 0 && !isUnavailableProbeDetail(tl.Events[0].Body) {
		detail = tl.Events[0].Body
	}
	if lastAct.IsZero() {
		lastAct = tl.Newest
	}

	smAlertWord, _, _ := alertRollupLabels(needYou)

	// Also detect non-actionable blocked/failed workers under this Second Mate.
	var blockedWorkers []*TopoNode
	for _, w := range workers {
		if !w.Actionable && w.Status == StatusAlert {
			blockedWorkers = append(blockedWorkers, w)
		}
	}

	var status StatusKind
	var badge string
	switch {
	case fastOnly:
		status, badge = StatusLoading, "同步中"
	case homeErr != nil:
		status, badge = StatusOffline, "异常"
		detail = homeErr.Error()
	case agentAlive == "dead" || (smTask != nil && smTask.Endpoint != nil && smTask.Endpoint.Exists != nil && !*smTask.Endpoint.Exists):
		status, badge = StatusOffline, "离线"
	case len(needYou) > 0:
		status, badge = StatusAlert, fmt.Sprintf("%d %s", len(needYou), smAlertWord)
	case len(blockedWorkers) > 0:
		bwWord, _, _ := alertRollupLabels(blockedWorkers)
		status, badge = StatusAlert, fmt.Sprintf("%d %s", len(blockedWorkers), bwWord)
	case stats.Working > 0:
		status, badge = StatusActive, fmt.Sprintf("%d 运行中", stats.Working)
	case rawState == "working":
		status, badge = StatusActive, "协调中"
	case rawState == "blocked" || rawState == "failed":
		status, badge = StatusAlert, "已阻塞"
	case rawState == "paused" || stats.Waiting > 0:
		status, badge = StatusWait, "等待中"
	case rawState == "done" && stats.TotalWorkers == 0:
		status, badge = StatusIdle, "空闲"
	case stats.Done > 0:
		status, badge = StatusDone, fmt.Sprintf("%d 待收尾", stats.Done)
	default:
		status, badge = StatusIdle, "空闲"
	}

	if detail == "" {
		switch {
		case len(needYou) > 0:
			detail = fmt.Sprintf("%d 项%s", len(needYou), smAlertWord)
		case stats.Working > 0:
			detail = fmt.Sprintf("管理 %d 个活跃 Worker", stats.Working)
		case stats.Queued > 0:
			detail = fmt.Sprintf("无活跃任务 · %d 项待排期", stats.Queued)
		default:
			detail = "当前无活跃任务"
		}
	}

	cleanDetail := cleanHumanSummary(detail)
	if cleanDetail == "" {
		cleanDetail = detail
	}

	return &TopoNode{
		Key:            key,
		ID:             src.Owner,
		Role:           RoleSecondMate,
		Owner:          src.Owner,
		ParentKey:      "firstmate",
		Title:          src.Owner,
		Summary:        cleanDetail,
		FullDetail:     detail,
		Badge:          badge,
		Status:         status,
		AlertLabel:     smAlertWord,
		Harness:        harness,
		Term:           meta.Term,
		Model:          model,
		Effort:         effort,
		Kind:           "secondmate",
		AgentAlive:     agentAlive,
		EndpointExists: epExists,
		HomePath:       src.Home,
		Remote:         src.Remote,
		LastActivityAt: lastAct,
		Timeline:       tl.Events,
		Stats:          stats,
	}
}
