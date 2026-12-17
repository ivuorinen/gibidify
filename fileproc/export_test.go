package fileproc

import "sync"

// ResetRegistryForTesting discards the process-wide registry so the next
// DefaultRegistry call builds the built-in tables again, undoing an earlier
// ConfigureFromSettings. It lives in a test file so only this package's tests
// can reach it.
func ResetRegistryForTesting() {
	registryOnce = sync.Once{}
	registry = nil
}
