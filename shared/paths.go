// Package shared provides common utility functions.
package shared

import (
	"os"
	"path/filepath"
)

// BaseName returns the base name for the given path, handling special cases.
func BaseName(absPath string) string {
	baseName := filepath.Base(absPath)
	if baseName == "." || baseName == "" {
		return "output"
	}

	return baseName
}

// ValidateSourcePath validates that the source path exists and is a directory.
//
// It deliberately has no ".." or working-directory containment check: this is
// a local CLI reading the user's own files, so such checks defended no trust
// boundary and only rejected valid input like "../sibling" or "a..b". What is
// read is contained by the walker (symlinks are never followed).
func ValidateSourcePath(path string) error {
	if path == "" {
		return NewStructuredError(ErrorTypeValidation, CodeValidationRequired, "source path is required", "", nil)
	}

	return requireDir(filepath.Clean(path), path, "source")
}

// ValidateDestinationPath validates that the destination is not a directory and
// that its parent directory exists.
func ValidateDestinationPath(path string) error {
	if path == "" {
		return NewStructuredError(ErrorTypeValidation, CodeValidationRequired, "destination path is required", "", nil)
	}

	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return NewStructuredError(
			ErrorTypeFileSystem, CodeFSPathResolution, "cannot resolve destination path", path, map[string]any{
				"error": err.Error(),
			},
		)
	}

	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		return NewStructuredError(
			ErrorTypeValidation, CodeValidationPath, "destination cannot be a directory", path, map[string]any{
				"is_directory": true,
			},
		)
	}

	return requireDir(filepath.Dir(abs), path, "destination parent")
}

// requireDir returns a structured error for path unless dir exists and is a
// directory, distinguishing a missing dir (NOT_FOUND), one that cannot be
// stat'ed (ACCESS_DENIED) and a non-directory (INVALID_PATH), since each gets
// different suggestions. noun names dir in the message, as in "source".
func requireDir(dir, path, noun string) error {
	info, err := os.Stat(dir)
	switch {
	case os.IsNotExist(err):
		return NewStructuredError(
			ErrorTypeFileSystem, CodeFSNotFound, noun+" directory does not exist", path, map[string]any{"dir": dir},
		)
	case err != nil:
		return NewStructuredError(
			ErrorTypeFileSystem, CodeFSAccess, "cannot access "+noun+" directory", path, map[string]any{
				"dir":   dir,
				"error": err.Error(),
			},
		)
	case !info.IsDir():
		return NewStructuredError(
			ErrorTypeValidation, CodeValidationPath, noun+" is not a directory", path, map[string]any{"dir": dir},
		)
	default:
		return nil
	}
}
