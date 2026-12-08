// Package fileproc provides functions for file processing.
package fileproc

import (
	"os"
	"path/filepath"

	"github.com/ivuorinen/gibidify/shared"
)

// CollectFiles returns the files under root that survive .gitignore and .ignore
// rules, ignoreDirectories, the binary/image filter, the size limit and the
// credential rules, and how many files it left out for size or as credential
// files (each also logged at Warn). opts.Exclude lists paths never returned,
// such as the output file: when the destination lies inside the source tree,
// the previous run's output would otherwise be ingested as input.
func CollectFiles(root string, opts WalkOptions) ([]string, int, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, 0, shared.WrapError(
			err,
			shared.ErrorTypeFileSystem,
			shared.CodeFSPathResolution,
			"failed to resolve root path",
		).WithFilePath(root)
	}

	f := NewFileFilter(opts)
	files, err := f.walkDir(absRoot, nil)

	return files, f.skipped, err
}

// walkDir recursively walks the directory tree starting at currentDir.
// It loads any .gitignore and .ignore files found in each directory and
// appends the corresponding rules to the inherited list. Each file/directory is
// then checked against the accumulated ignore rules, the configuration's list of ignored directories,
// and a default filter that ignores binary and image files.
//
// Only an unreadable currentDir, or an unreadable ignore file in it, at the
// root fails the walk. Below the root the directory is logged and skipped: one
// root-owned cache directory must not make the whole tree unusable, and a
// directory whose ignore file cannot be applied must not be collected as if it
// had none.
func (f *FileFilter) walkDir(currentDir string, parentRules []ignoreRule) ([]string, error) {
	var results []string

	entries, err := os.ReadDir(currentDir)
	if err != nil {
		return nil, shared.WrapError(
			err,
			shared.ErrorTypeFileSystem,
			shared.CodeFSAccess,
			"failed to read directory",
		).WithFilePath(currentDir)
	}

	rules, err := loadIgnoreRules(currentDir, parentRules)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		fullPath := filepath.Join(currentDir, entry.Name())

		if f.shouldSkipEntry(entry, fullPath, rules) {
			continue
		}

		if !entry.IsDir() {
			results = append(results, fullPath)

			continue
		}

		subFiles, err := f.walkDir(fullPath, rules)
		if err != nil {
			shared.GetLogger().Warnf("Skipping unreadable directory %s: %v", fullPath, err)

			continue
		}
		results = append(results, subFiles...)
	}

	return results, nil
}
