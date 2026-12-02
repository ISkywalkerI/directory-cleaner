package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfigPathPrefersWritableAppDir(t *testing.T) {
	dir := t.TempDir()
	got := defaultConfigPath(dir)
	want := filepath.Join(dir, "directory-cleaner.yaml")
	if got != want {
		t.Fatalf("defaultConfigPath(%q) = %q, want %q", dir, got, want)
	}
}

func TestDefaultConfigPathFallsBackWhenAppDirMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	got := defaultConfigPath(missing)
	userDir, err := os.UserConfigDir()
	if err != nil || userDir == "" {
		t.Skipf("no user config directory: %v", err)
	}
	want := filepath.Join(userDir, "DirectoryCleaner", "directory-cleaner.yaml")
	if got != want {
		t.Fatalf("defaultConfigPath(%q) = %q, want %q", missing, got, want)
	}
	if strings.Contains(got, "does-not-exist") {
		t.Fatalf("fallback must not reuse the read-only app directory: %q", got)
	}
}

func TestDefaultConfigPathWithoutAppDir(t *testing.T) {
	got := defaultConfigPath("")
	if got != "directory-cleaner.yaml" && !strings.HasSuffix(got, filepath.Join("DirectoryCleaner", "directory-cleaner.yaml")) {
		t.Fatalf("unexpected path for empty app dir: %q", got)
	}
}

func TestDirWritable(t *testing.T) {
	if !dirWritable(t.TempDir()) {
		t.Fatal("temporary directory should be writable")
	}
	if dirWritable(filepath.Join(t.TempDir(), "missing")) {
		t.Fatal("missing directory must not be reported writable")
	}
}
