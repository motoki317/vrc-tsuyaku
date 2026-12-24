package download

import (
	"encoding/json"
	"os"

	"github.com/motoki317/vrc-tsuyaku/internal/catalog"
)

const verifiedFilename = ".verified.json"

// verifiedFile identifies the bytes that passed a hash check. The size is left out because check compares it with the catalog.
type verifiedFile struct {
	SHA256           string `json:"sha256"`
	ModifiedUnixNano int64  `json:"modifiedUnixNano"`
}

func newVerifiedFile(f catalog.File, info os.FileInfo) verifiedFile {
	return verifiedFile{SHA256: f.SHA256, ModifiedUnixNano: info.ModTime().UnixNano()}
}

// loadVerified returns no entries for an unusable record, so check hashes every file.
func loadVerified(artifact *os.Root) map[string]verifiedFile {
	data, err := artifact.ReadFile(verifiedFilename)
	if err != nil {
		return nil
	}
	var files map[string]verifiedFile
	if json.Unmarshal(data, &files) != nil {
		return nil
	}
	return files
}

// saveVerified drops write errors because a lost record only costs another hash check.
func saveVerified(artifact *os.Root, files map[string]verifiedFile) {
	if data, err := json.Marshal(files); err == nil {
		_ = artifact.WriteFile(verifiedFilename, data, 0o644)
	}
}
