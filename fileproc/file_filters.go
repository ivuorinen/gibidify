// Package fileproc handles file processing, collection, and output formatting.
package fileproc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ivuorinen/gibidify/config"
	"github.com/ivuorinen/gibidify/shared"
)

// vcsDirs are version-control metadata directories, skipped regardless of
// ignoreDirectories. Setting ignoreDirectories replaces its default list, so
// keeping ".git" there re-included .git/ (whose config holds remote URLs that
// often carry tokens) as soon as a user added one directory of their own.
var vcsDirs = map[string]bool{".git": true, ".hg": true, ".svn": true}

// sensitiveNames are exact file names that hold credentials.
var sensitiveNames = map[string]bool{".env": true, ".npmrc": true, ".netrc": true, ".pgpass": true}

// sensitiveExtensions are key and certificate-bundle extensions.
var sensitiveExtensions = map[string]bool{".pem": true, ".key": true, ".p12": true, ".pfx": true}

// sensitivePrefixes are name prefixes of SSH private keys and dotenv variants
// (.env.local, .env.production).
var sensitivePrefixes = []string{".env.", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}

// WalkOptions configures a walk.
type WalkOptions struct {
	// Exclude lists paths never returned, such as the output file. They are
	// matched by file identity, so a relative path works, and one that does not
	// exist (or is empty) excludes nothing.
	Exclude []string
	// IncludeSensitive keeps credential files (.env, *.pem, id_rsa, …) that
	// are skipped by default.
	IncludeSensitive bool
}

// FileFilter defines filtering criteria for files and directories.
type FileFilter struct {
	ignoredDirs      map[string]bool
	sizeLimit        int64
	includeSensitive bool
	// excludedFiles holds the excluded paths that exist, compared by identity:
	// a destination named through a symlinked root, a bind mount or a hard link
	// has a different path string than the walker produces for it. A path that
	// does not exist yet needs no entry, since the walk cannot meet it.
	excludedFiles []os.FileInfo
	// skipped counts files left out for size or as sensitive. The walk is
	// single-goroutine, so it needs no synchronization.
	skipped int
}

// NewFileFilter creates a new file filter with current configuration.
func NewFileFilter(opts WalkOptions) *FileFilter {
	var excludedFiles []os.FileInfo
	for _, p := range opts.Exclude {
		if info, err := os.Stat(p); err == nil {
			excludedFiles = append(excludedFiles, info)
		}
	}

	// Trimmed like validation trims them, so " .venv" matches ".venv".
	ignoredDirs := make(map[string]bool)
	for _, d := range config.IgnoredDirectories() {
		ignoredDirs[strings.TrimSpace(d)] = true
	}

	return &FileFilter{
		ignoredDirs:      ignoredDirs,
		sizeLimit:        config.FileSizeLimit(),
		includeSensitive: opts.IncludeSensitive,
		excludedFiles:    excludedFiles,
	}
}

// shouldSkipEntry reports whether the walk leaves entry out, and logs why.
//
// A file the user may expect in the output (oversized, or a likely credential
// file) is logged at Warn and counted in skipped: dropping one without a word
// left the LLM answering from absent context while the summary claimed nothing
// was skipped. Every other skip is a rule working as configured and is logged
// at Debug, so --log-level debug answers why a file is missing.
func (f *FileFilter) shouldSkipEntry(entry os.DirEntry, fullPath string, rules []ignoreRule) bool {
	reason, warn := f.skipReason(entry, fullPath, rules)
	switch {
	case reason == "":
		return false
	case warn:
		f.skipped++
		shared.GetLogger().Warnf("Skipping %s: %s", fullPath, reason)
	default:
		shared.GetLogger().Debugf("Skipping %s: %s", fullPath, reason)
	}

	return true
}

// skipReason returns why entry is left out, or "" to keep it; warn marks the
// reasons shouldSkipEntry logs at Warn.
//
// Symlinks are always skipped: following one would let a link planted in a
// scanned repository pull files from outside the tree (credentials, keys) into
// output that is pasted into an LLM. Other non-regular files (FIFOs, sockets,
// devices) are skipped because reading them can block forever.
func (f *FileFilter) skipReason(entry os.DirEntry, fullPath string, rules []ignoreRule) (reason string, warn bool) {
	switch {
	case entry.Type()&os.ModeSymlink != 0:
		return "symlink", false
	case entry.IsDir():
		return f.dirSkipReason(entry.Name(), fullPath, rules), false
	case !entry.Type().IsRegular():
		return "not a regular file", false
	case f.isExcluded(entry):
		return "excluded path", false
	default:
		return f.fileSkipReason(entry, fullPath, rules)
	}
}

// isExcluded reports whether the file is one of the excluded paths.
func (f *FileFilter) isExcluded(entry os.DirEntry) bool {
	if len(f.excludedFiles) == 0 {
		return false
	}
	info, err := entry.Info()
	if err != nil {
		return false
	}
	for _, ex := range f.excludedFiles {
		if os.SameFile(info, ex) {
			return true
		}
	}

	return false
}

// dirSkipReason returns why a directory is not descended into, or "": it is
// VCS metadata, listed in ignoreDirectories, or matched by an ignore file.
func (f *FileFilter) dirSkipReason(name, fullPath string, rules []ignoreRule) string {
	if vcsDirs[name] {
		return "version-control metadata"
	}
	if f.ignoredDirs[name] {
		return "listed in ignoreDirectories"
	}

	return ignoreReason(fullPath, true, rules)
}

// fileSkipReason returns why a regular file is left out, or "", and whether
// the reason is one logged at Warn. The Warn checks run last: their advice
// (raise fileSizeLimit, pass -include-sensitive) only holds for a file no other
// rule drops, and running them first warned about every gitignored .env.
func (f *FileFilter) fileSkipReason(entry os.DirEntry, fullPath string, rules []ignoreRule) (string, bool) {
	if ignored := ignoreReason(fullPath, false, rules); ignored != "" {
		return ignored, false
	}
	reg := DefaultRegistry()
	if reg.IsImage(fullPath) {
		return "image file type", false
	}
	if reg.IsBinary(fullPath) {
		return "binary file type", false
	}
	if info, err := entry.Info(); err == nil && info.Size() > f.sizeLimit {
		return fmt.Sprintf("size %d bytes exceeds fileSizeLimit %d", info.Size(), f.sizeLimit), true
	}
	if !f.includeSensitive && isSensitiveName(entry.Name()) {
		return "it may hold credentials (use -include-sensitive to keep it)", true
	}

	return "", false
}

// isSensitiveName reports whether a file name matches a credential-file rule.
func isSensitiveName(name string) bool {
	lower := strings.ToLower(name)
	if sensitiveNames[lower] || sensitiveExtensions[filepath.Ext(lower)] {
		return true
	}
	for _, prefix := range sensitivePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	return false
}
