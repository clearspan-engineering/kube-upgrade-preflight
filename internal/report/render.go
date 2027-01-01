package report

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"

	"github.com/clearspan-engineering/kube-upgrade-preflight/internal/checker"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
	ansiCyan   = "\033[36m"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

func sanitizeTerminal(s string) string {
	clean := ansiEscapeRe.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(clean))
	for _, r := range clean {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func sanitizeMarkdown(s string) string {
	clean := sanitizeTerminal(s)
	clean = strings.ReplaceAll(clean, "`", "'")
	clean = strings.ReplaceAll(clean, "|", "\\|")
	return clean
}

func RenderTerminal(w io.Writer, rep checker.PreflightReport, noColor bool) {
	c := func(code, text string) string {
		if noColor {
			return text
		}
		return code + text + ansiReset
	}

	verdictColor := ansiGreen
	if rep.Verdict == checker.VerdictHold {
		verdictColor = ansiYellow
	} else if rep.Verdict == checker.VerdictBlocked {
		verdictColor = ansiRed
	}

	fmt.Fprintf(w, "\n%s\n", c(ansiBold+ansiCyan, "CLEARSPAN KUBE-UPGRADE-PREFLIGHT  v"+rep.ToolVersion))
	fmt.Fprintf(w, "%s\n\n", c(ansiDim, strings.Repeat("─", 74)))

	fmt.Fprintf(w, "  Target Scope:   %s (%s)\n", c(ansiBold, sanitizeTerminal(rep.ClusterName)), rep.Source)
	if rep.CurrentVersion != "" {
		fmt.Fprintf(w, "  Upgrade Path:   %s  ->  Kubernetes %s\n", sanitizeTerminal(rep.CurrentVersion), c(ansiBold, rep.TargetVersion))
	} else {
		fmt.Fprintf(w, "  Target Version: Kubernetes %s\n", c(ansiBold, rep.TargetVersion))
	}
	fmt.Fprintf(w, "  Scanned:        %d nodes · %d API objects\n", rep.NodeCount, rep.ResourcesCount)
	fmt.Fprintf(w, "  Verdict:        %s  (%d blockers · %d warnings)\n\n",
		c(ansiBold+verdictColor, string(rep.Verdict)), rep.BlockerCount, rep.WarningCount)

	fmt.Fprintf(w, "%s\n", c(ansiBold, fmt.Sprintf("PREFLIGHT CHECKS (%d)", len(rep.Findings))))
	fmt.Fprintf(w, "%s\n", c(ansiDim, strings.Repeat("─", 74)))

	if len(rep.Findings) == 0 {
		fmt.Fprintf(w, "  %s No upgrade blockers or warnings detected for Kubernetes %s.\n\n", c(ansiGreen, "✓"), rep.TargetVersion)
		return
	}

	for _, f := range rep.Findings {
		sevColor := ansiCyan
		if f.Severity == checker.SeverityBlocker {
			sevColor = ansiBold + ansiRed
		} else if f.Severity == checker.SeverityWarning {
			sevColor = ansiYellow
		}

		fmt.Fprintf(w, "\n  [%s] %s — %s\n",
			c(sevColor, fmt.Sprintf("%-7s", string(f.Severity))),
			c(ansiDim, f.ID),
			c(ansiBold, sanitizeTerminal(f.Title)),
		)
		fmt.Fprintf(w, "    %s\n", sanitizeTerminal(f.Detail))
		fmt.Fprintf(w, "    %s %s\n", c(ansiCyan, "Action:"), sanitizeTerminal(f.Remediation))
		if len(f.AffectedItems) > 0 {
			cleanItems := make([]string, len(f.AffectedItems))
			for i, item := range f.AffectedItems {
				cleanItems[i] = sanitizeTerminal(item)
			}
			fmt.Fprintf(w, "    %s %s\n", c(ansiDim, "Items:"), strings.Join(cleanItems, ", "))
		}
	}

	fmt.Fprintf(w, "\n%s\n\n", c(ansiDim, strings.Repeat("─", 74)))
}

func RenderMarkdown(w io.Writer, rep checker.PreflightReport) {
	fmt.Fprintf(w, "# Kubernetes Upgrade Preflight Report (Target: %s)\n\n", rep.TargetVersion)
	fmt.Fprintf(w, "- **Cluster / Scope:** `%s` (`%s`)\n", sanitizeMarkdown(rep.ClusterName), rep.Source)
	if rep.CurrentVersion != "" {
		fmt.Fprintf(w, "- **Current Control Plane:** `%s`\n", sanitizeMarkdown(rep.CurrentVersion))
	}
	fmt.Fprintf(w, "- **Verdict:** **%s** (%d blockers, %d warnings)\n", rep.Verdict, rep.BlockerCount, rep.WarningCount)
	fmt.Fprintf(w, "- **Generated:** %s by `kubectl-upgrade-preflight` v%s (Clearspan Engineering)\n\n", rep.GeneratedAt, rep.ToolVersion)

	if len(rep.Findings) == 0 {
		fmt.Fprintf(w, "All preflight checks passed. Cluster is ready for upgrade to Kubernetes **%s**.\n", rep.TargetVersion)
		return
	}

	fmt.Fprintf(w, "## Findings (%d)\n\n", len(rep.Findings))
	for _, f := range rep.Findings {
		fmt.Fprintf(w, "### [%s] %s — %s\n\n", f.Severity, f.ID, sanitizeMarkdown(f.Title))
		fmt.Fprintf(w, "- **Category:** %s\n", sanitizeMarkdown(f.Category))
		fmt.Fprintf(w, "- **Detail:** %s\n", sanitizeMarkdown(f.Detail))
		fmt.Fprintf(w, "- **Remediation:** %s\n", sanitizeMarkdown(f.Remediation))
		if len(f.AffectedItems) > 0 {
			clean := make([]string, len(f.AffectedItems))
			for i, item := range f.AffectedItems {
				clean[i] = sanitizeMarkdown(item)
			}
			fmt.Fprintf(w, "- **Affected:** `%s`\n", strings.Join(clean, "`, `"))
		}
		fmt.Fprintf(w, "\n")
	}
}

func RenderJSON(w io.Writer, rep checker.PreflightReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

func RenderGitHub(w io.Writer, rep checker.PreflightReport) {
	for _, f := range rep.Findings {
		level := "notice"
		if f.Severity == checker.SeverityBlocker {
			level = "error"
		} else if f.Severity == checker.SeverityWarning {
			level = "warning"
		}
		title := sanitizeTerminal(fmt.Sprintf("%s: %s", f.ID, f.Title))
		msg := sanitizeTerminal(fmt.Sprintf("%s Action: %s", f.Detail, f.Remediation))
		if len(f.AffectedItems) > 0 {
			msg += " Affected: " + sanitizeTerminal(strings.Join(f.AffectedItems, ", "))
		}
		fmt.Fprintf(w, "::%s title=%s::%s\n", level, title, msg)
	}
}

func RenderSARIF(w io.Writer, rep checker.PreflightReport) error {
	type sarifMsg struct {
		Text string `json:"text"`
	}
	type sarifRule struct {
		ID               string   `json:"id"`
		ShortDescription sarifMsg `json:"shortDescription"`
		Help             sarifMsg `json:"help"`
	}
	type sarifResult struct {
		RuleID  string   `json:"ruleId"`
		Level   string   `json:"level"`
		Message sarifMsg `json:"message"`
	}
	type sarifDriver struct {
		Name           string      `json:"name"`
		Version        string      `json:"version"`
		InformationURI string      `json:"informationUri"`
		Rules          []sarifRule `json:"rules"`
	}
	type sarifRun struct {
		Tool struct {
			Driver sarifDriver `json:"driver"`
		} `json:"tool"`
		Results []sarifResult `json:"results"`
	}
	type sarifDoc struct {
		Version string     `json:"version"`
		Schema  string     `json:"$schema"`
		Runs    []sarifRun `json:"runs"`
	}

	var rules []sarifRule
	var results []sarifResult
	seen := map[string]bool{}
	for _, f := range rep.Findings {
		if !seen[f.ID] {
			seen[f.ID] = true
			rules = append(rules, sarifRule{
				ID:               f.ID,
				ShortDescription: sarifMsg{Text: f.Category},
				Help:             sarifMsg{Text: f.Remediation},
			})
		}
		level := "note"
		if f.Severity == checker.SeverityBlocker {
			level = "error"
		} else if f.Severity == checker.SeverityWarning {
			level = "warning"
		}
		results = append(results, sarifResult{
			RuleID:  f.ID,
			Level:   level,
			Message: sarifMsg{Text: fmt.Sprintf("%s — %s Action: %s", f.Title, f.Detail, f.Remediation)},
		})
	}

	run := sarifRun{Results: results}
	run.Tool.Driver = sarifDriver{
		Name:           "kube-upgrade-preflight",
		Version:        rep.ToolVersion,
		InformationURI: "https://github.com/clearspan-engineering/kube-upgrade-preflight",
		Rules:          rules,
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(sarifDoc{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs:    []sarifRun{run},
	})
}
