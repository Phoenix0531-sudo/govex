package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/govex-go/govex/internal/modfile"
)

func TestPruneGoxIgnored(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		".goxignore":            "# comment\nwebsite/\ndocs/\n*.local.md\n!docs/keep.md\n_mod.gox\ngo.mod\n",
		"_mod.gox":              "pkg {\n  name = \"demo\"\n  entry -> \"./entry.gox\"\n}\n",
		"go.mod":                "module demo\n\ngo 1.22\n",
		"entry.gox":             "mod demo\n",
		"website/index.html":    "<html/>",
		"docs/readme.md":        "drop me",
		"docs/keep.md":          "keep me",
		"notes.local.md":        "drop me",
		"components/Button.gox": "mod ui\n",
	}
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := pruneGoxIgnored(dir); err != nil {
		t.Fatalf("pruneGoxIgnored failed: %v", err)
	}

	mustExist := []string{"_mod.gox", "go.mod", ".goxignore", "entry.gox", "docs/keep.md", "components/Button.gox"}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %s to remain, got err: %v", rel, err)
		}
	}
	mustRemove := []string{"website", "docs/readme.md", "notes.local.md"}
	for _, rel := range mustRemove {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed, got err: %v", rel, err)
		}
	}
}

func TestComparePkgVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.1", "v0.1.2", -1},
		{"v0.10.0", "v0.2.9", 1},
		{"v1.2.0", "v1.2.0", 0},
		{"v1.2", "v1.2.0", 0},
		{"v0.1.1", "bcc0b4f9d498", 0},
		{"abc123", "abc123", 0},
	}
	for _, tc := range cases {
		if got := comparePkgVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("comparePkgVersion(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestRewriteSiblingPackageRefs(t *testing.T) {
	absDir := t.TempDir()
	oldDir := "govex-icons-42418f3c@v0.1.1"
	newDir := "govex-icons-42418f3c@v0.2.0"
	vexDir := filepath.Join(absDir, ".gox", "pkg", "vexui-11111111@v0.4.0")
	if err := os.MkdirAll(vexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	modPath := filepath.Join(vexDir, "_mod.gox")
	orig := "pkg {\n  name -> \"vexui\"\n  entry -> \"./entry.gox\"\n}\n\nmap {\n  icons -> \"../" + oldDir + "/\"\n}\n"
	if err := os.WriteFile(modPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := rewriteSiblingPackageRefs(absDir, oldDir, newDir); err != nil {
		t.Fatalf("rewriteSiblingPackageRefs failed: %v", err)
	}
	got, err := os.ReadFile(modPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "../"+newDir+"/") || strings.Contains(string(got), oldDir) {
		t.Fatalf("unexpected rewritten _mod.gox:\n%s", got)
	}

	lf := &modfile.LockFile{
		Packages: map[string]modfile.LockedPackage{
			"icons": {Source: "https://github.com/govex-go/govex-icons", Version: "v0.1.1", Path: ".gox/pkg/" + oldDir},
		},
	}
	if alias, lp, ok := findLockedBySource(lf, "https://github.com/govex-go/govex-icons", ""); !ok || alias != "icons" || lp.Version != "v0.1.1" {
		t.Fatalf("findLockedBySource failed: alias=%q lp=%+v ok=%v", alias, lp, ok)
	}
}
