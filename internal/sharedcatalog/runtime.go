package sharedcatalog

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var runtimeID = regexp.MustCompile("^[a-z][a-z0-9.-]{1,95}$")

// availableModels appends user-local IDs for discovery only. Load and MustLoad
// always describe the original pinned bundle. No runtime adapter code is read.
func availableModels() []Model {
	base := MustLoad().Models
	path, configured := os.LookupEnv("CONTROL_HOOKS_MODEL_FILE")
	if !configured {
		home, err := os.UserHomeDir()
		if err != nil {
			return base
		}
		path = filepath.Join(home, ".control-hooks", "models-v1.json")
	}
	if !filepath.IsAbs(path) {
		return base
	}
	const maxBytes = 262144
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return base
	}
	file, err := os.Open(path)
	if err != nil {
		return base
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return base
	}
	var list struct {
		Schema int
		Models []struct {
			ID, Adapter     string
			Context, Window int
			Output          *int
		}
	}
	if json.Unmarshal(data, &list) != nil || list.Schema != 1 || len(list.Models) > 1024 {
		return base
	}
	prefixes := map[string]string{"claude": "claude-", "codex": "gpt-", "grok": "grok-", "agy": "gemini-"}
	seen := map[string]bool{}
	existing := map[string]bool{}
	for _, m := range base {
		existing[m.ID] = true
	}
	result := base[:len(base):len(base)]
	for _, row := range list.Models {
		prefix, ok := prefixes[row.Adapter]
		if !ok || !runtimeID.MatchString(row.ID) || !strings.HasPrefix(row.ID, prefix) ||
			seen[row.ID] || row.Window < 1 || row.Window > row.Context || row.Context > 100000000 ||
			(row.Output != nil && (*row.Output < 1 || *row.Output > row.Context)) {
			return base
		}
		seen[row.ID] = true
		if existing[row.ID] {
			continue
		}
		model := Model{ID: row.ID, Adapters: []string{row.Adapter}, Maintained: true, ContextWindow: row.Context}
		if row.Output != nil {
			model.MaxOutput = *row.Output
		}
		switch row.Adapter {
		case "claude":
			model.Family = "anthropic"
			if i := strings.LastIndex(row.ID, "-"); i > len("claude-") {
				model.CanonicalID = row.ID[:i] + "." + row.ID[i+1:]
			}
		case "codex":
			model.Family = "openai"
		case "grok":
			model.Family = "xai"
		case "agy":
			model.Family = "google"
			if i := strings.LastIndex(row.ID, "-"); i > len("gemini-") {
				model.Series, model.EffortTier = row.ID[:i], row.ID[i+1:]
			}
		}
		result = append(result, model)
	}
	return result
}
