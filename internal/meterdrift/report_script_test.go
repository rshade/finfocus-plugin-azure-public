package meterdrift_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fakeGHScript = `#!/usr/bin/env bash
set -euo pipefail

LOG_FILE="${FAKE_GH_LOG:?}"
printf '%s\n' "$*" >> "$LOG_FILE"

if [ -n "${FAKE_GH_FAIL_CMD:-}" ]; then
  case "$*" in
    ${FAKE_GH_FAIL_CMD}*)
      echo "simulated gh failure: $*" >&2
      exit 1
      ;;
  esac
fi

cmd="${1:-}"
sub="${2:-}"

if [ "$cmd" = "label" ] && [ "$sub" = "create" ]; then
  exit 0
fi

if [ "$cmd" = "issue" ] && [ "$sub" = "list" ]; then
  cat "${FAKE_GH_LIST_JSON:?}"
  exit 0
fi

if [ "$cmd" = "issue" ] && { [ "$sub" = "create" ] || [ "$sub" = "edit" ]; }; then
  shift 2
  body_file=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --body-file)
        body_file="$2"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  if [ -z "$body_file" ]; then
    echo "expected --body-file" >&2
    exit 2
  fi
  cp "$body_file" "${FAKE_GH_CAPTURED_BODY:?}"
  exit 0
fi

echo "unexpected gh args: $*" >&2
exit 1
`

func runReportScript(
	t *testing.T,
	reportContent string,
	listJSON string,
	failCmd string,
) (string, string, error) {
	t.Helper()

	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	fakeGH := filepath.Join(binDir, "gh")
	if err := os.WriteFile(fakeGH, []byte(fakeGHScript), 0o755); err != nil {
		t.Fatalf("WriteFile(gh) error = %v", err)
	}

	reportPath := filepath.Join(dir, "report.md")
	if err := os.WriteFile(reportPath, []byte(reportContent), 0o600); err != nil {
		t.Fatalf("WriteFile(report) error = %v", err)
	}
	listPath := filepath.Join(dir, "list.json")
	if err := os.WriteFile(listPath, []byte(listJSON), 0o600); err != nil {
		t.Fatalf("WriteFile(list.json) error = %v", err)
	}
	logPath := filepath.Join(dir, "gh.log")
	capturedBodyPath := filepath.Join(dir, "captured.md")

	scriptPath := filepath.Join("..", "..", "scripts", "report-meter-drift.sh")
	cmd := exec.Command("bash", scriptPath, reportPath)
	cmd.Env = append(os.Environ(),
		"PATH="+binDir+":"+os.Getenv("PATH"),
		"GITHUB_REPOSITORY=rshade/finfocus-plugin-azure-public",
		"FAKE_GH_LOG="+logPath,
		"FAKE_GH_LIST_JSON="+listPath,
		"FAKE_GH_CAPTURED_BODY="+capturedBodyPath,
		"FAKE_GH_FAIL_CMD="+failCmd,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		logBytes, _ := os.ReadFile(logPath)
		return string(logBytes), string(out), err
	}
	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile(log) error = %v", err)
	}
	bodyBytes, _ := os.ReadFile(capturedBodyPath)
	return string(logBytes), string(bodyBytes), nil
}

func TestReportMeterDriftScript_CreateUpdateNoopFailAndSpecialChars(t *testing.T) {
	t.Parallel()

	t.Run("creates issue when none exists", func(t *testing.T) {
		t.Parallel()
		report := "# Azure Meter Drift Report\n\n## Missing\n\n| Case |\n"
		ghLog, captured, err := runReportScript(t, report, `[]`, "")
		if err != nil {
			t.Fatalf("script failed: %v\noutput:\n%s", err, captured)
		}
		if !strings.Contains(ghLog, "label create meter-drift") {
			t.Errorf("expected gh label create, log:\n%s", ghLog)
		}
		if !strings.Contains(ghLog, "issue list") || !strings.Contains(ghLog, "--label meter-drift") ||
			!strings.Contains(ghLog, "--state open") {
			t.Errorf("expected gh issue list of open issues by --label meter-drift, log:\n%s", ghLog)
		}
		if strings.Contains(ghLog, "--search") {
			t.Errorf("must not use --search, log:\n%s", ghLog)
		}
		if !strings.Contains(ghLog, "issue create") || !strings.Contains(ghLog, "--body-file") {
			t.Errorf("expected gh issue create --body-file, log:\n%s", ghLog)
		}
		if captured != report {
			t.Errorf("captured body = %q, want %q", captured, report)
		}
	})

	t.Run("updates existing issue when body changed", func(t *testing.T) {
		t.Parallel()
		report := "# Azure Meter Drift Report\n\nnew drift\n"
		listJSON := `[{"number": 42, "body": "# Azure Meter Drift Report\n\nold drift\n"}]`
		ghLog, captured, err := runReportScript(t, report, listJSON, "")
		if err != nil {
			t.Fatalf("script failed: %v\noutput:\n%s", err, captured)
		}
		if !strings.Contains(ghLog, "issue edit 42") || !strings.Contains(ghLog, "--body-file") {
			t.Errorf("expected gh issue edit 42 --body-file, log:\n%s", ghLog)
		}
		if strings.Contains(ghLog, "issue create") {
			t.Errorf("must not create a second issue, log:\n%s", ghLog)
		}
		if captured != report {
			t.Errorf("captured body = %q, want %q", captured, report)
		}
	})

	t.Run("leaves identical body alone", func(t *testing.T) {
		t.Parallel()
		report := "# Azure Meter Drift Report\n\nsame body\n"
		listJSON := `[{"number": 42, "body": "# Azure Meter Drift Report\n\nsame body\n"}]`
		ghLog, captured, err := runReportScript(t, report, listJSON, "")
		if err != nil {
			t.Fatalf("script failed: %v\noutput:\n%s", err, captured)
		}
		if strings.Contains(ghLog, "issue edit") || strings.Contains(ghLog, "issue create") {
			t.Errorf("expected no edit or create when body unchanged, log:\n%s", ghLog)
		}
		if captured != "" {
			t.Errorf("expected no captured body write, got %q", captured)
		}
	})

	t.Run("fails when gh fails", func(t *testing.T) {
		t.Parallel()
		for _, failCmd := range []string{"label create", "issue list", "issue create", "issue edit"} {
			listJSON := `[]`
			if failCmd == "issue edit" {
				listJSON = `[{"number": 7, "body": "old"}]`
			}
			_, _, err := runReportScript(t, "new report\n", listJSON, failCmd)
			if err == nil {
				t.Errorf("expected failure when gh %q fails, got nil", failCmd)
			}
		}
	})

	t.Run("special characters arrive unchanged", func(t *testing.T) {
		t.Parallel()
		report := "# Report\n\n`uname -a` $(echo injected) $HOME \"double\" 'single' a\\b | pipe\n"
		ghLog, captured, err := runReportScript(t, report, `[]`, "")
		if err != nil {
			t.Fatalf("script failed: %v\noutput:\n%s", err, captured)
		}
		if !strings.Contains(ghLog, "issue create") {
			t.Errorf("expected issue create, log:\n%s", ghLog)
		}
		if captured != report {
			t.Errorf("captured body = %q, want exact %q", captured, report)
		}
	})
}
