// Package testkit provides disposable private directories for integration tests.
package testkit

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// Dir leaves testing.T's normal cleanup in place. Windows may defer the
// last handle close briefly, even after a successful file removal.
func Dir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Cleanup(func() {
			for attempt := 0; attempt < 5; attempt++ {
				if os.RemoveAll(dir) == nil {
					return
				}
				time.Sleep(time.Duration(10<<attempt) * time.Millisecond)
			}
		})
	}
	return dir
}
