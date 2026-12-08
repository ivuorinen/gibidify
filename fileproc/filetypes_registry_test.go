package fileproc

import (
	"testing"

	"github.com/ivuorinen/gibidify/testutil"
)

// TestFileTypeRegistryDefaultRegistryConsistency tests default registry behavior.
func TestFileTypeRegistryDefaultRegistryConsistency(t *testing.T) {
	registry := DefaultRegistry()

	// Test that registry methods work consistently
	if !registry.IsImage(testutil.TestFilePNG) {
		t.Error("Expected .png to be recognized as image")
	}
	if !registry.IsBinary(testutil.TestFileEXE) {
		t.Error("Expected .exe to be recognized as binary")
	}
	if lang := registry.Language(testutil.TestFileGo); lang != "go" {
		t.Errorf("Expected go, got %s", lang)
	}

	// Test that multiple calls return consistent results
	for i := range 5 {
		if !registry.IsImage(testutil.TestFileJPG) {
			t.Errorf("Iteration %d: Expected .jpg to be recognized as image", i)
		}
		if registry.IsBinary(testutil.TestFileTXT) {
			t.Errorf("Iteration %d: Expected .txt to not be recognized as binary", i)
		}
	}
}
