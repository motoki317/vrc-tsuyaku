package download

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/errcode"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func fixture(body []byte) catalog.Artifact {
	f := catalog.File{Path: "model", Role: "model", Size: int64(len(body)), SHA256: digest(body)}
	return catalog.Artifact{ID: "fixture", Sources: []catalog.Source{{Format: "file", Size: f.Size, SHA256: f.SHA256, Files: []catalog.File{f}}}}
}
func testManager(t *testing.T, handler http.HandlerFunc) (*Manager, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.client.Transport = server.Client().Transport
	t.Cleanup(m.client.CloseIdleConnections)
	return m, server
}
func assertClean(t *testing.T, m *Manager) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(m.dataDir, "downloads"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Fatalf("temporary files remain: %s", e.Name())
		}
	}
}
func installedBytes(t *testing.T, m *Manager) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.dataDir, "downloads", "fixture", "model"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestInstallReplaceAndManualCopy(t *testing.T) {
	body := []byte("verified model")
	var hits atomic.Int32
	m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1); _, _ = w.Write(body) })
	a := fixture(body)
	a.Sources[0].URL = s.URL
	var events []Progress
	for range 2 {
		if err := m.install(context.Background(), a, func(p Progress) { events = append(events, p) }); err != nil {
			t.Fatal(err)
		}
		if ok, err := m.check(context.Background(), a); !ok || err != nil {
			t.Fatalf("installed: %v, %v", ok, err)
		}
		assertClean(t, m)
	}
	if hits.Load() != 2 {
		t.Fatal("retry did not start over")
	}
	last := events[len(events)-1]
	if last.Phase != "verify" || last.Downloaded != int64(len(body)) || last.Total != last.Downloaded {
		t.Fatalf("progress: %+v", events)
	}
	// A second manager discovers manually copied bytes without any HTTP requests.
	manual, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(manual.dataDir, "downloads", a.ID)
	if err = os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "model"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := manual.check(context.Background(), a); !ok || err != nil {
		t.Fatalf("manual copy: %v, %v", ok, err)
	}
	if err = os.Remove(filepath.Join(dir, "model")); err != nil {
		t.Fatal(err)
	}
	if ok, err := manual.check(context.Background(), a); ok || err != nil {
		t.Fatalf("missing: %v, %v", ok, err)
	}
}

func TestTransferFailuresPreserveInstalled(t *testing.T) {
	good := []byte("good")
	for _, mode := range []string{"hash", "short", "long", "status", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "hash":
					_, _ = w.Write([]byte("evil"))
				case "short":
					_, _ = w.Write([]byte("x"))
				case "long":
					w.(http.Flusher).Flush()
					_, _ = w.Write([]byte("too long"))
				case "status":
					http.Error(w, "failure", http.StatusBadGateway)
				case "cancel":
					w.(http.Flusher).Flush()
					<-r.Context().Done()
				}
			})
			a := fixture(good)
			a.Sources[0].URL = s.URL
			dir := filepath.Join(m.dataDir, "downloads", a.ID)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "model"), good, 0o644); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			// Cancel once the HTTP request has started, without relying on a sleep.
			if mode == "cancel" {
				old := m.client.Transport
				m.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					resp, err := old.RoundTrip(r)
					cancel()
					return resp, err
				})
			}
			err := m.install(ctx, a, nil)
			if err == nil {
				t.Fatal("failure accepted")
			}
			want := errcode.DownloadIntegrity
			if mode == "status" {
				want = errcode.DownloadHTTP
			}
			if mode != "cancel" && errcode.Of(err) != want {
				t.Fatalf("transfer error: %v (%s), want %s", err, errcode.Of(err), want)
			}
			if !bytes.Equal(installedBytes(t, m), good) {
				t.Fatal("old installation changed")
			}
			if mode != "status" {
				assertClean(t, m)
			}
		})
	}
}

func TestRetryContinuesAfterNetworkFailure(t *testing.T) {
	first, second := []byte("first file"), []byte("second file")
	for _, tc := range []struct {
		name string
		// resume answers the request that asks for the rest of the second file.
		resume   func(w http.ResponseWriter, r *http.Request)
		code     errcode.Code
		requests []string
	}{
		{"range", func(w http.ResponseWriter, r *http.Request) {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(second))
		}, "", []string{"/first ", "/second ", "/second bytes=6-"}},
		{"closed", nil, "", []string{"/first ", "/second ", "/first ", "/second "}},
		{"range ignored", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(second) },
			"", []string{"/first ", "/second ", "/second bytes=6-"}},
		{"wrong bytes", func(w http.ResponseWriter, r *http.Request) {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader([]byte("SECOND FILE")))
		}, errcode.DownloadIntegrity, []string{"/first ", "/second ", "/second bytes=6-", "/first ", "/second "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.URL.Path+" "+r.Header.Get("Range"))
				switch {
				case r.URL.Path == "/first":
					_, _ = w.Write(first)
				case len(requests) == 2:
					w.Header().Set("Content-Length", strconv.Itoa(len(second)))
					_, _ = w.Write(second[:6])
				case r.Header.Get("Range") != "":
					tc.resume(w, r)
				default:
					_, _ = w.Write(second)
				}
			})
			a := fixture(first)
			a.Sources = append(a.Sources, fixture(second).Sources...)
			a.Sources[1].Files[0].Path = "other"
			a.Sources[0].URL, a.Sources[1].URL = s.URL+"/first", s.URL+"/second"
			if err := m.install(t.Context(), a, nil); errcode.Of(err) != errcode.DownloadHTTP {
				t.Fatalf("a broken connection: %v", err)
			}
			var last Progress
			notify := func(p Progress) { last = p }
			if tc.name == "closed" {
				if err := m.Close(); err != nil {
					t.Fatal(err)
				}
				assertClean(t, m)
			}
			if err := m.install(t.Context(), a, notify); errcode.Of(err) != tc.code {
				t.Fatalf("retry: %v, want code %q", err, tc.code)
			}
			assertClean(t, m)
			if tc.code != "" {
				if err := m.install(t.Context(), a, notify); err != nil {
					t.Fatalf("retry after wrong bytes: %v", err)
				}
			}
			if ok, err := m.check(t.Context(), a); !ok || err != nil {
				t.Fatalf("installed: %t, %v", ok, err)
			}
			if !reflect.DeepEqual(requests, tc.requests) {
				t.Fatalf("requests %q, want %q", requests, tc.requests)
			}
			if total := int64(len(first) + len(second)); last.Downloaded != total || last.Total != total {
				t.Fatalf("progress ended at %+v, want %d bytes", last, total)
			}
		})
	}
}

type archiveItem struct {
	name string
	data []byte
	link bool
}

func archiveBytes(t *testing.T, format string, items []archiveItem) []byte {
	t.Helper()
	var b bytes.Buffer
	if format == "zip" {
		z := zip.NewWriter(&b)
		for _, item := range items {
			h := &zip.FileHeader{Name: item.name, Method: zip.Deflate}
			h.SetMode(0o644)
			if item.link {
				h.SetMode(os.ModeSymlink | 0o777)
			}
			w, err := z.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write(item.data); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		gz := gzip.NewWriter(&b)
		tr := tar.NewWriter(gz)
		for _, item := range items {
			h := &tar.Header{Name: item.name, Mode: 0o644, Size: int64(len(item.data)), Typeflag: tar.TypeReg}
			if item.link {
				h.Typeflag = tar.TypeSymlink
				h.Linkname = "outside"
				h.Size = 0
			}
			if err := tr.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if !item.link {
				if _, err := tr.Write(item.data); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tr.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

func TestArchives(t *testing.T) {
	for _, format := range []string{"zip", "tar.gz"} {
		for _, mode := range []string{"valid", "hash", "missing", "link", "duplicate", "cancel"} {
			t.Run(format+"/"+mode, func(t *testing.T) {
				body := []byte("member bytes")
				items := []archiveItem{{"nested/selected", body, false}, {"../../escape", []byte("ignored"), false}}
				switch mode {
				case "missing":
					items = items[1:]
				case "link":
					items[0].link = true
				case "duplicate":
					items = append(items, items[0])
				}
				data := archiveBytes(t, format, items)
				m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data) })
				a := fixture(body)
				a.Sources[0].Format = format
				a.Sources[0].URL = s.URL
				a.Sources[0].Size = int64(len(data))
				a.Sources[0].SHA256 = digest(data)
				a.Sources[0].Files[0].Member = "nested/selected"
				a.Sources[0].Files[0].Executable = true
				if mode == "hash" {
					a.Sources[0].Files[0].SHA256 = digest([]byte("wrong"))
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := m.install(ctx, a, func(p Progress) {
					if mode == "cancel" && p.Phase == "verify" {
						cancel()
					}
				})
				if mode == "valid" {
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(installedBytes(t, m), body) {
						t.Fatal("wrong member")
					}
					entries, err := os.ReadDir(filepath.Join(m.dataDir, "downloads", a.ID))
					if err != nil || len(entries) != 2 {
						t.Fatalf("unselected files installed: %v, %v", entries, err)
					}
				} else {
					if err == nil {
						t.Fatal("bad archive accepted")
					}
					if _, err = os.Stat(filepath.Join(m.dataDir, "downloads", a.ID)); !os.IsNotExist(err) {
						t.Fatalf("failed install published: %v", err)
					}
				}
				assertClean(t, m)
			})
		}
	}
}

func TestHTTPSRedirects(t *testing.T) {
	var insecureHits atomic.Int32
	insecure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { insecureHits.Add(1) }))
	defer insecure.Close()
	body := []byte("bytes")
	m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/data", http.StatusFound)
		case "/data":
			_, _ = w.Write(body)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			http.Redirect(w, r, insecure.URL, http.StatusFound)
		}
	})
	for _, tc := range []struct {
		url string
		ok  bool
	}{{s.URL + "/redirect", true}, {s.URL + "/downgrade", false}, {s.URL + "/loop", false}, {insecure.URL, false}} {
		a := fixture(body)
		a.Sources[0].URL = tc.url
		err := m.install(context.Background(), a, nil)
		if (err == nil) != tc.ok {
			t.Fatalf("%s: %v", tc.url, err)
		}
	}
	if insecureHits.Load() != 0 {
		t.Fatal("contacted insecure URL")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPublicAPINoImplicitNetwork(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	m, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })
	if got, err := m.Directory(catalog.Silero, "linux"); err != nil || got != filepath.Join(dir, "downloads", catalog.Silero) {
		t.Fatalf("directory: %q, %v", got, err)
	}
	if ok, err := m.CheckInstalled(context.Background(), catalog.Silero, "linux"); ok || err != nil {
		t.Fatalf("missing: %v, %v", ok, err)
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read-only check created directory")
	}
	if _, err = New(""); err == nil {
		t.Fatal("empty directory accepted")
	}
	if err = m.Download(context.Background(), "../escape", "linux", nil); err == nil {
		t.Fatal("unknown ID accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = m.Download(ctx, catalog.Silero, "linux", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	m.turn <- struct{}{}
	if err = m.Download(ctx, catalog.Silero, "linux", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("queued cancellation: %v", err)
	}
	<-m.turn
}

func TestPublishRollback(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture", "model"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = publish(root, "nonexistent-stage", "fixture"); err == nil {
		t.Fatal("rename succeeded unexpectedly")
	}
	b, err := root.ReadFile("fixture/model")
	if err != nil || string(b) != "old" {
		t.Fatalf("rollback lost old file: %q %v", b, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("backup not restored: %v %v", entries, err)
	}
}

func TestDownloadSymlinkEscape(t *testing.T) {
	body := []byte("bytes")
	m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) })
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(m.dataDir, "downloads")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	a := fixture(body)
	a.Sources[0].URL = s.URL
	if err := m.install(context.Background(), a, nil); err == nil {
		t.Fatal("followed downloads symlink outside data directory")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("wrote outside data directory: %v %v", entries, err)
	}
}

func TestCanceledHash(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := verifyCopy(ctx, nil, strings.NewReader("x"), 1, digest([]byte("x"))); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestDefaultTransportKeepsProxy(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tr := m.client.Transport.(*http.Transport)
	if tr.Proxy == nil || reflect.ValueOf(tr.Proxy).Pointer() != reflect.ValueOf(http.ProxyFromEnvironment).Pointer() {
		t.Fatal("default environment proxy policy lost")
	}
}

func TestNetworkPermissionErrorIsNotDiskError(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrPermission}
	})
	a := fixture([]byte("bytes"))
	a.Sources[0].URL = "https://example.invalid/model"
	err = m.install(context.Background(), a, nil)
	if errcode.Of(err) != errcode.DownloadHTTP {
		t.Fatalf("network error: %v", err)
	}
}

func TestHaasRetirement(t *testing.T) {
	body := []byte("verified")
	m, s := testManager(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) })
	a := fixture(body)
	a.ID = catalog.Haas
	a.Sources[0].URL = s.URL
	old := filepath.Join(m.dataDir, "downloads", catalog.RetiredHaas)
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	body[0] = 'X'
	if err := m.install(t.Context(), a, nil); err == nil {
		t.Fatal("installed corrupt replacement")
	}
	if ok, err := m.check(t.Context(), a); ok || err != nil {
		t.Fatalf("failed download: %t, %v", ok, err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal(err)
	}
	body[0] = 'v'
	if err := m.install(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old installation after download: %v", err)
	}
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	if ok, err := m.check(t.Context(), a); !ok || err != nil {
		t.Fatalf("restart: %t, %v", ok, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old installation after restart: %v", err)
	}
}
