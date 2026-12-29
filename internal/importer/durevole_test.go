package importer

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// D-284: anche il passaggio del database nuovo a journal DELETE è sincronizzato.
func TestVerificaNuovoDurevole(t *testing.T) {
	c, err := sql.Open("sqlite", dsnVerificaNuovo(filepath.Join(t.TempDir(), "nuovo.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	var n int
	if err := c.QueryRow(`PRAGMA synchronous`).Scan(&n); err != nil || n != 2 {
		t.Errorf("synchronous = %d, %v; atteso 2 (FULL)", n, err)
	}
}
