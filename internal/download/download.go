// Package download installs verified catalog artifacts in the caller's data directory.
package download

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

// ErrCleanup means the installation is active but cleanup failed. The error
// names the remaining directory.
var ErrCleanup = errors.New("artifact installed but cleanup failed")

const (
	stagePrefix  = ".download-"
	backupPrefix = ".previous-"
)

type Phase string

const (
	PhaseDownload Phase = "download"
	// PhaseVerify does not advance the byte counts.
	PhaseVerify Phase = "verify"
)

// Progress reports downloaded source bytes across the artifact. Download and verify repeat for each source.
type Progress struct {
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
	// Only the holder of turn may use stages.
	stages map[string]*stage
}

// stage is one artifact's download directory. It outlives a network failure, so that a retry goes on from there.
type stage struct {
	dir string
	// sources counts the catalog sources whose files are verified and in place.
	sources  int
	verified map[string]verifiedFile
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
	return &Manager{dataDir: dir, turn: make(chan struct{}, 1), stages: make(map[string]*stage), client: &http.Client{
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

func (m *Manager) openForRemoval() (*os.Root, error) {
	data, err := os.OpenRoot(m.dataDir)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	info, err := data.Lstat("downloads")
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("downloads must be a directory, not a symlink")
	}
	return data.OpenRoot("downloads")
}

func (m *Manager) remove(id string) error {
	root, err := m.openForRemoval()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id)
}

// RemoveLeftovers deletes the staging and backup directories of downloads that a crash or a
// forced stop ended. The caller must ensure that no other process downloads into the data directory.
// It restores no backup: a download starts only for an artifact that is not installed, so a
// backup holds files that already failed their check.
func (m *Manager) RemoveLeftovers(ctx context.Context) error {
	if err := m.acquire(ctx); err != nil {
		return err
	}
	defer func() { <-m.turn }()
	root, err := m.openForRemoval()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	clear(m.stages)
	entries, err := fs.ReadDir(root.FS(), ".")
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, stagePrefix) || strings.HasPrefix(name, backupPrefix) {
			err = errors.Join(err, root.RemoveAll(name))
		}
	}
	return err
}

// Close removes the files that failed downloads kept for a retry. Call it after every Download returned.
func (m *Manager) Close() error {
	var err error
	for id, s := range m.stages {
		err = errors.Join(err, os.RemoveAll(filepath.Join(m.dataDir, "downloads", s.dir)))
		delete(m.stages, id)
	}
	return err
}

// Download fetches and verifies every source and selected archive member before
// replacing an installation. Before publication, a failure or cancellation preserves
// an existing installation. After a network failure, the next Download of this Manager
// goes on from the bytes that arrived, unless Close runs first. Any other failure removes the staging files.
// A nil result means the artifact is installed.
// On ErrCleanup, keep the installed state, report the error, and ask the user to
// remove the leftover directory named in the error.
// The caller must invoke Download only in response to the user's download action, and only
// after the user accepts the license of an artifact with an AcceptanceKey.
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
	s := m.stages[a.ID]
	if s == nil {
		s = &stage{dir: stagePrefix + rand.Text(), verified: make(map[string]verifiedFile)}
		if err = root.MkdirAll(filepath.Join(s.dir, "files"), 0o755); err != nil {
			return err
		}
		m.stages[a.ID] = s
	}
	defer func() {
		if errcode.Of(err) == errcode.DownloadHTTP && ctx.Err() == nil {
			return
		}
		delete(m.stages, a.ID)
		if cleanupErr := root.RemoveAll(s.dir); cleanupErr != nil {
			cleanupErr = fmt.Errorf("remove staging directory %s: %w", filepath.Join(root.Name(), s.dir), cleanupErr)
			if committed {
				cleanupErr = errors.Join(ErrCleanup, cleanupErr)
			}
			err = errors.Join(err, cleanupErr)
		}
	}()
	work, err := root.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	// Windows refuses to rename a directory while these handles remain open.
	err = m.prepare(ctx, work, s, a, notify)
	err = errors.Join(err, work.Close())
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = publish(root, filepath.Join(s.dir, "files"), a.ID); err != nil && !errors.Is(err, ErrCleanup) {
		return err
	}
	committed = true
	return errors.Join(err, m.retirePrevious(a.ID))
}

func publish(root *os.Root, stage, id string) error {
	backup := backupPrefix + rand.Text()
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
