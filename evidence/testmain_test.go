package evidence

import (
	"github.com/Arnoedxd/Arnoex/internal/testdb"
	"os"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }
