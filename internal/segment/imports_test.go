package segment_test

import (
	"go/build"
	"strings"
	"testing"
)

// Test 14: the rule domain stays independent of Claude, HTTP and the database.
func TestDomainImportsOnlyTheStandardLibraryAndItsOwnLists(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range pkg.Imports {
		switch {
		case path == "campaign-composer/internal/person", path == "campaign-composer/internal/calendar":
		case path == "net/http", strings.HasPrefix(path, "net/http/"),
			path == "database/sql", strings.HasPrefix(path, "database/sql/"),
			strings.Contains(strings.Split(path, "/")[0], "."), strings.HasPrefix(path, "campaign-composer/"):
			t.Errorf("segment imports %s", path)
		}
	}
}
