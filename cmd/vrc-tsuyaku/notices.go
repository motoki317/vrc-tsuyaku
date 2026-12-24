package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/motoki317/vrc-tsuyaku/web"
)

// notices holds license texts: go/ for the Go standard library, modules/ and
// npm/ for the packages that the executable contains, by package path, and
// other/ for adapted code, by name@version with its SOURCE.
//
//go:embed notices
var notices embed.FS

type notice struct {
	component, version, source string
	dir                        string
}

func noticesDocument() (string, error) {
	list, err := listNotices()
	if err != nil {
		return "", err
	}
	var document strings.Builder
	for _, n := range list {
		files, err := notices.ReadDir(n.dir)
		if err != nil {
			return "", err
		}
		for _, file := range files {
			// Module paths can nest, such as example.com/a and example.com/a/b.
			if file.IsDir() || file.Name() == "SOURCE" {
				continue
			}
			text, err := notices.ReadFile(path.Join(n.dir, file.Name()))
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&document, "Component: %s\nVersion: %s\nSource: %s\nFile: %s\n\n%s\n\n", n.component, n.version, n.source, file.Name(), text)
		}
	}
	return document.String(), nil
}

func listNotices() ([]notice, error) {
	list := []notice{{"Go", runtime.Version(), "https://go.dev/LICENSE", "notices/go"}}

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, errors.New("the executable has no build information")
	}
	for _, module := range build.Deps {
		list = append(list, notice{module.Path, module.Version, "https://pkg.go.dev/" + module.Path + "@" + module.Version, "notices/modules/" + module.Path})
	}

	data, err := fs.ReadFile(web.Files, "licenses.json")
	if err != nil {
		return nil, err
	}
	var packages []struct{ Name, Version string }
	if err := json.Unmarshal(data, &packages); err != nil {
		return nil, err
	}
	for _, pkg := range packages {
		list = append(list, notice{pkg.Name, pkg.Version, "https://www.npmjs.com/package/" + pkg.Name + "/v/" + pkg.Version, "notices/npm/" + pkg.Name})
	}

	adapted, err := notices.ReadDir("notices/other")
	if err != nil {
		return nil, err
	}
	for _, entry := range adapted {
		dir := "notices/other/" + entry.Name()
		source, err := notices.ReadFile(dir + "/SOURCE")
		if err != nil {
			return nil, err
		}
		name, version, _ := strings.Cut(entry.Name(), "@")
		list = append(list, notice{name, version, strings.TrimSpace(string(source)), dir})
	}
	return list, nil
}

func serveNotices(w http.ResponseWriter, r *http.Request) {
	document, err := noticesDocument()
	if err != nil {
		http.Error(w, "cannot read third-party notices", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.ServeContent(w, r, "notices.txt", time.Time{}, strings.NewReader(document))
}
