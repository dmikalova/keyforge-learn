package rulings

import (
	"os"
	"testing"

	"github.com/dmikalova/project-standards/testdb"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Main(m, testdb.Options{
		Schema: "keyforge_learn",
		Root:   "../..",
		Env:    "LEARN_TEST_DATABASE_URL",
	}))
}
