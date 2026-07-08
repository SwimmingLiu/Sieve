package planner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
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
		if err := validatePlanFile(path); err != nil {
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
		if candidate.DefaultExecutable() && candidate.ActionType == model.ActionPath {
			out = append(out, candidate)
		}
	}
	return out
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
	return decoder.Decode(p)
}

func validatePlanFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("plan must not be symlink: %s", path)
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("plan is group/world writable: %s", path)
	}
	return nil
}
