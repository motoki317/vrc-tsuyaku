// Package download installs verified catalog artifacts in the caller's data directory.
package download

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/config"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

// ErrLicenseRequired means saved settings lack acceptance for the pinned revision.
var ErrLicenseRequired = errors.New("license acceptance required")

// ErrCleanup means the installation is active but cleanup failed. The error
// names the remaining directory.
var ErrCleanup = errors.New("artifact installed but cleanup failed")

// Phase is the stage reported in a download progress snapshot.
type Phase string

const (
	// PhaseDownload reports a source download and its byte counts.
	PhaseDownload Phase = "download"
	// PhaseVerify reports verification and extraction of the source's installed files without advancing byte counts.
	PhaseVerify Phase = "verify"
	// PhaseInstalled reports that the artifact has been published.
	PhaseInstalled Phase = "installed"
)

// Progress reports downloaded source bytes across the artifact. Download and verify repeat for each source.
type Progress struct {
	ArtifactID        string
	Phase             Phase
	Downloaded, Total int64
}

// Manager serializes downloads and installation checks within one data directory.
// Reuse one Manager per directory. Do not install through separate managers concurrently.
// Creating a manager makes no network requests and creates no files.
type Manager struct {
	dataDir string
	client  *http.Client
	turn    chan struct{}
}

func New(dataDir string) (*Manager, error) {
	if dataDir == "" {
		return nil, errors.New("download data directory must not be empty")
	}
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &Manager{dataDir: dir, turn: make(chan struct{}, 1), client: &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many download redirects")
			}
			return httpsURL(req.URL)
		},
	}}, nil
}

func httpsURL(u *url.URL) error {
	if u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("download URL must use HTTPS: %s", u)
	}
	return nil
}

func (m *Manager) acquire(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case m.turn <- struct{}{}:
		return nil
	}
}

// Directory returns the artifact directory without checking files or accessing the network.
// goos validates the catalog lookup but does not affect the path. One data directory
// holds one OS's artifacts.
// For manual installation, copy each file into this directory under its catalog File.Path.
// On Linux, each catalog file marked Executable must have execute permission.
func (m *Manager) Directory(id, goos string) (string, error) {
	if _, err := catalog.Lookup(id, goos); err != nil {
		return "", err
	}
	return filepath.Join(m.dataDir, "downloads", id), nil
}

// Remove deletes only the catalog artifact's directory, without following its symlinks.
// The caller must prevent concurrent downloads or checks of this artifact.
func (m *Manager) Remove(id, goos string) error {
	if _, err := catalog.Lookup(id, goos); err != nil {
		return err
	}
	return m.remove(id)
}

func (m *Manager) remove(id string) error {
	data, err := os.OpenRoot(m.dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer data.Close()
	info, err := data.Lstat("downloads")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("downloads must be a directory, not a symlink")
	}
	root, err := data.OpenRoot("downloads")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id)
}

// Download fetches and verifies every source and selected archive member before
// replacing an installation. Before publication, failure or cancellation removes
// staging files and preserves an existing installation. Each retry starts from
// the beginning. A nil result means the artifact is installed.
// On ErrCleanup, keep the installed state, report the error, and ask the user to
// remove the leftover directory named in the error. Download still reports PhaseInstalled to a nonnil notify.
// An artifact with an AcceptanceKey requires that key in settings.yaml before
// any network request. Missing acceptance returns ErrLicenseRequired.
// The caller must invoke Download only in response to the user's download action.
// notify, if nonnil, runs synchronously and must not call this Manager's methods.
// On Windows, stop llama-server before replacing its files. Restart the app before
// replacing a resident ONNX Runtime DLL, which Engine.Close leaves loaded.
func (m *Manager) Download(ctx context.Context, id, goos string, notify func(Progress)) error {
	a, err := catalog.Lookup(id, goos)
	if err != nil {
		return err
	}
	if err = m.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-m.turn }()
	if a.AcceptanceKey != "" {
		settings, err := config.Load(m.dataDir)
		if err != nil {
			return err
		}
		if _, ok := settings.LicensesAccepted[a.AcceptanceKey]; !ok {
			return fmt.Errorf("%w: %s", ErrLicenseRequired, a.AcceptanceKey)
		}
	}
	return m.install(ctx, a, notify)
}

func (m *Manager) install(ctx context.Context, a catalog.Artifact, notify func(Progress)) (err error) {
	defer func() {
		if err != nil {
			var path *os.PathError
			var link *os.LinkError
			if !errors.Is(err, ErrCleanup) && errcode.Of(err) == errcode.Unknown && (errors.As(err, &path) || errors.As(err, &link)) {
				err = errcode.With(errcode.DiskWrite, err)
			}
			err = fmt.Errorf("install %s in %s: %w", a.ID, m.dataDir, err)
		}
	}()
	committed := false
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.MkdirAll(m.dataDir, 0o755); err != nil {
		return err
	}
	data, err := os.OpenRoot(m.dataDir)
	if err != nil {
		return err
	}
	defer data.Close()
	if err = data.MkdirAll("downloads", 0o755); err != nil {
		return err
	}
	root, err := data.OpenRoot("downloads")
	if err != nil {
		return err
	}
	defer root.Close()
	stage := ".download-" + rand.Text()
	if err = root.Mkdir(stage, 0o700); err != nil {
		return err
	}
	defer func() {
		if cleanupErr := root.RemoveAll(stage); cleanupErr != nil {
			cleanupErr = fmt.Errorf("remove staging directory %s: %w", filepath.Join(root.Name(), stage), cleanupErr)
			if committed {
				cleanupErr = errors.Join(ErrCleanup, cleanupErr)
			}
			err = errors.Join(err, cleanupErr)
		}
	}()
	work, err := root.OpenRoot(stage)
	if err != nil {
		return err
	}
	// Windows refuses to rename a directory while these handles remain open.
	err = m.prepare(ctx, work, a, notify)
	err = errors.Join(err, work.Close())
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = publish(root, filepath.Join(stage, "files"), a.ID); err != nil && !errors.Is(err, ErrCleanup) {
		return err
	}
	committed = true
	err = errors.Join(err, m.retirePrevious(a.ID))
	if notify != nil {
		var total int64
		for _, s := range a.Sources {
			total += s.Size
		}
		notify(Progress{ArtifactID: a.ID, Phase: PhaseInstalled, Downloaded: total, Total: total})
	}
	return err
}

func publish(root *os.Root, stage, id string) error {
	backup := ".previous-" + rand.Text()
	exists := false
	if _, err := root.Lstat(id); err == nil {
		exists = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if exists {
		if err := root.Rename(id, backup); err != nil {
			return fmt.Errorf("move existing %s aside: %w", id, err)
		}
	}
	if err := root.Rename(stage, id); err != nil {
		if exists {
			err = errors.Join(err, root.Rename(backup, id))
		}
		return fmt.Errorf("publish %s: %w", id, err)
	}
	if exists {
		if err := root.RemoveAll(backup); err != nil {
			return fmt.Errorf("%w: remove old files in %s: %w", ErrCleanup, filepath.Join(root.Name(), backup), err)
		}
	}
	return nil
}

// CheckInstalled verifies every required file without network access. It hashes a file only if
// the file's modification time or catalog hash differs from the last successful check. Hashing
// large models can take minutes, so cache the startup result for the UI and flow starts.
// A nil Download result already establishes the installed state without another check.
// CheckInstalled returns false for missing or corrupt files and for Linux
// executables without execute permission. After verification it also retires the previous
// Haas installation. A cleanup failure returns true and ErrCleanup.
func (m *Manager) CheckInstalled(ctx context.Context, id, goos string) (bool, error) {
	a, err := catalog.Lookup(id, goos)
	if err != nil {
		return false, err
	}
	if err = m.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-m.turn }()
	return m.check(ctx, a)
}

func (m *Manager) check(ctx context.Context, a catalog.Artifact) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	data, err := os.OpenRoot(m.dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer data.Close()
	root, err := data.OpenRoot(filepath.Join("downloads", a.ID))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	recorded, verified := loadVerified(root), make(map[string]verifiedFile)
	for _, s := range a.Sources {
		for _, f := range s.Files {
			file, err := root.Open(f.Path)
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			info, statErr := file.Stat()
			if statErr != nil {
				file.Close()
				return false, statErr
			}
			if !info.Mode().IsRegular() || info.Size() != f.Size ||
				(runtime.GOOS == "linux" && f.Executable && info.Mode().Perm()&0o111 == 0) {
				file.Close()
				return false, nil
			}
			verified[f.Path] = newVerifiedFile(f, info)
			if recorded[f.Path] != verified[f.Path] {
				err = verifyCopy(ctx, nil, file, f.Size, f.SHA256)
			}
			closeErr := file.Close()
			if errors.Is(err, errIntegrity) {
				return false, closeErr
			}
			if err != nil || closeErr != nil {
				return false, errors.Join(err, closeErr)
			}
		}
	}
	if !maps.Equal(recorded, verified) {
		saveVerified(root, verified)
	}
	return true, m.retirePrevious(a.ID)
}

// Retry on startup after a manual install or an interrupted cleanup.
func (m *Manager) retirePrevious(id string) error {
	if id != catalog.Haas {
		return nil
	}
	info, err := os.Lstat(filepath.Join(m.dataDir, "downloads", id))
	if err != nil {
		return err
	}
	// A symlink could point into the old installation.
	if !info.IsDir() {
		return nil
	}
	if err := m.remove(catalog.RetiredHaas); err != nil {
		return fmt.Errorf("%w: remove %s: %w", ErrCleanup, catalog.RetiredHaas, err)
	}
	return nil
}
