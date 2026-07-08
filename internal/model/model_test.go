package model

import "testing"

func TestRiskAllowsDefaultExecution(t *testing.T) {
	c := Candidate{
		Risk:           RiskSafeAuto,
		RegenerateCost: CostLow,
		ActiveState:    ActiveInactive,
		OwnerScope:     ScopeCurrentUser,
	}
	if !c.DefaultExecutable() {
		t.Fatalf("safe current-user inactive candidate should be executable after confirmation/apply")
	}
	c.ActiveState = ActiveUnknown
	if c.DefaultExecutable() {
		t.Fatalf("unknown active state must fail closed")
	}
}

func TestProtectedAndBlockedNeverDefaultExecutable(t *testing.T) {
	for _, risk := range []Risk{RiskReview, RiskProtected, RiskBlocked} {
		c := Candidate{Risk: risk, RegenerateCost: CostLow, ActiveState: ActiveInactive, OwnerScope: ScopeCurrentUser}
		if c.DefaultExecutable() {
			t.Fatalf("%s must not be default executable", risk)
		}
	}
}

func TestDefaultExecutableFailsClosedForUnsafeBranches(t *testing.T) {
	tests := []struct {
		name      string
		candidate Candidate
	}{
		{
			name:      "other user scope",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostLow, ActiveState: ActiveInactive, OwnerScope: ScopeOtherUser},
		},
		{
			name:      "system scope without explicit authorization",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostLow, ActiveState: ActiveInactive, OwnerScope: ScopeSystem},
		},
		{
			name:      "container scope without explicit authorization",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostLow, ActiveState: ActiveInactive, OwnerScope: ScopeContainer},
		},
		{
			name:      "active state",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostLow, ActiveState: ActiveActive, OwnerScope: ScopeCurrentUser},
		},
		{
			name:      "medium regenerate cost",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostMedium, ActiveState: ActiveInactive, OwnerScope: ScopeCurrentUser},
		},
		{
			name:      "high regenerate cost",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostHigh, ActiveState: ActiveInactive, OwnerScope: ScopeCurrentUser},
		},
		{
			name:      "unknown regenerate cost",
			candidate: Candidate{Risk: RiskSafeAuto, RegenerateCost: CostUnknown, ActiveState: ActiveInactive, OwnerScope: ScopeCurrentUser},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.candidate.DefaultExecutable() {
				t.Fatalf("%s must not be default executable", tt.name)
			}
		})
	}
}
