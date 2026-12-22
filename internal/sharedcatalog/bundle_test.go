package sharedcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestPinnedGoBundle runs offline in the producer and each consumer. A separate
// upstream comparison detects an intact but older release.
func TestPinnedGoBundle(t *testing.T) {
	root := filepath.Dir(sumsPath(t))
	packages := map[string]string{"sharedcatalog": ".", "acpwire": "../acpwire"}
	if root == ".." {
		packages["sharedcatalog"] = "model-catalog"
		packages["acpwire"] = "acpwire"
	}
	raw, err := os.ReadFile(filepath.Join(root, "go-bundle.json"))
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Schema int
		Source string
		SHA256 map[string]string
	}
	if err := json.Unmarshal(raw, &lock); err != nil || lock.Schema != 1 || lock.Source != "e3742526/control-hooks" {
		t.Fatalf("invalid control-hooks lock: %v", err)
	}
	for pkg, dir := range packages {
		base := filepath.Join(root, dir)
		entries, err := os.ReadDir(base)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if pkg == "sharedcatalog" && name == "go-bundle.json" {
				continue
			}
			if !entry.Type().IsRegular() {
				t.Fatalf("unexpected vendored entry %s/%s", pkg, name)
			}
			data, err := os.ReadFile(filepath.Join(base, name))
			if err != nil {
				t.Fatal(err)
			}
			key := pkg + "/" + name
			sum := sha256.Sum256(data)
			if hex.EncodeToString(sum[:]) != lock.SHA256[key] {
				t.Errorf("%s differs from the pinned control-hooks release", key)
			}
			delete(lock.SHA256, key)
		}
	}
	// The legacy sums file lives one directory above the canonical Go reader.
	if root == ".." {
		data, err := os.ReadFile(sumsPath(t))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != lock.SHA256["sharedcatalog/SHA256SUMS"] {
			t.Error("stale SHA256SUMS")
		}
		delete(lock.SHA256, "sharedcatalog/SHA256SUMS")
	}
	if len(lock.SHA256) != 0 {
		t.Errorf("missing bundle files: %v", lock.SHA256)
	}
}
