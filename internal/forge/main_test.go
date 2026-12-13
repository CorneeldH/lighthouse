package forge

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	RetryBackoff = 0
	os.Exit(m.Run())
}
