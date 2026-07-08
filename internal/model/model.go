package model

import "time"

type Risk string

const (
	RiskSafeAuto  Risk = "safe-auto"
	RiskReview    Risk = "review"
	RiskProtected Risk = "protected"
	RiskBlocked   Risk = "blocked"
)

type RegenerateCost string

const (
	CostLow     RegenerateCost = "low"
	CostMedium  RegenerateCost = "medium"
	CostHigh    RegenerateCost = "high"
	CostUnknown RegenerateCost = "unknown"
)

type OwnerScope string

const (
	ScopeCurrentUser OwnerScope = "current-user"
	ScopeOtherUser   OwnerScope = "other-user"
	ScopeSystem      OwnerScope = "system"
	ScopeContainer   OwnerScope = "container"
)

type ActiveState string

const (
	ActiveInactive ActiveState = "inactive"
	ActiveActive   ActiveState = "active"
	ActiveUnknown  ActiveState = "unknown"
)

type ActionType string

const (
	ActionPath    ActionType = "path"
	ActionCommand ActionType = "command"
	ActionNone    ActionType = "none"
)

type FileIdentity struct {
	Dev   uint64 `json:"dev"`
	Inode uint64 `json:"inode"`
	UID   uint32 `json:"uid"`
	GID   uint32 `json:"gid"`
	Mode  uint32 `json:"mode"`
	MTime int64  `json:"mtime"`
}

type Candidate struct {
	ID             string         `json:"id"`
	Path           string         `json:"path"`
	Module         string         `json:"module"`
	Risk           Risk           `json:"risk"`
	RegenerateCost RegenerateCost `json:"regenerate_cost"`
	OwnerScope     OwnerScope     `json:"owner_scope"`
	Owner          string         `json:"owner"`
	ActiveState    ActiveState    `json:"active_state"`
	SizeBytes      int64          `json:"size_bytes"`
	ActionType     ActionType     `json:"action_type"`
	Action         string         `json:"action"`
	Reason         string         `json:"reason"`
	Evidence       []string       `json:"evidence"`
	RuleID         string         `json:"rule_id,omitempty"`
	Confidence     float64        `json:"confidence,omitempty"`
	Identity       *FileIdentity  `json:"identity,omitempty"`
}

func (c Candidate) DefaultExecutable() bool {
	return c.Risk == RiskSafeAuto &&
		c.RegenerateCost == CostLow &&
		c.ActiveState == ActiveInactive &&
		(c.OwnerScope == ScopeCurrentUser || c.OwnerScope == ScopeSystem || c.OwnerScope == ScopeContainer)
}

type Plan struct {
	SchemaVersion int         `json:"schema_version"`
	CreatedAt     time.Time   `json:"created_at"`
	CreatedByUID  int         `json:"created_by_uid"`
	Scope         string      `json:"scope"`
	ConfigHash    string      `json:"config_hash"`
	PlanHash      string      `json:"plan_hash"`
	Candidates    []Candidate `json:"candidates"`
}

type RuleKind string

const (
	RuleProtected RuleKind = "protected"
	RuleAllow     RuleKind = "allow"
)

type RuleScope string

const (
	RuleScopeUser    RuleScope = "user"
	RuleScopeProject RuleScope = "project"
	RuleScopeSystem  RuleScope = "system"
)

type Rule struct {
	ID        string    `json:"id" toml:"id"`
	Kind      RuleKind  `json:"kind" toml:"kind"`
	Scope     RuleScope `json:"scope" toml:"scope"`
	Type      string    `json:"type" toml:"type"`
	Value     string    `json:"value" toml:"value"`
	Reason    string    `json:"reason" toml:"reason"`
	Enabled   *bool     `json:"enabled,omitempty" toml:"enabled"`
	CreatedBy string    `json:"created_by" toml:"created_by"`
	CreatedAt string    `json:"created_at" toml:"created_at"`
	Source    string    `json:"source" toml:"-"`
}
