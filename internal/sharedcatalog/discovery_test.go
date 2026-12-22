package sharedcatalog

import (
	"slices"
	"testing"
)

func TestOrderedDiscovery(t *testing.T) {
	rows := ParseAgyModelList([]byte("Fetching...\n a \tAlpha\nb\tBeta\na\tduplicate\n"))
	if got := UniqueModels(rows, " b ", "", " c "); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("choices %q", got)
	}
	for _, header := range []string{"", "Default model: b\n"} {
		models, def := ParseGrokModelList([]byte(header + "Available models:\n* a (default)\n- b\n- a\n"))
		// The Go hosts historically use only the header to override configured defaults.
		if !slices.Equal(models, []string{"a", "b"}) || (header == "" && def != "") || (header != "" && def != "b") {
			t.Fatalf("models %q default %q", models, def)
		}
	}
}

func TestMaintainedPairs(t *testing.T) {
	if _, ok := LookupModel("claude-opus-5-5"); !ok {
		t.Fatal("missing model fixture")
	}
	if !slices.Contains(MaintainedModelsFor("claude"), "claude-opus-5-5") || slices.Contains(MaintainedModelsFor("codex"), "claude-opus-5-5") {
		t.Fatal("model assigned to the wrong adapter")
	}
}
