package catalog

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// TestPinnedURLs asks each server for its pinned file without downloading it.
// A publisher can rewrite a repository's history, which removes a pinned commit.
//
//	VRC_TSUYAKU_TEST_URLS=1 go test ./internal/catalog -run '^TestPinnedURLs$' -count=1
func TestPinnedURLs(t *testing.T) {
	if os.Getenv("VRC_TSUYAKU_TEST_URLS") == "" {
		t.Skip("set VRC_TSUYAKU_TEST_URLS to enable network requests")
	}
	client := &http.Client{Timeout: time.Minute}
	for _, goos := range []string{"linux", "windows"} {
		list, err := List(goos)
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range list {
			for _, source := range artifact.Sources {
				t.Run(goos+"/"+artifact.ID+"/"+source.Files[0].Path, func(t *testing.T) {
					request, err := http.NewRequest(http.MethodHead, source.URL, nil)
					if err != nil {
						t.Fatal(err)
					}
					request.Header.Set("Accept-Encoding", "identity")
					response, err := client.Do(request)
					if err != nil {
						t.Fatal(err)
					}
					defer response.Body.Close()
					if response.StatusCode != http.StatusOK || response.ContentLength != source.Size {
						t.Errorf("%s: %s with %d bytes; want %d", source.URL, response.Status, response.ContentLength, source.Size)
					}
				})
			}
		}
	}
}
