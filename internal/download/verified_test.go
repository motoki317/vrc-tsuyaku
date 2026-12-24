package download

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckReusesVerifiedHash(t *testing.T) {
	body, damaged := []byte("verified model"), []byte("damaged  model")
	for _, origin := range []string{"download", "manual copy"} {
		for _, tc := range []struct {
			name   string
			change func(t *testing.T, dir string)
			sha256 string
			want   bool
		}{
			{name: "trusted without reading content", want: true},
			{name: "new modification time", change: func(t *testing.T, dir string) {
				later := time.Now().Add(time.Hour)
				if err := os.Chtimes(filepath.Join(dir, "model"), later, later); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "new size", change: func(t *testing.T, dir string) {
				model := filepath.Join(dir, "model")
				info, err := os.Stat(model)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Truncate(model, info.Size()-1); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(model, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "new catalog hash", sha256: digest([]byte("another model.."))},
			{name: "missing record", change: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, verifiedFilename)); err != nil {
					t.Fatal(err)
				}
			}},
			{name: "malformed record", change: func(t *testing.T, dir string) {
				if err := os.Truncate(filepath.Join(dir, verifiedFilename), 10); err != nil {
					t.Fatal(err)
				}
			}},
		} {
			t.Run(origin+"/"+tc.name, func(t *testing.T) {
				m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) })
				a := fixture(body)
				a.Sources[0].URL = s.URL
				dir := filepath.Join(m.dataDir, "downloads", a.ID)
				model := filepath.Join(dir, "model")
				if origin == "download" {
					if err := m.install(t.Context(), a, nil); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(model, body, 0o644); err != nil {
						t.Fatal(err)
					}
					if ok, err := m.check(t.Context(), a); !ok || err != nil {
						t.Fatalf("first check: %v, %v", ok, err)
					}
				}
				// Damage that keeps the size and modification time shows whether a check reads the content.
				info, err := os.Stat(model)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(model, damaged, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(model, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
				if tc.change != nil {
					tc.change(t, dir)
				}
				if tc.sha256 != "" {
					a.Sources[0].Files[0].SHA256 = tc.sha256
				}
				for range 2 {
					if ok, err := m.check(t.Context(), a); ok != tc.want || err != nil {
						t.Fatalf("installed %v, want %v: %v", ok, tc.want, err)
					}
				}
			})
		}
	}
}

func TestCheckWithoutWritableRecord(t *testing.T) {
	body := []byte("verified model")
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := fixture(body)
	dir := filepath.Join(m.dataDir, "downloads", a.ID)
	// A directory in the record's place refuses reads and writes on every OS, also for root.
	if err := os.MkdirAll(filepath.Join(dir, verifiedFilename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "model"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := m.check(t.Context(), a); !ok || err != nil {
		t.Fatalf("installed %v: %v", ok, err)
	}
}
