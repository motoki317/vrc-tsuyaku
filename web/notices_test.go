package web

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func TestBundledNotices(t *testing.T) {
	data, err := fs.ReadFile(Files, "licenses.json")
	if err != nil {
		t.Fatal(err)
	}
	var packages []struct{ Name, Text string }
	if err := json.Unmarshal(data, &packages); err != nil {
		t.Fatal(err)
	}
	want := make(map[string]bool)
	npm := os.DirFS("../cmd/vrc-tsuyaku/notices/npm")
	for _, pkg := range packages {
		want[pkg.Name] = true
		text, err := fs.ReadFile(npm, pkg.Name+"/LICENSE")
		if err != nil || len(text) == 0 {
			t.Errorf("bundled package %s has no license in notices/npm: %v", pkg.Name, err)
		} else if pkg.Text != "" && strings.TrimSpace(pkg.Text) != strings.TrimSpace(string(text)) {
			t.Errorf("license of %s differs from the one in its package", pkg.Name)
		}
	}
	err = fs.WalkDir(npm, ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && !want[path.Dir(name)] {
			t.Errorf("notices/npm/%s has no bundled package", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
