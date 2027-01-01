package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIFlagsExitCodesAndExportSnapshot(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "kubectl-upgrade-preflight") {
		t.Fatalf("unexpected --version: code=%d out=%q", code, stdout.String())
	}

	stderr.Reset()
	if code := run([]string{"--demo", "--manifests", "."}, &stdout, &stderr); code != 1 {
		t.Fatalf("expected exit 1 for mutually exclusive modes, got %d", code)
	}

	outPath := filepath.Join(t.TempDir(), "report.md")
	snapPath := filepath.Join(t.TempDir(), "exported.json")
	stdout.Reset()
	stderr.Reset()
	code := run([]string{"--demo", "--target", "1.32", "--format", "markdown", "--output", outPath, "--export-snapshot", snapPath, "--fail-on-block"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2 on BLOCKED with --fail-on-block, got %d (stderr=%q)", code, stderr.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil || !strings.Contains(string(data), "BLOCKED") {
		t.Fatalf("expected flushed markdown report before exit 2, err=%v len=%d", err, len(data))
	}
	info, _ := os.Stat(outPath)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("expected 0600 output permissions, got %o", info.Mode().Perm())
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("expected exported snapshot JSON: %v", err)
	}
}
