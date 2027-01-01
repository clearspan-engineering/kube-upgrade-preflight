package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/checker"
	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/kube"
)

func TestRenderFormatsAndSanitization(t *testing.T) {
	snap := kube.DemoSnapshot()
	snap.ClusterName = "prod\x1b[31m-evil`cluster\n"
	target, _ := kube.ParseVersion("1.32")
	rep := checker.Run(snap, target, "0.2.0-test")

	var term bytes.Buffer
	RenderTerminal(&term, rep, true)
	if strings.Contains(term.String(), "\x1b[") {
		t.Errorf("terminal output with noColor=true must strip ANSI escape codes")
	}

	var md bytes.Buffer
	RenderMarkdown(&md, rep)
	if strings.Contains(md.String(), "evil`cluster") {
		t.Errorf("markdown output must neutralize backticks in untrusted names")
	}

	var js bytes.Buffer
	if err := RenderJSON(&js, rep); err != nil {
		t.Fatalf("RenderJSON err: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(js.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if parsed["schemaVersion"] != checker.ReportSchemaVersion {
		t.Errorf("expected schemaVersion %q, got %v", checker.ReportSchemaVersion, parsed["schemaVersion"])
	}

	var gh bytes.Buffer
	RenderGitHub(&gh, rep)
	if !strings.Contains(gh.String(), "::error title=") {
		t.Errorf("expected GitHub Actions ::error annotations, got %q", gh.String())
	}

	var sarif bytes.Buffer
	if err := RenderSARIF(&sarif, rep); err != nil {
		t.Fatalf("RenderSARIF err: %v", err)
	}
	if !strings.Contains(sarif.String(), `"version": "2.1.0"`) {
		t.Errorf("expected SARIF 2.1.0 output")
	}
}
