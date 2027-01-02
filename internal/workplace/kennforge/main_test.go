package kennforge

import (
	"os"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

func TestMain(m *testing.M) { os.Exit(testpath.RunWithTempCache(m)) }
