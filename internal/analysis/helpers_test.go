package analysis

import (
	"os"
	"testing"
)

var demoRoot string

// tempDir is shared by every test of the package, so the demo set is
// written once; TestMain removes it.
func tempDir() (string, error) {
	d, err := os.MkdirTemp("", "pixeltwin-analysis-")
	demoRoot = d
	return d, err
}

func TestMain(m *testing.M) {
	code := m.Run()
	if demoRoot != "" {
		_ = os.RemoveAll(demoRoot)
	}
	os.Exit(code)
}
