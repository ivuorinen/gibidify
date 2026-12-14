package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

func TestNewErrorFormatter(t *testing.T) {
	ui := NewUIManager()
	formatter := NewErrorFormatter(ui)

	if formatter == nil {
		t.Error("NewErrorFormatter() returned nil")

		return
	}
	if formatter.ui != ui {
		t.Error("NewErrorFormatter() did not set ui manager correctly")
	}
}

func TestErrorFormatterFormatError(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		expectedOutput []string // Substrings that should be present in output
	}{
		{
			name:           "nil error",
			err:            nil,
			expectedOutput: []string{}, // Should produce no output
		},
		{
			name: "structured error with context",
			err: &shared.StructuredError{
				Type:     shared.ErrorTypeFileSystem,
				Code:     shared.CodeFSAccess,
				Message:  testutil.TestErrCannotAccessFile,
				FilePath: testutil.TestPathBase,
				Context: map[string]any{
					"permission": "0000",
					"owner":      "root",
				},
			},
			expectedOutput: []string{
				"✗ Error: " + testutil.TestErrCannotAccessFile,
				"Type: FileSystem, Code: ACCESS_DENIED",
				"File: " + testutil.TestPathBase,
				"Context:",
				"permission: 0000",
				"owner: root",
				testutil.TestSuggestionsWarning,
				"Check if the path exists",
			},
		},
		{
			name: "validation error",
			err: &shared.StructuredError{
				Type:    shared.ErrorTypeValidation,
				Code:    shared.CodeValidationFormat,
				Message: "invalid output format",
			},
			expectedOutput: []string{
				"✗ Error: invalid output format",
				"Type: Validation, Code: FORMAT",
				testutil.TestSuggestionsWarning,
				"Use a supported format: markdown, json, yaml",
			},
		},
		{
			name: "processing error",
			err: &shared.StructuredError{
				Type:    shared.ErrorTypeProcessing,
				Code:    shared.CodeProcessingCollection,
				Message: "failed to collect files",
			},
			expectedOutput: []string{
				"✗ Error: failed to collect files",
				"Type: Processing, Code: COLLECTION",
				testutil.TestSuggestionsWarning,
				"Check if the source directory exists",
			},
		},
		{
			name: "I/O error",
			err: &shared.StructuredError{
				Type:    shared.ErrorTypeIO,
				Code:    shared.CodeIOFileCreate,
				Message: "cannot create output file",
			},
			expectedOutput: []string{
				"✗ Error: cannot create output file",
				"Type: IO, Code: FILE_CREATE",
				testutil.TestSuggestionsWarning,
				"Check if the destination directory exists",
			},
		},
		{
			// Without a type and code there is nothing to suggest.
			name:           "plain error prints its message",
			err:            errors.New("some unknown error"),
			expectedOutput: []string{"✗ Error: some unknown error"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture output
			ui, output := createTestUI()
			formatter := NewErrorFormatter(ui)

			formatter.FormatError(tt.err)

			outputStr := output.String()

			// For nil error, output should be empty
			if tt.err == nil {
				if outputStr != "" {
					t.Errorf("Expected no output for nil error, got: %s", outputStr)
				}

				return
			}

			// Check that all expected substrings are present
			for _, expected := range tt.expectedOutput {
				if !strings.Contains(outputStr, expected) {
					t.Errorf(testutil.TestMsgOutputMissingSubstring, expected, outputStr)
				}
			}
		})
	}
}

// TestFormatErrorShowsCause verifies the error a StructuredError wraps is
// printed, and that no cause line appears without one. Only the message was
// printed, so "failed to write output" never said why (a full disk, a missing
// permission).
func TestFormatErrorShowsCause(t *testing.T) {
	const want = "Cause: no space left on device"
	ui, output := createTestUI()
	NewErrorFormatter(ui).FormatError(shared.WrapError(
		errors.New("no space left on device"), shared.ErrorTypeIO, shared.CodeIOWrite, "failed to write output",
	))
	if got := output.String(); !strings.Contains(got, want) {
		t.Errorf(testutil.TestMsgOutputMissingSubstring, want, got)
	}

	ui, output = createTestUI()
	NewErrorFormatter(ui).FormatError(&shared.StructuredError{Type: shared.ErrorTypeIO, Message: "failed"})
	if got := output.String(); strings.Contains(got, "Cause:") {
		t.Errorf("output has a cause line for an error without a cause:\n%s", got)
	}
}

// TestFormatErrorTypeLine verifies the "Type: …, Code: …" line is printed when
// a structured error has a type or a code, and left out when it has neither,
// where it would only read "Type: Unknown, Code: ".
func TestFormatErrorTypeLine(t *testing.T) {
	tests := []struct {
		name string
		err  *shared.StructuredError
		want string // the expected line; empty for none
	}{
		{"neither", &shared.StructuredError{Message: "failed"}, ""},
		{"code only", &shared.StructuredError{Code: "X", Message: "failed"}, "Type: Unknown, Code: X"},
		{"type only", &shared.StructuredError{Type: shared.ErrorTypeIO, Message: "failed"}, "Type: IO, Code: "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ui, output := createTestUI()
			NewErrorFormatter(ui).FormatError(tt.err)

			got := output.String()
			if tt.want == "" && strings.Contains(got, "Type:") {
				t.Errorf("output has a type line, want none:\n%s", got)
			}
			if tt.want != "" && !strings.Contains(got, tt.want) {
				t.Errorf(testutil.TestMsgOutputMissingSubstring, tt.want, got)
			}
		})
	}
}

func TestErrorFormatterSuggestFileAccess(t *testing.T) {
	ui, output := createTestUI()
	formatter := NewErrorFormatter(ui)

	// Create a temporary file to test with existing file
	tempFile := testutil.CreateTestFile(t, t.TempDir(), "testfile", nil)

	tests := []struct {
		name           string
		filePath       string
		expectedOutput []string
	}{
		{
			name:     testutil.TestErrEmptyFilePath,
			filePath: "",
			expectedOutput: []string{
				testutil.TestSuggestCheckExists,
				"Verify read permissions",
			},
		},
		{
			name:     "existing file",
			filePath: tempFile,
			expectedOutput: []string{
				testutil.TestSuggestCheckExists,
				"Path exists but may not be accessible",
				"Mode:",
			},
		},
		{
			name:     "nonexistent file",
			filePath: "/nonexistent/file",
			expectedOutput: []string{
				testutil.TestSuggestCheckExists,
				"Verify read permissions",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output.Reset()
			formatter.suggestFileAccess(tt.filePath)

			outputStr := output.String()
			for _, expected := range tt.expectedOutput {
				if !strings.Contains(outputStr, expected) {
					t.Errorf(testutil.TestMsgOutputMissingSubstring, expected, outputStr)
				}
			}
		})
	}
}

func TestErrorFormatterSuggestFileNotFound(t *testing.T) {
	// Create a test directory with some files
	tempDir := t.TempDir()
	testFiles := []string{"similar-file.txt", "another-similar.go", "different.md"}
	for _, filename := range testFiles {
		testutil.CreateTestFile(t, tempDir, filename, nil)
	}

	ui, output := createTestUI()
	formatter := NewErrorFormatter(ui)

	tests := []struct {
		name           string
		filePath       string
		expectedOutput []string
	}{
		{
			name:     testutil.TestErrEmptyFilePath,
			filePath: "",
			expectedOutput: []string{
				testutil.TestSuggestCheckFileExists,
			},
		},
		{
			name:     "file with similar matches",
			filePath: tempDir + "/similar",
			expectedOutput: []string{
				testutil.TestSuggestCheckFileExists,
				"Similar files in",
				"similar-file.txt",
			},
		},
		{
			name:     "nonexistent directory",
			filePath: "/nonexistent/dir/file.txt",
			expectedOutput: []string{
				testutil.TestSuggestCheckFileExists,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output.Reset()
			formatter.suggestFileNotFound(tt.filePath)

			outputStr := output.String()
			for _, expected := range tt.expectedOutput {
				if !strings.Contains(outputStr, expected) {
					t.Errorf(testutil.TestMsgOutputMissingSubstring, expected, outputStr)
				}
			}
		})
	}
}

func TestErrorFormatterProvideSuggestions(t *testing.T) {
	ui, output := createTestUI()
	formatter := NewErrorFormatter(ui)

	tests := []struct {
		name              string
		err               *shared.StructuredError
		expectSuggestions []string
	}{
		{
			name: "filesystem error",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeFileSystem,
				Code: shared.CodeFSAccess,
			},
			expectSuggestions: []string{testutil.TestSuggestionsPlain, "Check if the path exists"},
		},
		{
			name: "validation error",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeValidation,
				Code: shared.CodeValidationFormat,
			},
			expectSuggestions: []string{testutil.TestSuggestionsPlain, "Use a supported format"},
		},
		{
			name: "processing error",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeProcessing,
				Code: shared.CodeProcessingCollection,
			},
			expectSuggestions: []string{testutil.TestSuggestionsPlain, "Check if the source directory exists"},
		},
		{
			name: "I/O error",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeIO,
				Code: shared.CodeIOWrite,
			},
			expectSuggestions: []string{testutil.TestSuggestionsPlain, "Check available disk space"},
		},
		{
			name: "unknown error type",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeUnknown,
			},
			expectSuggestions: []string{"Check your command line arguments"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output.Reset()
			formatter.provideSuggestions(tt.err)

			outputStr := output.String()
			for _, expected := range tt.expectSuggestions {
				if !strings.Contains(outputStr, expected) {
					t.Errorf(testutil.TestMsgOutputMissingSubstring, expected, outputStr)
				}
			}
		})
	}
}

func TestIsUserError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name: "validation structured error",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeValidation,
			},
			expected: true,
		},
		{
			name: "validation format structured error",
			err: &shared.StructuredError{
				Code: shared.CodeValidationFormat,
			},
			expected: true,
		},
		{
			name: "validation size structured error",
			err: &shared.StructuredError{
				Code: shared.CodeValidationSize,
			},
			expected: true,
		},
		{
			name: "filesystem structured error is user-facing",
			err: &shared.StructuredError{
				Type: shared.ErrorTypeFileSystem,
			},
			expected: true,
		},
		{
			// Message text no longer classifies: every user-facing failure is
			// a StructuredError, so a plain one is a bug whatever it says.
			name:     "plain error mentioning a flag",
			err:      errors.New("flag provided but not defined"),
			expected: false,
		},
		{
			name: "wrapped structured error",
			err: fmt.Errorf("parsing flags: %w", &shared.StructuredError{
				Type: shared.ErrorTypeValidation, Code: shared.CodeValidationRequired,
			}),
			expected: true,
		},
		{
			name:     "system error not user-facing",
			err:      errors.New("internal system error"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsUserError(tt.err)
			if result != tt.expected {
				t.Errorf("IsUserError(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

// Helper functions for testing

// createTestUI creates a UIManager with captured output for testing.
func createTestUI() (*UIManager, *bytes.Buffer) {
	output := &bytes.Buffer{}
	ui := &UIManager{
		enableColors:   false, // Disable colors for consistent testing
		enableProgress: false, // Disable progress for testing
		output:         output,
	}

	return ui, output
}

// TestErrorFormatterIntegration tests the complete error formatting workflow.
func TestErrorFormatterIntegration(t *testing.T) {
	ui, output := createTestUI()
	formatter := NewErrorFormatter(ui)

	// Test a complete workflow with a complex structured error
	structuredErr := &shared.StructuredError{
		Type:     shared.ErrorTypeFileSystem,
		Code:     shared.CodeFSNotFound,
		Message:  "source directory not found",
		FilePath: "/missing/directory",
		Context: map[string]any{
			"attempted_path": "/missing/directory",
			"current_dir":    "/working/dir",
		},
	}

	formatter.FormatError(structuredErr)
	outputStr := output.String()

	// Verify all components are present
	expectedComponents := []string{
		"✗ Error: source directory not found",
		"Type: FileSystem, Code: NOT_FOUND",
		"File: /missing/directory",
		"Context:",
		"attempted_path: /missing/directory",
		"current_dir: /working/dir",
		testutil.TestSuggestionsWarning,
		"Check if the file/directory exists",
	}

	for _, expected := range expectedComponents {
		if !strings.Contains(outputStr, expected) {
			t.Errorf("Integration test output missing expected component: %q\nFull output:\n%s", expected, outputStr)
		}
	}
}

// TestErrorFormatter_SuggestPathResolution tests the suggestPathResolution function.
func TestErrorFormatterSuggestPathResolution(t *testing.T) {
	tests := []struct {
		name           string
		filePath       string
		expectedOutput []string
	}{
		{
			name:     "with file path",
			filePath: "relative/path/file.txt",
			expectedOutput: []string{
				testutil.TestSuggestUseAbsolutePath,
				"Try:",
			},
		},
		{
			name:     testutil.TestErrEmptyFilePath,
			filePath: "",
			expectedOutput: []string{
				testutil.TestSuggestUseAbsolutePath,
			},
		},
		{
			name:     "current directory reference",
			filePath: "./file.txt",
			expectedOutput: []string{
				testutil.TestSuggestUseAbsolutePath,
				"Try:",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ui, output := createTestUI()
			formatter := NewErrorFormatter(ui)

			// Call the method
			formatter.suggestPathResolution(tt.filePath)

			// Check output
			outputStr := output.String()
			for _, expected := range tt.expectedOutput {
				if !strings.Contains(outputStr, expected) {
					t.Errorf("suggestPathResolution output missing: %q\nFull output: %q", expected, outputStr)
				}
			}
		})
	}
}

// TestSuggestPathResolutionWithoutWorkingDirectory verifies that when the
// working directory has been removed, so a relative path has no absolute form,
// the suggestion leaves out the "Try:" line instead of printing an empty path.
func TestSuggestPathResolutionWithoutWorkingDirectory(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, testutil.TestDirPermission); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Skipf("cannot remove the working directory on this platform: %v", err)
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("getcwd still succeeds for a removed directory on this system")
	}

	ui, output := createTestUI()
	NewErrorFormatter(ui).suggestPathResolution("relative/file.txt")

	got := output.String()
	if !strings.Contains(got, testutil.TestSuggestUseAbsolutePath) {
		t.Errorf(testutil.TestMsgOutputMissingSubstring, testutil.TestSuggestUseAbsolutePath, got)
	}
	if strings.Contains(got, "Try:") {
		t.Errorf("output suggests a path although none could be resolved:\n%s", got)
	}
}

// TestErrorFormatter_SuggestFileSystemGeneral tests the suggestFileSystemGeneral function.
func TestErrorFormatterSuggestFileSystemGeneral(t *testing.T) {
	tests := []struct {
		name           string
		filePath       string
		expectedOutput []string
	}{
		{
			name:     "with file path",
			filePath: "/path/to/file.txt",
			expectedOutput: []string{
				testutil.TestSuggestCheckPermissions,
				testutil.TestSuggestVerifyPath,
				"Path: /path/to/file.txt",
			},
		},
		{
			name:     testutil.TestErrEmptyFilePath,
			filePath: "",
			expectedOutput: []string{
				testutil.TestSuggestCheckPermissions,
				testutil.TestSuggestVerifyPath,
			},
		},
		{
			name:     "relative path",
			filePath: "../parent/file.txt",
			expectedOutput: []string{
				testutil.TestSuggestCheckPermissions,
				testutil.TestSuggestVerifyPath,
				"Path: ../parent/file.txt",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ui, output := createTestUI()
			formatter := NewErrorFormatter(ui)

			// Call the method
			formatter.suggestFileSystemGeneral(tt.filePath)

			// Check output
			outputStr := output.String()
			for _, expected := range tt.expectedOutput {
				if !strings.Contains(outputStr, expected) {
					t.Errorf("suggestFileSystemGeneral output missing: %q\nFull output: %q", expected, outputStr)
				}
			}

			// When no file path is provided, should not contain "Path:" line
			if tt.filePath == "" && strings.Contains(outputStr, "Path:") {
				t.Error("suggestFileSystemGeneral should not include Path line when filePath is empty")
			}
		})
	}
}

// TestErrorFormatter_SuggestionFunctions_Integration tests the integration of suggestion functions.
func TestErrorFormatterSuggestionFunctionsIntegration(t *testing.T) {
	// Test that suggestion functions work as part of the full error formatting workflow
	tests := []struct {
		name                string
		err                 *shared.StructuredError
		expectedSuggestions []string
	}{
		{
			name: "filesystem path resolution error",
			err: &shared.StructuredError{
				Type:     shared.ErrorTypeFileSystem,
				Code:     shared.CodeFSPathResolution,
				Message:  "path resolution failed",
				FilePath: "relative/path",
			},
			expectedSuggestions: []string{
				testutil.TestSuggestUseAbsolutePath,
				"Try:",
			},
		},
		{
			name: "filesystem unknown error",
			err: &shared.StructuredError{
				Type:     shared.ErrorTypeFileSystem,
				Code:     "UNKNOWN_FS_ERROR", // This will trigger default case
				Message:  "unknown filesystem error",
				FilePath: "/some/path",
			},
			expectedSuggestions: []string{
				testutil.TestSuggestCheckPermissions,
				testutil.TestSuggestVerifyPath,
				"Path: /some/path",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ui, output := createTestUI()
			formatter := NewErrorFormatter(ui)

			// Format the error (which should include suggestions)
			formatter.FormatError(tt.err)

			// Check that expected suggestions are present
			outputStr := output.String()
			for _, expected := range tt.expectedSuggestions {
				if !strings.Contains(outputStr, expected) {
					t.Errorf("Integrated suggestion missing: %q\nFull output: %q", expected, outputStr)
				}
			}
		})
	}
}

// Benchmarks for error formatting performance

// BenchmarkErrorFormatterFormatError benchmarks the FormatError method.
func BenchmarkErrorFormatterFormatError(b *testing.B) {
	ui, _ := createTestUI()
	formatter := NewErrorFormatter(ui)
	err := &shared.StructuredError{
		Type:     shared.ErrorTypeFileSystem,
		Code:     shared.CodeFSAccess,
		Message:  testutil.TestErrCannotAccessFile,
		FilePath: testutil.TestPathBase,
	}

	b.ResetTimer()
	for b.Loop() {
		formatter.FormatError(err)
	}
}

// BenchmarkErrorFormatterFormatErrorWithContext benchmarks error formatting with context.
func BenchmarkErrorFormatterFormatErrorWithContext(b *testing.B) {
	ui, _ := createTestUI()
	formatter := NewErrorFormatter(ui)
	err := &shared.StructuredError{
		Type:     shared.ErrorTypeValidation,
		Code:     shared.CodeValidationFormat,
		Message:  "validation failed",
		FilePath: testutil.TestPathBase,
		Context: map[string]any{
			"field": "format",
			"value": "invalid",
		},
	}

	b.ResetTimer()
	for b.Loop() {
		formatter.FormatError(err)
	}
}

// BenchmarkErrorFormatterProvideSuggestions benchmarks suggestion generation.
func BenchmarkErrorFormatterProvideSuggestions(b *testing.B) {
	ui, _ := createTestUI()
	formatter := NewErrorFormatter(ui)
	err := &shared.StructuredError{
		Type:     shared.ErrorTypeFileSystem,
		Code:     shared.CodeFSAccess,
		Message:  testutil.TestErrCannotAccessFile,
		FilePath: testutil.TestPathBase,
	}

	b.ResetTimer()
	for b.Loop() {
		formatter.provideSuggestions(err)
	}
}
