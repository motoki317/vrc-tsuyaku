// Command notices copies the license texts of the modules in go.mod for
// embedding in the app.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func main() {
	if err := generate("go.mod", "cmd/vrc-tsuyaku/notices/modules"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// generate replaces dest with one directory per module path. The app adds the
// version from its build information.
func generate(modPath, dest string) error {
	data, err := os.ReadFile(modPath)
	if err != nil {
		return err
	}
	mods, err := modfile.Parse(modPath, data, nil)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	for _, req := range mods.Require {
		dir, err := moduleDirectory(req.Mod)
		if err != nil {
			return err
		}
		if err := copyLicenses(dir, filepath.Join(dest, filepath.FromSlash(req.Mod.Path))); err != nil {
			return fmt.Errorf("%s: %w", req.Mod, err)
		}
	}
	return nil
}

func moduleDirectory(mod module.Version) (string, error) {
	cmd := exec.Command("go", "mod", "download", "-json", mod.String())
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("download %s: %w\n%s", mod, err, data)
	}
	var downloaded struct{ Dir string }
	if err := json.Unmarshal(data, &downloaded); err != nil {
		return "", err
	}
	if downloaded.Dir == "" {
		return "", fmt.Errorf("no module cache directory for %s", mod)
	}
	return downloaded.Dir, nil
}

func copyLicenses(source, dest string) error {
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	licensed := false
	for _, entry := range entries {
		base := strings.ToUpper(entry.Name())
		if i := strings.IndexAny(base, ".-_"); i >= 0 {
			base = base[:i]
		}
		if entry.IsDir() || (base != "LICENSE" && base != "LICENCE" && base != "NOTICE") {
			continue
		}
		text, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dest, entry.Name()), text, 0644); err != nil {
			return err
		}
		licensed = licensed || (base != "NOTICE" && len(text) > 0)
	}
	if !licensed {
		return fmt.Errorf("no license text in %s", source)
	}
	return nil
}
