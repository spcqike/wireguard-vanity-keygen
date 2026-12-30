package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteNewKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.json")
	const body = "{\"results\":[]}"
	if err := writeNewKeyFile(path, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := writeNewKeyFile(path, []byte("overwrite")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected file-exists error, got %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != body {
		t.Fatal("original contents missing or modified")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("group or other users have access, permissions %o", info.Mode().Perm())
	}
}
