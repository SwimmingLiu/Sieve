package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/swimmingliu/sieve/internal/model"
)

func TestMarkdownIncludesRiskSummaryAndTotalBytes(t *testing.T) {
	out := Markdown([]model.Candidate{
		candidate("/home/alice/.cache/pip", model.RiskSafeAuto, 1024),
		candidate("/home/alice/project/build", model.RiskReview, 2048),
		candidate("/home/alice/project/checkpoints", model.RiskProtected, 4096),
	})

	for _, want := range []string{"Risk Summary", "safe-auto", "review", "protected", "Total bytes", "7168"} {
		if !strings.Contains(out, want) {
			t.Fatalf("markdown missing %q:\n%s", want, out)
		}
	}
}

func TestMarkdownEscapesTablePathBreakers(t *testing.T) {
	out := Markdown([]model.Candidate{
		candidate("/home/alice/project/a|b\nc", model.RiskReview, 1),
	})

	if strings.Contains(out, "a|b") || strings.Contains(out, "\nc`") {
		t.Fatalf("markdown path was not safely displayed:\n%s", out)
	}
	if !strings.Contains(out, `a\|b c`) {
		t.Fatalf("markdown should escape pipes and collapse newlines:\n%s", out)
	}
}

func TestJSONIsParseableAndIncludesSummary(t *testing.T) {
	data, err := JSON([]model.Candidate{
		candidate("/home/alice/.cache/pip", model.RiskSafeAuto, 1024),
		candidate("/home/alice/project/build", model.RiskReview, 2048),
	})
	if err != nil {
		t.Fatal(err)
	}

	var doc struct {
		Summary struct {
			TotalBytes  int64            `json:"total_bytes"`
			BytesByRisk map[string]int64 `json:"bytes_by_risk"`
			CountByRisk map[string]int   `json:"count_by_risk"`
			Count       int              `json:"count"`
		} `json:"summary"`
		Candidates []model.Candidate `json:"candidates"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("JSON output must be parseable: %v\n%s", err, data)
	}
	if doc.Summary.TotalBytes != 3072 || doc.Summary.BytesByRisk[string(model.RiskSafeAuto)] != 1024 || doc.Summary.Count != 2 {
		t.Fatalf("unexpected summary: %#v", doc.Summary)
	}
	if doc.Summary.CountByRisk[string(model.RiskSafeAuto)] != 1 || doc.Summary.CountByRisk[string(model.RiskReview)] != 1 {
		t.Fatalf("unexpected summary: %#v", doc.Summary)
	}
	if len(doc.Candidates) != 2 || doc.Candidates[0].Path == "" || doc.Candidates[0].Risk == "" {
		t.Fatalf("missing candidate fields: %#v", doc.Candidates)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	summary := raw["summary"].(map[string]any)
	if _, ok := summary["by_risk"]; ok {
		t.Fatalf("summary must not include ambiguous by_risk key: %s", data)
	}
}

func candidate(path string, risk model.Risk, size int64) model.Candidate {
	return model.Candidate{
		ID:             "id-" + string(risk),
		Path:           path,
		Module:         "python",
		Risk:           risk,
		RegenerateCost: model.CostLow,
		OwnerScope:     model.ScopeCurrentUser,
		Owner:          "alice",
		ActiveState:    model.ActiveInactive,
		SizeBytes:      size,
		ActionType:     model.ActionPath,
		Action:         path,
		Reason:         "test cache",
		Evidence:       []string{"test"},
	}
}
