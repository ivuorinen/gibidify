package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ivuorinen/gibidify/cli"
	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

// withIsolatedFlags saves os.Args and returns a cleanup function restoring it.
// cli.ParseFlags parses os.Args afresh on every call and uses its own FlagSet,
// so nothing else needs resetting.
func withIsolatedFlags(t *testing.T) func() {
	t.Helper()

	oldArgs := os.Args

	return func() {
		os.Args = oldArgs
	}
}

// TestRun_FlagParsingErrors tests error handling in flag parsing.
func TestRunFlagParsingErrors(t *testing.T) {
	// Test with isolated flag state to avoid conflicts with other tests
	t.Run("invalid_flag", func(t *testing.T) {
		cleanup := withIsolatedFlags(t)
		defer cleanup()

		os.Args = []string{"test", testutil.TestCLIFlagNoUI, "value"}

		err := run(context.Background())
		if err == nil {
			t.Fatal("Expected error from invalid flag")
		}

		if !strings.Contains(err.Error(), testutil.TestOpParsingFlags) {
			t.Errorf("Expected 'parsing flags' error, got: %v", err)
		}
	})

	t.Run("invalid_format", func(t *testing.T) {
		cleanup := withIsolatedFlags(t)
		defer cleanup()

		// Create temporary files for the test
		srcDir := t.TempDir()
		testutil.CreateTestFile(t, srcDir, testutil.TestFileTXT, []byte("test"))

		outFile, outPath := testutil.CreateTempOutputFile(t, testutil.TestMD)
		testutil.CloseFile(t, outFile)
		defer func() {
			if err := os.Remove(outPath); err != nil {
				t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
			}
		}()

		os.Args = []string{
			"test", testutil.TestCLIFlagSource, srcDir, testutil.TestCLIFlagDestination, outPath,
			testutil.TestCLIFlagFormat, "invalid", testutil.TestCLIFlagNoUI,
		}

		err := run(context.Background())
		if err == nil {
			t.Fatal("Expected error from invalid format")
		}

		if !strings.Contains(err.Error(), testutil.TestOpParsingFlags) {
			t.Errorf("Expected 'parsing flags' error, got: %v", err)
		}
	})
}

// TestRun_ProcessingErrors tests processing-related error paths.
func TestRunProcessingErrors(t *testing.T) {
	t.Run("nonexistent_source", func(t *testing.T) {
		cleanup := withIsolatedFlags(t)
		defer cleanup()

		outFile, outPath := testutil.CreateTempOutputFile(t, testutil.TestMD)
		testutil.CloseFile(t, outFile)
		defer func() {
			if err := os.Remove(outPath); err != nil {
				t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
			}
		}()

		// Use a path that doesn't exist (subpath under temp dir that was never created)
		nonExistentDir := filepath.Join(t.TempDir(), "nonexistent", "path")
		os.Args = []string{
			"test", testutil.TestCLIFlagSource, nonExistentDir,
			testutil.TestCLIFlagDestination, outPath, testutil.TestCLIFlagNoUI,
		}

		err := run(context.Background())
		if err == nil {
			t.Fatal("Expected error from nonexistent source")
		}

		// Could be either parsing flags (validation) or processing error
		if !strings.Contains(err.Error(), testutil.TestOpParsingFlags) && !strings.Contains(err.Error(), "processing") {
			t.Errorf("Expected error from parsing or processing, got: %v", err)
		}
	})

	t.Run("missing_source", func(t *testing.T) {
		cleanup := withIsolatedFlags(t)
		defer cleanup()

		outFile, outPath := testutil.CreateTempOutputFile(t, testutil.TestMD)
		testutil.CloseFile(t, outFile)
		defer func() {
			if err := os.Remove(outPath); err != nil {
				t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
			}
		}()

		os.Args = []string{"test", testutil.TestCLIFlagDestination, outPath, testutil.TestCLIFlagNoUI}

		err := run(context.Background())
		if err == nil {
			t.Fatal("Expected error from missing source")
		}

		// Should be a user error
		if !cli.IsUserError(err) {
			t.Errorf("Expected user error, got: %v", err)
		}
	})
}

// TestRun_MarkdownExecution tests successful markdown execution.
func TestRunMarkdownExecution(t *testing.T) {
	// Suppress all output for cleaner test output
	restore := testutil.SuppressAllOutput(t)
	defer restore()

	cleanup := withIsolatedFlags(t)
	defer cleanup()

	// Create test environment
	srcDir := t.TempDir()
	testutil.CreateTestFiles(t, srcDir, []testutil.FileSpec{
		{Name: testutil.TestFileMainGo, Content: testutil.LiteralPackageMain + "\nfunc main() {}"},
		{Name: testutil.TestFileHelperGo, Content: testutil.LiteralPackageMain + "\nfunc help() {}"},
	})

	// Use non-existent output path to verify run() actually creates it
	outPath := filepath.Join(t.TempDir(), "output.md")
	defer func() {
		if err := os.Remove(outPath); err != nil && !os.IsNotExist(err) {
			t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
		}
	}()

	os.Args = []string{
		"test", testutil.TestCLIFlagSource, srcDir, testutil.TestCLIFlagDestination, outPath,
		testutil.TestCLIFlagFormat, "markdown", testutil.TestCLIFlagNoUI,
	}

	err := run(context.Background())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output file was created with content
	info, err := os.Stat(outPath)
	if os.IsNotExist(err) {
		t.Fatal("Output file was not created")
	}
	if err != nil {
		t.Fatalf("Failed to stat output file: %v", err)
	}
	if info.Size() == 0 {
		t.Error("Output file is empty, expected content")
	}
}

// TestRun_JSONExecution tests successful JSON execution.
func TestRunJSONExecution(t *testing.T) {
	// Suppress all output for cleaner test output
	restore := testutil.SuppressAllOutput(t)
	defer restore()

	cleanup := withIsolatedFlags(t)
	defer cleanup()

	// Create test environment with unique directories
	srcDir := t.TempDir()
	testutil.CreateTestFile(t, srcDir, testutil.TestFileMainGo, []byte(testutil.LiteralPackageMain))

	// Use non-existent output path to verify run() actually creates it
	outPath := filepath.Join(t.TempDir(), "output.json")
	defer func() {
		if err := os.Remove(outPath); err != nil && !os.IsNotExist(err) {
			t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
		}
	}()

	// Set CLI args with fresh paths
	os.Args = []string{
		"test", testutil.TestCLIFlagSource, srcDir, testutil.TestCLIFlagDestination, outPath,
		testutil.TestCLIFlagFormat, "json", testutil.TestCLIFlagNoUI,
	}

	err := run(context.Background())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	// Verify output file was created with content
	info, err := os.Stat(outPath)
	if os.IsNotExist(err) {
		t.Fatal("Output file was not created")
	}
	if err != nil {
		t.Fatalf("Failed to stat output file: %v", err)
	}
	if info.Size() == 0 {
		t.Error("Output file is empty, expected content")
	}
}

// TestRun_ErrorWrapping tests that errors are properly wrapped.
func TestRunErrorWrapping(t *testing.T) {
	cleanup := withIsolatedFlags(t)
	defer cleanup()

	os.Args = []string{"test", "-invalid-flag"}

	err := run(context.Background())
	if err == nil {
		t.Fatal("Expected error")
	}

	// Should wrap with proper context
	if !strings.Contains(err.Error(), "parsing flags:") {
		t.Errorf("Error not properly wrapped, got: %v", err)
	}
}

// TestRun_HappyPathWithDefaultConfig tests successful execution with default configuration.
// This validates that run() completes successfully when given valid inputs,
// implicitly exercising the config loading path without directly verifying it.
func TestRunHappyPathWithDefaultConfig(t *testing.T) {
	// Suppress all output for cleaner test output
	restore := testutil.SuppressAllOutput(t)
	defer restore()

	cleanup := withIsolatedFlags(t)
	defer cleanup()

	// Create valid test setup
	srcDir := t.TempDir()
	testutil.CreateTestFile(t, srcDir, testutil.TestFileGo, []byte(testutil.LiteralPackageMain))

	outFile, outPath := testutil.CreateTempOutputFile(t, testutil.TestMD)
	testutil.CloseFile(t, outFile)
	defer func() {
		if err := os.Remove(outPath); err != nil {
			t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
		}
	}()

	os.Args = []string{
		"test", testutil.TestCLIFlagSource, srcDir, testutil.TestCLIFlagDestination, outPath, testutil.TestCLIFlagNoUI,
	}

	err := run(context.Background())
	if err != nil {
		t.Fatalf("run() failed: %v", err)
	}
}

// TestErrorClassification tests user vs system error classification.
func TestErrorClassification(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		isUserErr bool
	}{
		{
			name:      "nil_error",
			err:       nil,
			isUserErr: false,
		},
		{
			name: "missing_source",
			err: shared.NewStructuredError(
				shared.ErrorTypeValidation, shared.CodeValidationRequired, "source directory is required", "", nil,
			),
			isUserErr: true,
		},
		{
			// Message text no longer classifies: every user-facing failure is a
			// StructuredError, so a plain one is a bug whatever it says.
			name:      "plain_error_mentioning_flag",
			err:       errors.New("flag: invalid argument"),
			isUserErr: false,
		},
		{
			name:      "generic_system_error",
			err:       errors.New("internal system failure"),
			isUserErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isUser := cli.IsUserError(tt.err)
			if isUser != tt.isUserErr {
				t.Errorf("IsUserError(%v) = %v, want %v", tt.err, isUser, tt.isUserErr)
			}
		})
	}
}

// TestRun_ContextCancellation tests context cancellation handling.
func TestRunContextCancellation(t *testing.T) {
	// Suppress all output for cleaner test output
	restore := testutil.SuppressAllOutput(t)
	defer restore()

	cleanup := withIsolatedFlags(t)
	defer cleanup()

	// Create test environment
	srcDir := t.TempDir()
	testutil.CreateTestFile(t, srcDir, testutil.TestFileGo, []byte(testutil.LiteralPackageMain))

	outFile, outPath := testutil.CreateTempOutputFile(t, testutil.TestMD)
	testutil.CloseFile(t, outFile)
	defer func() {
		if err := os.Remove(outPath); err != nil {
			t.Logf(testutil.TestMsgFailedToRemoveTempFile, err)
		}
	}()

	os.Args = []string{
		"test", testutil.TestCLIFlagSource, srcDir, testutil.TestCLIFlagDestination, outPath, testutil.TestCLIFlagNoUI,
	}

	// Create pre-canceled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := run(ctx)
	// Assert that canceled context causes an error
	if err == nil {
		t.Error("Expected error with canceled context, got nil")
	} else if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("Expected context.Canceled error, got: %v", err)
	}
}
