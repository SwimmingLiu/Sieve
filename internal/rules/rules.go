package rules

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/swimmingliu/sieve/internal/model"
)

func Classify(filePath string, extra []model.Rule) model.Candidate {
	cleaned := path.Clean(toSlash(filePath))
	candidate := model.Candidate{
		Path:           cleaned,
		Risk:           model.RiskReview,
		RegenerateCost: model.CostUnknown,
		OwnerScope:     model.ScopeCurrentUser,
		ActiveState:    model.ActiveInactive,
		ActionType:     model.ActionNone,
		Confidence:     0.5,
		Evidence:       []string{"built-in:default-review"},
	}

	if isBlockedPathOrSymlink(filePath, cleaned) || isSensitive(cleaned) {
		return withClassification(candidate, model.RiskBlocked, model.CostHigh, "built-in:blocked-path")
	}

	if isProtected(cleaned) {
		candidate = withClassification(candidate, model.RiskProtected, model.CostHigh, "built-in:protected-path")
	} else if matched := firstMatchingRule(cleaned, extra, model.RuleProtected); matched != nil {
		candidate = withRuleClassification(candidate, model.RiskProtected, model.CostHigh, *matched)
	} else if isSafeAuto(cleaned) {
		candidate = withClassification(candidate, model.RiskSafeAuto, model.CostLow, "built-in:safe-auto-cache")
	} else if isReview(cleaned) {
		candidate = withClassification(candidate, model.RiskReview, model.CostMedium, "built-in:review-cache")
	}

	if candidate.Risk == model.RiskReview {
		if matched := firstMatchingRule(cleaned, extra, model.RuleAllow); matched != nil {
			candidate = withRuleClassification(candidate, model.RiskSafeAuto, model.CostLow, *matched)
		}
	}

	return candidate
}

func withClassification(candidate model.Candidate, risk model.Risk, cost model.RegenerateCost, evidence string) model.Candidate {
	candidate.Risk = risk
	candidate.RegenerateCost = cost
	candidate.Reason = evidence
	candidate.Confidence = 1
	if risk == model.RiskSafeAuto {
		candidate.ActionType = model.ActionPath
		candidate.Action = candidate.Path
	} else {
		candidate.ActionType = model.ActionNone
		candidate.Action = ""
	}
	candidate.Evidence = append(candidate.Evidence, evidence)
	return candidate
}

func withRuleClassification(candidate model.Candidate, risk model.Risk, cost model.RegenerateCost, rule model.Rule) model.Candidate {
	candidate = withClassification(candidate, risk, cost, ruleEvidence(rule))
	candidate.RuleID = rule.ID
	if rule.Reason != "" {
		candidate.Reason = rule.Reason
	}
	return candidate
}

func isBlockedPathOrSymlink(original, cleaned string) bool {
	if isBlocked(cleaned) {
		return true
	}

	info, err := os.Lstat(original)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink == 0 {
		resolved, err := filepath.EvalSymlinks(original)
		if err != nil {
			return true
		}
		resolved = path.Clean(toSlash(resolved))
		return resolved != cleaned && isUnsafeTarget(resolved)
	}

	target, err := os.Readlink(original)
	if err != nil {
		return true
	}
	target = toSlash(target)
	if !strings.HasPrefix(target, "/") {
		target = path.Join(path.Dir(cleaned), target)
	}
	if isUnsafeTarget(path.Clean(target)) {
		return true
	}

	resolved, err := filepath.EvalSymlinks(original)
	if err != nil {
		return true
	}
	return isUnsafeTarget(path.Clean(toSlash(resolved)))
}

func isUnsafeTarget(filePath string) bool {
	return isBlocked(filePath) || isProtected(filePath) || isSensitive(filePath)
}

func isBlocked(filePath string) bool {
	switch filePath {
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/private/etc", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/lib":
		return true
	}

	for _, prefix := range []string{
		"/bin/", "/boot/", "/dev/", "/etc/", "/lib/", "/lib64/", "/private/etc/", "/proc/", "/root/", "/run/", "/sbin/", "/sys/", "/usr/", "/var/lib/",
	} {
		if strings.HasPrefix(filePath, prefix) {
			return true
		}
	}
	return false
}

func isProtected(filePath string) bool {
	components := pathComponents(filePath)
	if hasAdjacentComponents(components, "wandb", "artifacts") {
		return true
	}

	protectedDirs := map[string]bool{
		"data": true, "datasets": true, "raw": true, "processed": true,
		"annotations": true, "labels": true, "weights": true, "checkpoints": true,
		"results": true, "outputs": true, "runs": true, "experiments": true,
		"benchmark": true, "baseline": true, "pretrained": true, "finetuned": true,
		"tensorboard": true, "lightning_logs": true, "slurm": true, "sbatch": true,
		"jobout": true,
	}
	for _, component := range components {
		if protectedDirs[strings.ToLower(component)] {
			return true
		}
	}

	if containsPathTree(filePath, "/.cache/huggingface") ||
		containsPathTree(filePath, "/huggingface/hub") ||
		containsPathTree(filePath, "/huggingface/datasets") ||
		containsPathTree(filePath, "/.conda/envs") ||
		containsPathTree(filePath, "/conda/envs") ||
		containsPathTree(filePath, "/miniconda3/envs") ||
		containsPathTree(filePath, "/anaconda3/envs") ||
		hasAnyComponent(components, ".venv", "venv", "virtualenv", "env") {
		return true
	}

	for _, ext := range []string{".pt", ".pth", ".ckpt", ".safetensors", ".h5", ".pb", ".onnx"} {
		if strings.HasSuffix(strings.ToLower(filePath), ext) {
			return true
		}
	}

	return false
}

func isSensitive(filePath string) bool {
	components := pathComponents(filePath)
	if hasAnyComponent(components, ".ssh", ".gnupg", ".kube", ".aws", ".azure", ".docker", "keyrings", "keychain", "secret-store", "secrets") {
		return true
	}
	if hasAdjacentComponents(components, ".config", "gh") {
		return true
	}
	for _, component := range components {
		name := strings.ToLower(component)
		if strings.Contains(name, "credential") ||
			strings.Contains(name, "keyring") ||
			strings.Contains(name, "secret") ||
			name == "id_rsa" ||
			name == "id_ed25519" ||
			name == "known_hosts" {
			return true
		}
	}
	return false
}

func isSafeAuto(filePath string) bool {
	return containsPathSegment(filePath, "/.cache/pip/http/") ||
		containsPathSegment(filePath, "/.cache/pip/http-v2/") ||
		containsPathSegment(filePath, "/.cache/pip/wheels/") ||
		containsPathSegment(filePath, "/.cache/uv/archive-v0/") ||
		containsPathSegment(filePath, "/.cache/uv/built-wheels-v3/") ||
		containsPathSegment(filePath, "/.cache/uv/sdists-v9/") ||
		containsPathSegment(filePath, "/.cache/uv/simple-v18/") ||
		containsPathSegment(filePath, "/.cache/uv/wheels-v5/")
}

func isReview(filePath string) bool {
	components := pathComponents(filePath)
	if hasAnyComponent(components, "build", "dist", "target", "node_modules", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".cache") {
		return true
	}
	return containsPathSegment(filePath, "/.next/cache/") ||
		containsPathSegment(filePath, "/.turbo/")
}

func firstMatchingRule(filePath string, rules []model.Rule, kind model.RuleKind) *model.Rule {
	for i := range rules {
		if rules[i].Kind != kind {
			continue
		}
		if rules[i].Enabled != nil && !*rules[i].Enabled {
			continue
		}
		if ruleMatches(filePath, rules[i]) {
			return &rules[i]
		}
	}
	return nil
}

func ruleMatches(filePath string, rule model.Rule) bool {
	value := toSlash(rule.Value)
	switch rule.Type {
	case "path":
		return path.Clean(value) == filePath
	case "prefix":
		prefix := strings.TrimRight(path.Clean(value), "/")
		return filePath == prefix || strings.HasPrefix(filePath, prefix+"/")
	case "glob", "":
		return globMatch(value, filePath)
	default:
		return false
	}
}

func globMatch(pattern, filePath string) bool {
	pattern = path.Clean(pattern)
	if ok, err := path.Match(pattern, filePath); err == nil && ok {
		return true
	}

	if strings.HasPrefix(pattern, "**/") {
		suffix := strings.TrimPrefix(pattern, "**/")
		if ok, err := path.Match(suffix, strings.TrimPrefix(filePath, "/")); err == nil && ok {
			return true
		}
	}

	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return filePath == prefix || strings.HasPrefix(filePath, prefix+"/")
	}

	if strings.Contains(pattern, "/**/") {
		parts := strings.SplitN(pattern, "/**/", 2)
		return strings.HasPrefix(filePath, parts[0]+"/") && strings.HasSuffix(filePath, "/"+parts[1])
	}

	return false
}

func ruleEvidence(rule model.Rule) string {
	if rule.ID != "" {
		return "rule:" + rule.ID
	}
	return "rule:" + string(rule.Kind)
}

func toSlash(filePath string) string {
	return strings.ReplaceAll(filePath, "\\", "/")
}

func containsPathSegment(filePath, segment string) bool {
	return strings.Contains(filePath, segment)
}

func containsPathTree(filePath, tree string) bool {
	filePath = strings.TrimRight(filePath, "/")
	tree = strings.TrimRight(tree, "/")
	return strings.Contains(filePath+"/", tree+"/")
}

func pathComponents(filePath string) []string {
	trimmed := strings.Trim(filePath, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func hasAnyComponent(components []string, names ...string) bool {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	for _, component := range components {
		if wanted[strings.ToLower(component)] {
			return true
		}
	}
	return false
}

func hasAdjacentComponents(components []string, first, second string) bool {
	for i := 0; i < len(components)-1; i++ {
		if strings.EqualFold(components[i], first) && strings.EqualFold(components[i+1], second) {
			return true
		}
	}
	return false
}
