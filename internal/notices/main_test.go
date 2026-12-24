package main

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	root := os.DirFS(dir)
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := fs.ReadFile(root, name)
		files[name] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEmbeddedLicensesMatchModules(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "modules")
	if err := generate("../../go.mod", dest); err != nil {
		t.Fatal(err)
	}
	want := readTree(t, dest)
	got := readTree(t, "../../cmd/vrc-tsuyaku/notices/modules")
	if !maps.Equal(got, want) {
		t.Errorf("embedded licenses %q do not match the modules' %q; run just notices",
			slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}

func TestModuleWithoutLicenseFails(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "NOTICE"), []byte("a notice is not a license"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := copyLicenses(source, t.TempDir()); err == nil {
		t.Fatal("accepted a module without a license")
	}
}
