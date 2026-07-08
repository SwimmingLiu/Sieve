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
