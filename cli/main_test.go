package cli

import (
	"os"
	"testing"

	"github.com/ivuorinen/gibidify/testutil"
)

// TestMain keeps the developer's own gibidify config out of the processor tests.
func TestMain(m *testing.M) {
	os.Exit(testutil.RunIsolated(m))
}
