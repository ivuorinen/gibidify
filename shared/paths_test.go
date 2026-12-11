package shared

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validatePathTestCase represents a test case for path validation functions.
type validatePathTestCase struct {
	name        string
	path        string
	wantErr     bool
	errType     ErrorType
	errCode     string
	errContains string
}

// validateExpectedError validates expected error structure and content.
func validateExpectedError(t *testing.T, err error, validatorName string, testCase validatePathTestCase) {
	t.Helper()

	if err == nil {
		t.Errorf("%s() expected error, got nil", validatorName)

		return
	}

	var structErr *StructuredError
	if !errors.As(err, &structErr) {
		t.Errorf("Expected StructuredError, got %T", err)

		return
	}

	if structErr.Type != testCase.errType {
		t.Errorf("Expected error type %v, got %v", testCase.errType, structErr.Type)
	}
	if structErr.Code != testCase.errCode {
		t.Errorf("Expected error code %v, got %v", testCase.errCode, structErr.Code)
	}
	if testCase.errContains != "" && !strings.Contains(err.Error(), testCase.errContains) {
		t.Errorf("Error should contain %q, got: %v", testCase.errContains, err.Error())
	}
}

// testPathValidation is a helper function to test path validation functions without duplication.
func testPathValidation(
	t *testing.T,
	validatorName string,
	validatorFunc func(string) error,
	tests []validatePathTestCase,
) {
	t.Helper()

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				err := validatorFunc(tt.path)

				if tt.wantErr {
					validateExpectedError(t, err, validatorName, tt)

					return
				}

				if err != nil {
					t.Errorf("%s() unexpected error: %v", validatorName, err)
				}
			},
		)
	}
}

func TestValidateSourcePath(t *testing.T) {
	// Create test directories for validation
	tmpDir := t.TempDir()
	validDir := filepath.Join(tmpDir, "validdir")
	validFile := filepath.Join(tmpDir, "validfile.txt")
	dottedDir := filepath.Join(tmpDir, "a..b")

	// Create test directories and file
	for _, dir := range []string{validDir, dottedDir} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatalf(TestMsgFailedToCreateTestDir, err)
		}
	}
	if err := os.WriteFile(validFile, []byte("test"), 0o600); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []validatePathTestCase{
		{
			name:        TestMsgEmptyPath,
			path:        "",
			wantErr:     true,
			errType:     ErrorTypeValidation,
			errCode:     CodeValidationRequired,
			errContains: "source path is required",
		},
		{
			// ".." is a normal path element for a local CLI, not an attack.
			name:    "relative path through parent element",
			path:    "validdir/../validdir",
			wantErr: false,
		},
		{
			name:    "directory name containing double dots",
			path:    dottedDir,
			wantErr: false,
		},
		{
			name:        "nonexistent directory",
			path:        "/nonexistent/directory",
			wantErr:     true,
			errType:     ErrorTypeFileSystem,
			errCode:     CodeFSNotFound,
			errContains: "source directory does not exist",
		},
		{
			name:        "file instead of directory",
			path:        validFile,
			wantErr:     true,
			errType:     ErrorTypeValidation,
			errCode:     CodeValidationPath,
			errContains: "source is not a directory",
		},
		{
			name:    "valid directory (absolute)",
			path:    validDir,
			wantErr: false,
		},
		{
			name:    "valid directory (relative)",
			path:    ".",
			wantErr: false,
		},
		{
			name:    "valid directory (current)",
			path:    tmpDir,
			wantErr: false,
		},
	}

	// Save and restore current directory for relative path tests
	originalWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	defer func() {
		// Need to use os.Chdir here since t.Chdir only works in the current function context
		if err := os.Chdir(originalWd); err != nil { // needed in defer function
			t.Logf("Failed to restore working directory: %v", err)
		}
	}()
	t.Chdir(tmpDir)

	testPathValidation(t, "ValidateSourcePath", ValidateSourcePath, tests)
}

func TestValidateDestinationPath(t *testing.T) {
	tmpDir := t.TempDir()
	existingDir := filepath.Join(tmpDir, "existing")
	existingFile := filepath.Join(tmpDir, "existing.txt")
	validDest := filepath.Join(tmpDir, TestFileOutputTXT)

	// Create test directory and file
	if err := os.Mkdir(existingDir, 0o750); err != nil {
		t.Fatalf(TestMsgFailedToCreateTestDir, err)
	}
	if err := os.WriteFile(existingFile, []byte("test"), 0o600); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []validatePathTestCase{
		{
			name:        TestMsgEmptyPath,
			path:        "",
			wantErr:     true,
			errType:     ErrorTypeValidation,
			errCode:     CodeValidationRequired,
			errContains: "destination path is required",
		},
		{
			name:    "path through parent element",
			path:    filepath.Join(existingDir, "..", TestFileOutputTXT),
			wantErr: false,
		},
		{
			name:        "destination is existing directory",
			path:        existingDir,
			wantErr:     true,
			errType:     ErrorTypeValidation,
			errCode:     CodeValidationPath,
			errContains: "destination cannot be a directory",
		},
		{
			name:        "parent directory doesn't exist",
			path:        "/nonexistent/dir/TestFileOutputTXT",
			wantErr:     true,
			errType:     ErrorTypeFileSystem,
			errCode:     CodeFSNotFound,
			errContains: "destination parent directory does not exist",
		},
		{
			name:    "valid destination path",
			path:    validDest,
			wantErr: false,
		},
		{
			name:    "overwrite existing file (should be valid)",
			path:    existingFile,
			wantErr: false,
		},
	}

	testPathValidation(t, "ValidateDestinationPath", ValidateDestinationPath, tests)
}

func TestBaseName(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "simple filename",
			path:     "/path/to/file.txt",
			expected: "file.txt",
		},
		{
			name:     "directory path",
			path:     "/path/to/directory",
			expected: "directory",
		},
		{
			name:     "root path",
			path:     "/",
			expected: "/",
		},
		{
			name:     "current directory",
			path:     ".",
			expected: "output", // Special case: . returns "output"
		},
		{
			name:     TestMsgEmptyPath,
			path:     "",
			expected: "output", // Special case: empty returns "output"
		},
		{
			name:     "path with trailing separator",
			path:     "/path/to/dir/",
			expected: "dir",
		},
		{
			name:     "relative path",
			path:     "subdir/file.go",
			expected: "file.go",
		},
		{
			name:     "single filename",
			path:     "README.md",
			expected: "README.md",
		},
		{
			name:     "path with spaces",
			path:     "/path/to/my file.txt",
			expected: "my file.txt",
		},
		{
			name:     "path with special characters",
			path:     "/path/to/file-name_123.ext",
			expected: "file-name_123.ext",
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				result := BaseName(tt.path)
				if result != tt.expected {
					t.Errorf("BaseName(%q) = %q, want %q", tt.path, result, tt.expected)
				}
			},
		)
	}
}

// TestPathValidationIntegration checks source and destination validation together.
func TestPathValidationIntegration(t *testing.T) {
	tmpDir := t.TempDir()
	validSourceDir := filepath.Join(tmpDir, "source")
	validDestFile := filepath.Join(tmpDir, TestFileOutputTXT)

	// Create source directory
	if err := os.Mkdir(validSourceDir, 0o750); err != nil {
		t.Fatalf(TestMsgFailedToCreateTestDir, err)
	}

	tests := []struct {
		name            string
		sourcePath      string
		destPath        string
		expectSourceErr bool
		expectDestErr   bool
	}{
		{
			name:       "valid paths",
			sourcePath: validSourceDir,
			destPath:   validDestFile,
		},
		{
			name:       "sibling paths through parent elements",
			sourcePath: filepath.Join(validSourceDir, "..", "source"),
			destPath:   filepath.Join(validSourceDir, "..", "out.json"),
		},
		{
			name:            "missing source",
			sourcePath:      filepath.Join(tmpDir, "missing"),
			destPath:        validDestFile,
			expectSourceErr: true,
		},
		{
			name:          "destination parent missing",
			sourcePath:    validSourceDir,
			destPath:      filepath.Join(tmpDir, "missing", "out.json"),
			expectDestErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				sourceErr := ValidateSourcePath(tt.sourcePath)
				if (sourceErr != nil) != tt.expectSourceErr {
					t.Errorf("Source validation: expected error %v, got %v", tt.expectSourceErr, sourceErr)
				}

				destErr := ValidateDestinationPath(tt.destPath)
				if (destErr != nil) != tt.expectDestErr {
					t.Errorf("Destination validation: expected error %v, got %v", tt.expectDestErr, destErr)
				}
			},
		)
	}
}

// Benchmark the validation functions for performance.
func BenchmarkValidateSourcePath(b *testing.B) {
	tmpDir := b.TempDir()
	validDir := filepath.Join(tmpDir, "testdir")
	if err := os.Mkdir(validDir, 0o750); err != nil {
		b.Fatalf(TestMsgFailedToCreateTestDir, err)
	}

	for b.Loop() {
		_ = ValidateSourcePath(validDir) // benchmark test
	}
}

func BenchmarkValidateDestinationPath(b *testing.B) {
	tmpDir := b.TempDir()
	validDest := filepath.Join(tmpDir, TestFileOutputTXT)

	for b.Loop() {
		_ = ValidateDestinationPath(validDest) // benchmark test
	}
}

func BenchmarkBaseName(b *testing.B) {
	path := "/very/long/path/to/some/deeply/nested/file.txt"

	for b.Loop() {
		_ = BaseName(path)
	}
}
