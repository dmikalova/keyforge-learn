package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDry(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	bad := filepath.Join(dir, "bad.json")

	if err := os.WriteFile(good, []byte(`{"batch": "test", "proposals": [
		{"change": "flag", "ruling": "mbr:ARMOR", "note": "Merged into Archon Power."},
		{"change": "new", "kind": "rule", "question": "Armor", "answer": "Text.", "note": "Missing."}
	]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		bad,
		[]byte(
			`{"batch": "test", "proposals": [{"change": "flag", "ruling": "x", "notes": "typo"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run([]string{"-file", good}, &out); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(out.Bytes(), []byte("test: 2 proposals (1 new, 0 wording, 1 flag)")) {
		t.Errorf("out %q", out.String())
	}

	if err := run(
		[]string{"-file", bad},
		&out,
	); err == nil ||
		!strings.Contains(err.Error(), "notes") {
		t.Errorf("an unknown field: %v", err)
	}
}
