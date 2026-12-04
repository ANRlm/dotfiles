package main

import "strings"

// nodeMatches reports whether every whitespace-separated term of query appears in the node's searchable text.
func nodeMatches(n *TopoNode, terms []string) bool {
	if n == nil {
		return false
	}
	hay := strings.ToLower(strings.Join([]string{
		n.ID, n.Title, n.Summary, n.Repo, n.Badge, n.Harness, n.Owner, n.PRNum, n.Kind,
	}, " "))
	for _, t := range terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

func filterNodes(nodes []*TopoNode, terms []string) []*TopoNode {
	var out []*TopoNode
	for _, n := range nodes {
		if nodeMatches(n, terms) {
			out = append(out, n)
		}
	}
	return out
}

// filterTopology returns a shallow copy of topo keeping only tasks that match query.
// Second Mate lanes survive when the mate itself matches or still has matching tasks.
// Captain, First Mate, caches and errors are shared with the original.
func filterTopology(topo *FleetTopology, query string) *FleetTopology {
	terms := strings.Fields(strings.ToLower(query))
	if topo == nil || len(terms) == 0 {
		return topo
	}
	out := *topo
	out.DirectWorkers = filterNodes(topo.DirectWorkers, terms)
	out.DirectQueued = filterNodes(topo.DirectQueued, terms)
	out.DirectLanded = filterNodes(topo.DirectLanded, terms)
	out.NeedYouItems = filterNodes(topo.NeedYouItems, terms)
	out.SecondMates = nil
	for _, g := range topo.SecondMates {
		fg := *g
		if !nodeMatches(g.Mate, terms) {
			fg.Workers = filterNodes(g.Workers, terms)
			fg.Queued = filterNodes(g.Queued, terms)
			fg.Landed = filterNodes(g.Landed, terms)
			if len(fg.Workers)+len(fg.Queued)+len(fg.Landed) == 0 {
				continue
			}
		}
		out.SecondMates = append(out.SecondMates, &fg)
	}
	return &out
}

// matchCount counts the tasks (active, queued, landed) visible after filtering.
func matchCount(t *FleetTopology) int {
	if t == nil {
		return 0
	}
	n := len(t.DirectWorkers) + len(t.DirectQueued) + len(t.DirectLanded)
	for _, g := range t.SecondMates {
		n += len(g.Workers) + len(g.Queued) + len(g.Landed)
	}
	return n
}
