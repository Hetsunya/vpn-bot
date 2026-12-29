package migrate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	add := func(name, sql string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0600); err != nil {
			t.Fatal(err)
		}
	}
	add("10_next.up.sql", "SELECT 2;\n")
	add("2_start.up.sql", "SELECT 1;\r\n")
	add("1_ignore.down.sql", "")
	files, err := discover(dir)
	if err != nil || len(files) != 2 || files[0].version != 2 || files[1].version != 10 {
		t.Fatalf("migration order: %v %v", files, err)
	}
	add("2_start.up.sql", "SELECT 1;\n")
	next, err := discover(dir)
	if err != nil || next[0].checksum != files[0].checksum {
		t.Fatal("line endings changed checksum")
	}
	add("00002_duplicate.up.sql", "SELECT 3;")
	if _, err := discover(dir); err == nil {
		t.Fatal("accepted duplicate version")
	}
}
