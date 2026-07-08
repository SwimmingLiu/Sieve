package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/swimmingliu/sieve/internal/model"
)

type Summary struct {
	TotalBytes  int64            `json:"total_bytes"`
	Count       int              `json:"count"`
	BytesByRisk map[string]int64 `json:"bytes_by_risk"`
	CountByRisk map[string]int   `json:"count_by_risk"`
}

type Document struct {
	Summary    Summary           `json:"summary"`
	Candidates []model.Candidate `json:"candidates"`
}

func JSON(candidates []model.Candidate) ([]byte, error) {
	return json.MarshalIndent(New(candidates), "", "  ")
}

func Markdown(candidates []model.Candidate) string {
	doc := New(candidates)

	var b strings.Builder
	b.WriteString("# Sieve Report\n\n")
	b.WriteString("## Risk Summary\n\n")
	b.WriteString("| Risk | Bytes |\n|---|---:|\n")
	for _, risk := range sortedRisks(doc.Summary.BytesByRisk) {
		fmt.Fprintf(&b, "| %s | %d |\n", escapeCell(risk), doc.Summary.BytesByRisk[risk])
	}
	fmt.Fprintf(&b, "| Total bytes | %d |\n\n", doc.Summary.TotalBytes)

	b.WriteString("## Candidates\n\n")
	b.WriteString("| Risk | Size | Module | Path | Reason |\n|---|---:|---|---|---|\n")
	for _, candidate := range candidates {
		fmt.Fprintf(
			&b,
			"| %s | %d | %s | `%s` | %s |\n",
			escapeCell(string(candidate.Risk)),
			candidate.SizeBytes,
			escapeCell(candidate.Module),
			escapePath(candidate.Path),
			escapeCell(candidate.Reason),
		)
	}
	return b.String()
}

func New(candidates []model.Candidate) Document {
	bytesByRisk := make(map[string]int64)
	countByRisk := make(map[string]int)
	var total int64
	for _, candidate := range candidates {
		total += candidate.SizeBytes
		bytesByRisk[string(candidate.Risk)] += candidate.SizeBytes
		countByRisk[string(candidate.Risk)]++
	}
	return Document{
		Summary: Summary{
			TotalBytes:  total,
			Count:       len(candidates),
			BytesByRisk: bytesByRisk,
			CountByRisk: countByRisk,
		},
		Candidates: candidates,
	}
}

func sortedRisks(byRisk map[string]int64) []string {
	order := []string{
		string(model.RiskSafeAuto),
		string(model.RiskReview),
		string(model.RiskProtected),
		string(model.RiskBlocked),
	}
	seen := make(map[string]bool, len(byRisk))
	var risks []string
	for _, risk := range order {
		if _, ok := byRisk[risk]; ok {
			risks = append(risks, risk)
			seen[risk] = true
		}
	}
	var extra []string
	for risk := range byRisk {
		if !seen[risk] {
			extra = append(extra, risk)
		}
	}
	sort.Strings(extra)
	risks = append(risks, extra...)
	return risks
}

func escapePath(path string) string {
	return escapeCell(strings.ReplaceAll(path, "`", "'"))
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}
