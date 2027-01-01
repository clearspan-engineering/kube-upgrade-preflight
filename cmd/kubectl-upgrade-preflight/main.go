package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/checker"
	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/kube"
	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/report"
)

// version can be overridden at build time via -ldflags "-X main.version=0.2.0".
var version = "0.2.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kubectl-upgrade-preflight", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		demoMode       bool
		manifestsDir   string
		snapshotPath   string
		exportSnapshot string
		kubeContext    string
		kubeconfig     string
		targetStr      string
		format         string
		outputPath     string
		noColor        bool
		failOnBlock    bool
		failOnHold     bool
		timeoutSec     int
		showVersion    bool
	)

	fs.Usage = func() {
		fmt.Fprintf(stderr, `kubectl-upgrade-preflight v%s — Read-only Kubernetes Upgrade Preflight & GitOps CI Gate

Usage:
  kubectl-upgrade-preflight [flags]

Examples:
  kubectl-upgrade-preflight --demo --target 1.32
  kubectl-upgrade-preflight --manifests ./k8s --target 1.32 --format github --fail-on-block
  kubectl-upgrade-preflight --context prod-eks --target 1.32 --export-snapshot prod-snap.json
  kubectl-upgrade-preflight --snapshot prod-snap.json --target 1.33 --format sarif --output preflight.sarif

Exit Codes:
  0  Upgrade check passed (or gate flag not triggered)
  1  Invalid flags, collection failure, or I/O error
  2  Upgrade gate failed (--fail-on-block on BLOCKED, or --fail-on-hold on HOLD/BLOCKED)

Flags:
`, version)
		fs.PrintDefaults()
	}

	fs.BoolVar(&demoMode, "demo", false, "Run against built-in EKS 1.30 -> 1.32 upgrade preflight fixture")
	fs.StringVar(&manifestsDir, "manifests", "", "Recursively scan a local GitOps YAML directory for removed/deprecated APIs, blocking PDBs, and single-replica workloads")
	fs.StringVar(&snapshotPath, "snapshot", "", "Analyze an offline JSON cluster snapshot")
	fs.StringVar(&exportSnapshot, "export-snapshot", "", "Optional path to save the collected Snapshot JSON (mode 0600) for air-gapped handoff")
	fs.StringVar(&kubeContext, "context", "", "Kubernetes context to inspect (live mode)")
	fs.StringVar(&kubeconfig, "kubeconfig", "", "Path to kubeconfig (live mode)")
	fs.StringVar(&targetStr, "target", "1.32", "Target Kubernetes minor version (e.g. 1.31, 1.32, 1.33)")
	fs.StringVar(&targetStr, "t", "1.32", "Shorthand for --target")
	fs.StringVar(&format, "format", "terminal", "Output format: terminal | markdown | json | sarif | github")
	fs.StringVar(&format, "f", "terminal", "Shorthand for --format")
	fs.StringVar(&outputPath, "output", "", "Optional output file path (mode 0600)")
	fs.StringVar(&outputPath, "o", "", "Shorthand for --output")
	fs.BoolVar(&noColor, "no-color", false, "Disable ANSI colors in terminal output (also honors NO_COLOR and non-TTY stdout)")
	fs.BoolVar(&failOnBlock, "fail-on-block", false, "Exit with code 2 if verdict is BLOCKED (ideal for CI/CD gates)")
	fs.BoolVar(&failOnHold, "fail-on-hold", false, "Exit with code 2 if verdict is HOLD or BLOCKED")
	fs.IntVar(&timeoutSec, "timeout", 30, "Timeout in seconds for live kubectl collection")
	fs.BoolVar(&showVersion, "version", false, "Print version and exit")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	if showVersion {
		fmt.Fprintf(stdout, "kubectl-upgrade-preflight v%s\n", version)
		return 0
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unexpected positional arguments: %v\n", fs.Args())
		return 1
	}
	modeCount := 0
	if demoMode {
		modeCount++
	}
	if manifestsDir != "" {
		modeCount++
	}
	if snapshotPath != "" {
		modeCount++
	}
	if modeCount > 1 {
		fmt.Fprintf(stderr, "error: --demo, --manifests, and --snapshot are mutually exclusive\n")
		return 1
	}
	if timeoutSec <= 0 {
		fmt.Fprintf(stderr, "error: --timeout must be greater than 0 (got %d)\n", timeoutSec)
		return 1
	}

	normFormat := strings.ToLower(strings.TrimSpace(format))
	switch normFormat {
	case "terminal", "text", "markdown", "md", "json", "sarif", "github":
	default:
		fmt.Fprintf(stderr, "error: unsupported format %q (expected terminal, markdown, json, sarif, or github)\n", format)
		return 1
	}

	targetVer, err := kube.ParseVersion(targetStr)
	if err != nil {
		fmt.Fprintf(stderr, "error: invalid --target version %q: %v\n", targetStr, err)
		return 1
	}

	var snap *kube.Snapshot
	switch {
	case demoMode:
		snap = kube.DemoSnapshot()
	case manifestsDir != "":
		snap, err = kube.ScanManifestDir(manifestsDir)
	case snapshotPath != "":
		snap, err = kube.LoadSnapshotFile(snapshotPath)
	default:
		snap, err = kube.CollectLive(context.Background(), kube.CollectOptions{
			Context:    kubeContext,
			Kubeconfig: kubeconfig,
			Timeout:    time.Duration(timeoutSec) * time.Second,
		})
	}

	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		fmt.Fprintf(stderr, "hint: run with --demo, --manifests ./k8s, or --snapshot cluster.json.\n")
		return 1
	}

	if exportSnapshot != "" {
		if err := kube.SaveSnapshotFile(exportSnapshot, snap); err != nil {
			fmt.Fprintf(stderr, "error exporting snapshot to %q: %v\n", exportSnapshot, err)
			return 1
		}
		fmt.Fprintf(stderr, "Exported snapshot to %s\n", exportSnapshot)
	}

	rep := checker.Run(snap, targetVer, version)

	effectiveNoColor := noColor || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
	var out io.Writer = stdout
	var outFile *os.File
	if outputPath != "" {
		outFile, err = os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			fmt.Fprintf(stderr, "error creating output file %q: %v\n", outputPath, err)
			return 1
		}
		out = outFile
		effectiveNoColor = true
	} else if f, ok := stdout.(*os.File); ok {
		if info, statErr := f.Stat(); statErr == nil && (info.Mode()&os.ModeCharDevice) == 0 {
			effectiveNoColor = true
		}
	}

	var renderErr error
	switch normFormat {
	case "terminal", "text":
		report.RenderTerminal(out, rep, effectiveNoColor)
	case "markdown", "md":
		report.RenderMarkdown(out, rep)
	case "json":
		renderErr = report.RenderJSON(out, rep)
	case "sarif":
		renderErr = report.RenderSARIF(out, rep)
	case "github":
		report.RenderGitHub(out, rep)
	}

	if outFile != nil {
		closeErr := outFile.Close()
		if renderErr == nil && closeErr != nil {
			renderErr = closeErr
		}
	}
	if renderErr != nil {
		fmt.Fprintf(stderr, "error writing %s report: %v\n", normFormat, renderErr)
		return 1
	}

	if outputPath != "" {
		fmt.Fprintf(stderr, "Wrote %s preflight report to %s (verdict: %s)\n", normFormat, outputPath, rep.Verdict)
	}

	if failOnBlock && rep.Verdict == checker.VerdictBlocked {
		return 2
	}
	if failOnHold && (rep.Verdict == checker.VerdictHold || rep.Verdict == checker.VerdictBlocked) {
		return 2
	}
	return 0
}
