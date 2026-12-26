package sharedcatalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeModelReload(t *testing.T) {
	file := filepath.Join(t.TempDir(), "models.json")
	t.Setenv("CONTROL_HOOKS_MODEL_FILE", file)
	before := len(MaintainedModelsFor("claude"))
	write := func(s string) {
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	row := `{"schema":1,"models":[{"adapter":"claude","id":"claude-test-9-1","context":800,"window":400,"output":80}]}`
	write(row)
	if m, ok := LookupModel("claude-test-9-1"); !ok || m.CanonicalModelID() != "claude-test-9.1" || m.MaxOutput != 80 {
		t.Fatal(m)
	}
	if len(MaintainedModelsFor("claude")) != before+1 {
		t.Fatal("missing model")
	}
	write(strings.ReplaceAll(row, "9-1", "9-2"))
	if _, ok := LookupModel("claude-test-9-1"); ok {
		t.Fatal("cached stale model")
	}
	if !strings.Contains(strings.Join(MaintainedTargets(":"), ","), "claude:claude-test-9-2") {
		t.Fatal("missing target")
	}
	for _, bad := range []string{"{", strings.ReplaceAll(row, "800", "0"), strings.ReplaceAll(row, "test", "foo bar"), strings.ReplaceAll(row, "schema\":1", "schema\":2")} {
		write(bad)
		if len(MaintainedModelsFor("claude")) != before {
			t.Fatal("did not fall back")
		}
	}
}
