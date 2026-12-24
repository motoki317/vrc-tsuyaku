package main

import (
	"io/fs"
	"net/http"
	"path"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestNoticesHTTP(t *testing.T) {
	a := testApp(t)
	w := request(a, "GET", "/notices.txt", "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("notices response: %d, %s", w.Code, w.Header().Get("Content-Type"))
	}
	checkSecurityHeaders(t, w)
	body := w.Body.String()

	headers := []string{
		"Component: Go\nVersion: " + runtime.Version() + "\nSource: https://go.dev/LICENSE\nFile: LICENSE\n",
		"Component: solid-js\nVersion: ",
		"Component: whispering-ui\nVersion: 00b7533b148d0feec959e8ddf8c7b72b6ca9c329\nSource: https://raw.githubusercontent.com/Sharrnah/whispering-ui/00b7533b148d0feec959e8ddf8c7b72b6ca9c329/LICENSE\n",
	}
	build, _ := debug.ReadBuildInfo()
	for _, module := range build.Deps {
		headers = append(headers, "Component: "+module.Path+"\nVersion: "+module.Version+"\nSource: https://pkg.go.dev/"+module.Path+"@"+module.Version+"\n")
	}
	for _, header := range headers {
		if !strings.Contains(body, header) {
			t.Errorf("response lacks %q", header)
		}
	}
	for _, dir := range []string{"notices/go", "notices/npm", "notices/other"} {
		err := fs.WalkDir(notices, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || entry.Name() == "SOURCE" {
				return err
			}
			text, err := notices.ReadFile(name)
			if err != nil {
				return err
			}
			if len(text) == 0 || !strings.Contains(body, "File: "+path.Base(name)+"\n\n"+string(text)+"\n\n") {
				t.Errorf("response lacks verbatim %s", name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if head := request(a, "HEAD", "/notices.txt", ""); head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatal("HEAD did not serve notices without a body", head.Code)
	}
	if post := request(a, "POST", "/notices.txt", ""); post.Code < http.StatusBadRequest {
		t.Fatal("notices accepted POST", post.Code)
	}
}
