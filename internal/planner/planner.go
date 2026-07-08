package planner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/swimmingliu/sieve/internal/model"
)

const (
	SchemaVersion     = 1
	defaultConfigHash = "builtin"
)

func Build(scope string, candidates []model.Candidate, configHash ...string) (model.Plan, error) {
	hash := defaultConfigHash
	if len(configHash) > 0 && configHash[0] != "" {
		hash = configHash[0]
	}

	p := model.Plan{
		SchemaVersion: SchemaVersion,
		CreatedAt:     time.Now().UTC(),
		CreatedByUID:  os.Getuid(),
		Scope:         scope,
		ConfigHash:    hash,
		Candidates:    executablePathCandidates(candidates),
	}
	p.PlanHash = hashPlan(p)
	return p, nil
}

func Save(path string, p model.Plan) error {
	p.PlanHash = hashPlan(p)
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func Load(path string, rootMode bool) (model.Plan, error) {
	if rootMode {
		if err := validateRootOwnedPlanFile(path); err != nil {
			return model.Plan{}, err
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return model.Plan{}, err
	}

	var p model.Plan
	if err := unmarshalPlan(data, &p); err != nil {
		return model.Plan{}, err
	}
	if p.SchemaVersion != SchemaVersion {
		return model.Plan{}, fmt.Errorf("unsupported schema version %d", p.SchemaVersion)
	}
	if p.PlanHash != hashPlan(p) {
		return model.Plan{}, fmt.Errorf("plan hash mismatch")
	}
	return p, nil
}

func executablePathCandidates(candidates []model.Candidate) []model.Candidate {
	out := make([]model.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.DefaultExecutable() && candidate.ActionType == model.ActionPath && actionMatchesPath(candidate) {
			out = append(out, candidate)
		}
	}
	return out
}

func actionMatchesPath(candidate model.Candidate) bool {
	return candidate.Action != "" && filepath.Clean(candidate.Action) == filepath.Clean(candidate.Path)
}

func hashPlan(p model.Plan) string {
	p.PlanHash = ""
	data, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func unmarshalPlan(data []byte, p *model.Plan) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(p); err != nil {
		return err
	}

	var extra json.RawMessage
	err := decoder.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return fmt.Errorf("invalid trailing content after plan JSON: %w", err)
	}
	return fmt.Errorf("unexpected trailing JSON value after plan JSON")
}
