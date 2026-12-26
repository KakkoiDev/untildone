// Package tables reads the packed tables in the testdata folders. Only tests use it.
//
// Most of these tables hold what the first version of untildone, a program in Python, answered to thousands of made-up texts, replies and
// folders, and nobody can make them again: that program is gone (its last version is commit bfac128). They keep what it did right from being lost
// by accident. (Those of internal/py are what Python itself answers, and are made by the scripts beside them.) Where a rule changes on purpose, take the rows that are no longer right out of the table (or let the test pass over them)
// and write what is right now into a row in tests/cases. bzip2 -d and bzip2 -9 unpack and pack a table.
package tables

import (
	"compress/bzip2"
	"io"
	"os"
	"testing"
)

// Read gives what is in a file that bzip2 packed.
func Read(t testing.TB, path string) []byte {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(bzip2.NewReader(file))
	if err != nil {
		t.Fatal(path, err)
	}
	return data
}
