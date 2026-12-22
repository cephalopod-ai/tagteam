package sharedcatalog

import "strings"

// UniqueModels trims, discards blanks and preserves first occurrence order.
func UniqueModels(models []string, extras ...string) []string {
	result := make([]string, 0, len(models)+len(extras))
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		result = append(result, value)
	}
	for _, model := range models {
		add(model)
	}
	for _, model := range extras {
		add(model)
	}
	return result
}

// ParseAgyModelList reads `<model-id>\t<description>` lines, the shape
// `agy models` prints. Lines without a tab carry no model ID and are skipped.
func ParseAgyModelList(raw []byte) []string {
	var models []string
	for _, line := range strings.Split(string(raw), "\n") {
		model, _, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok {
			models = append(models, strings.TrimSpace(model))
		}
	}
	return UniqueModels(models)
}

// ParseGrokModelList reads `grok models` output: a bulleted list plus an
// optional "Default model:" line.
func ParseGrokModelList(raw []byte) ([]string, string) {
	var models []string
	defaultModel := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if value, ok := strings.CutPrefix(line, "Default model:"); ok {
			defaultModel = strings.TrimSpace(value)
			continue
		}
		if !strings.HasPrefix(line, "* ") && !strings.HasPrefix(line, "- ") {
			continue
		}
		model := strings.TrimSpace(line[2:])
		model = strings.TrimSpace(strings.TrimSuffix(model, "(default)"))
		models = append(models, model)
	}
	return UniqueModels(models), defaultModel
}
