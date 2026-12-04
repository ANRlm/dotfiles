package main

import (
	"time"
)

type NodeRole int

const (
	RoleCaptain NodeRole = iota
	RoleFirstMate
	RoleSecondMate
	RoleWorker
)

func (r NodeRole) Label() string {
	switch r {
	case RoleCaptain:
		return "CAPTAIN"
	case RoleFirstMate:
		return "FIRST MATE"
	case RoleSecondMate:
		return "SECOND MATE"
	default:
		return "WORKER"
	}
}

type StatusKind int

const (
	StatusIdle StatusKind = iota
	StatusActive
	StatusWait
	StatusAlert
	StatusDone
	StatusOffline
	StatusLoading
)

type StatusEvent struct {
	Verb string
	At   time.Time
	Body string
}

type NodeStats struct {
	NeedYou      int
	Working      int
	Waiting      int
	Done         int
	Queued       int
	TotalWorkers int
	OnlineMates  int
	TotalMates   int
}

type TopoNode struct {
	Key            string
	ID             string
	Role           NodeRole
	Owner          string
	ParentKey      string
	Title          string
	Summary        string
	FullDetail     string
	Badge          string
	Status         StatusKind
	RawState       string
	StateSource    string
	Date           string
	Harness        string
	Model          string
	Effort         string
	Kind           string // ship, scout, secondmate, queued
	Repo           string
	PRNum          string
	PRURL          string
	AgentAlive     string // alive, dead, unknown, ""
	EndpointExists bool
	WorktreePath   string
	ReportPath     string
	ReportAbsPath  string
	ReportExcerpt  []string
	HomePath       string
	Scope          string
	Projects       []string
	PID            int
	BeatSource     string
	Remote         bool
	LastActivityAt time.Time
	Timeline       []StatusEvent
	BlockedBy      []string
	Actionable     bool
	IsContrib      bool
	IsQueued       bool
	IsLanded       bool
	AlertLabel     string
	EdgeLabel      string
	Stats          NodeStats
	Term           TermTarget
}

type SecondMateGroup struct {
	Mate    *TopoNode
	Workers []*TopoNode
	Queued  []*TopoNode
	Landed  []*TopoNode
	Err     string
}

type SourceError struct {
	Owner   string
	Message string
}

type sourceSpec struct {
	Owner  string
	Remote bool
	Home   string
}

type cachedHome struct {
	Source       sourceSpec
	Snap         *rawSnapshot
	MetaByID     map[string]metaInfo
	Timelines    map[string]timelineCache
	OutcomeTimes map[string]time.Time
	Err          error
	Fingerprint  string
	UpdatedAt    time.Time
}

type timelineCache struct {
	Events []StatusEvent
	Newest time.Time
}

type metaInfo struct {
	Harness string
	Model   string
	Effort  string
	Backend string
	Term    TermTarget
}

// TermTarget locates the terminal an agent runs in, as recorded by FirstMate's spawn meta.
type TermTarget struct {
	Backend string // rex, herdr, tmux
	Server  string // rex_server socket URL
	Session string // rex_session_id or herdr_session
	Target  string // rex_block_id, herdr_tab_id or tmux window target
}

type FleetTopology struct {
	Captain       *TopoNode
	FirstMate     *TopoNode
	DirectWorkers []*TopoNode
	DirectQueued  []*TopoNode
	DirectLanded  []*TopoNode
	SecondMates   []*SecondMateGroup
	NeedYouItems  []*TopoNode
	Owners        []string
	Errors        []SourceError
	LocalHomes    []string
	HasRemote     bool
	FastOnly      bool
	UpdatedAt     time.Time
	RegistryFP    string
	Fingerprint   string
	Homes         map[string]cachedHome
}

// Raw JSON contracts matching ~/firstmate/bin/fm-fleet-snapshot.sh (strictly read-only).
type rawSnapshot struct {
	FMHome  string `json:"fm_home"`
	Backlog struct {
		Present bool        `json:"present"`
		Records []rawRecord `json:"records"`
	} `json:"backlog"`
	Tasks         []rawTask `json:"tasks"`
	Contributions *struct {
		Captain []rawContribution `json:"captain"`
	} `json:"contributions"`
	SecondMateCurrent *struct {
		Records []rawSecondMateCurrent `json:"records"`
	} `json:"secondmate_current"`
}

type rawSecondMateCurrent struct {
	ID      string `json:"id"`
	Home    string `json:"home"`
	Remote  bool   `json:"remote"`
	Current *struct {
		State  string `json:"state"`
		Reason string `json:"reason"`
	} `json:"current"`
	Counts *struct {
		ActiveChildren int `json:"active_children"`
		DecisionsOpen  int `json:"decisions_open"`
		Holds          int `json:"holds"`
		Queued         int `json:"queued"`
		Landed         int `json:"landed"`
		Endpoints      int `json:"endpoints"`
	} `json:"counts"`
	ParentEvent *struct {
		Raw  string `json:"raw"`
		Note string `json:"note"`
	} `json:"parent_event"`
}

type rawRecord struct {
	ID                   string   `json:"id"`
	State                string   `json:"state"`
	Title                string   `json:"title"`
	Raw                  string   `json:"raw"`
	Kind                 string   `json:"kind"`
	Repo                 string   `json:"repo"`
	Structured           bool     `json:"structured"`
	CurrentRole          string   `json:"current_role"`
	HoldKind             string   `json:"hold_kind"`
	HoldBucket           string   `json:"hold_bucket"`
	HoldReason           string   `json:"hold_reason"`
	HoldUntil            string   `json:"hold_until"`
	HoldAgeDays          *int     `json:"hold_age_days"`
	BlockedReason        string   `json:"blocked_reason"`
	UnresolvedBlockerIDs []string `json:"unresolved_blocker_ids"`
	CaptainActionable    bool     `json:"captain_actionable"`
	PRURL                string   `json:"pr_url"`
	ReportPath           string   `json:"report_path"`
	LocalNote            string   `json:"local_note"`
	Since                string   `json:"since"`
	Completion           *struct {
		Date string `json:"date"`
		Verb string `json:"verb"`
	} `json:"completion"`
}

type rawTask struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Harness      string `json:"harness"`
	Mode         string `json:"mode"`
	Model        string `json:"model"`
	Project      string `json:"project"`
	CurrentState *struct {
		State  string `json:"state"`
		Source string `json:"source"`
		Detail string `json:"detail"`
	} `json:"current_state"`
	Endpoint *struct {
		Target     string `json:"target"`
		Exists     *bool  `json:"exists"`
		AgentAlive string `json:"agent_alive"`
		Status     string `json:"status"`
	} `json:"endpoint"`
	Hints *struct {
		PendingDecision bool   `json:"pending_decision"`
		BlockedEvent    bool   `json:"blocked_event"`
		LastEventText   string `json:"last_event_text"`
	} `json:"hints"`
	PR *struct {
		URL string `json:"url"`
	} `json:"pr"`
	Paths *struct {
		Worktree *struct {
			Path string `json:"path"`
		} `json:"worktree"`
		Report *struct {
			Path string `json:"path"`
		} `json:"report"`
	} `json:"paths"`
}

type rawContribution struct {
	Task   string `json:"task"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Reason string `json:"reason"`
}
