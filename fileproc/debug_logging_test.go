package fileproc_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ivuorinen/gibidify/fileproc"
	"github.com/ivuorinen/gibidify/shared"
	"github.com/ivuorinen/gibidify/testutil"
)

// TestCollectFilesLogsSkipReasons verifies every entry the walk leaves out
// without a warning is logged at debug with the rule that dropped it, and that
// each ignore file in effect is logged, so a file missing from the output can
// be traced to its cause with --log-level debug.
func TestCollectFilesLogsSkipReasons(t *testing.T) {
	testutil.SetConfigKeys(t, map[string]any{shared.ConfigKeyIgnoreDirectories: []string{"vendor"}})
	root := t.TempDir()
	gitignore := testutil.CreateTestFile(t, root, ".gitignore", []byte("build/\n*.log\n"))
	keep := testutil.CreateTestFile(t, root, "keep.go", []byte("package main"))
	for _, name := range []string{"app.log", "pic.png", "prog.exe", "out.json"} {
		testutil.CreateTestFile(t, root, name, []byte("x"))
	}
	for _, dir := range []string{".git", "vendor", "build"} {
		testutil.CreateTestDirectory(t, root, dir)
	}
	want := map[string]string{
		".git":     "version-control metadata",
		"vendor":   "listed in ignoreDirectories",
		"build":    "ignored by " + gitignore + ":1:build/",
		"app.log":  "ignored by " + gitignore + ":2:*.log",
		"pic.png":  "image file type",
		"prog.exe": "binary file type",
		"out.json": "excluded path",
	}
	if err := os.Symlink(keep, filepath.Join(root, "link.go")); err == nil {
		want["link.go"] = "symlink"
	}
	if err := mkfifo(filepath.Join(root, "pipe")); err == nil {
		want["pipe"] = "not a regular file"
	}
	logs := testutil.CaptureLogs(t, shared.LogLevelDebug)

	_, _, err := fileproc.CollectFiles(root, fileproc.WalkOptions{Exclude: []string{filepath.Join(root, "out.json")}})
	testutil.MustSucceed(t, err, "walking directory")

	for name, reason := range want {
		testutil.AssertLogged(t, logs, shared.LogLevelDebug, "Skipping "+filepath.Join(root, name)+": "+reason)
	}
	testutil.AssertLogged(t, logs, shared.LogLevelDebug, "Using ignore file "+gitignore)
	if strings.Contains(logs.String(), "Skipping "+keep) {
		t.Errorf("kept file logged as skipped:\n%s", logs)
	}
}

// TestCollectFilesWarnsOnlyWhenNoOtherRuleSkips verifies the oversized and
// credential warnings, and the skipped count, cover only files no other rule
// drops. Their advice (raise fileSizeLimit, pass -include-sensitive) cannot
// bring back a gitignored file or an image, yet a gitignored .env was reported
// on every run.
func TestCollectFilesWarnsOnlyWhenNoOtherRuleSkips(t *testing.T) {
	testutil.SetConfigKeys(t, map[string]any{shared.ConfigKeyFileSizeLimit: shared.ConfigFileSizeLimitMin})
	root := t.TempDir()
	testutil.CreateTestFile(t, root, ".gitignore", []byte(".env\n*.dump\n"))
	testutil.CreateTestFile(t, root, ".env", []byte("TOKEN=x"))
	big := bytes.Repeat([]byte("x"), shared.ConfigFileSizeLimitMin+1)
	testutil.CreateTestFile(t, root, "big.dump", big)
	testutil.CreateTestFile(t, root, "big.png", big)
	logs := testutil.CaptureLogs(t, shared.LogLevelWarn)

	_, skipped, err := fileproc.CollectFiles(root, fileproc.WalkOptions{})
	testutil.MustSucceed(t, err, "walking directory")

	if skipped != 0 || logs.Len() != 0 {
		t.Errorf("skipped = %d, logs = %q; want 0 and no warnings", skipped, logs)
	}
}

// TestProcessWithContextLogsReadAtDebug verifies each file handed to the writer
// is logged at debug with its size, so together with the walker's skip lines
// the debug log accounts for every file.
func TestProcessWithContextLogsReadAtDebug(t *testing.T) {
	testutil.SetConfigKeys(t, nil)
	dir := t.TempDir()
	path := testutil.CreateTestFile(t, dir, "a.go", []byte("package a"))
	logs := testutil.CaptureLogs(t, shared.LogLevelDebug)
	outCh := make(chan fileproc.WriteRequest, 1)

	err := fileproc.NewFileProcessor(dir).ProcessWithContext(context.Background(), path, outCh)
	testutil.MustSucceed(t, err, "processing a.go")

	testutil.AssertLogged(t, logs, shared.LogLevelDebug, "Read "+path+" (9 bytes)")
}
