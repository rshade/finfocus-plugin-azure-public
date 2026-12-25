#!/usr/bin/env bash
# Open or update the single open meter-drift issue for GITHUB_REPOSITORY from
# a Markdown report file. Never expands report contents in the shell.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 REPORT" >&2
  exit 2
fi

REPORT="$1"
if [ ! -f "$REPORT" ] || [ ! -r "$REPORT" ]; then
  echo "report file not readable: $REPORT" >&2
  exit 2
fi

if [ -z "${GITHUB_REPOSITORY:-}" ]; then
  echo "GITHUB_REPOSITORY is required" >&2
  exit 2
fi

LABEL="meter-drift"
TITLE="Azure retail meter drift detected"

gh label create "$LABEL" \
  --repo "$GITHUB_REPOSITORY" \
  --description "Scheduled check found Azure Retail Prices meter drift" \
  --color "d73a4a" \
  --force >/dev/null

issues_file="$(mktemp)"
trap 'rm -f "$issues_file"' EXIT

gh issue list \
  --repo "$GITHUB_REPOSITORY" \
  --state open \
  --label "$LABEL" \
  --json number,body \
  --limit 100 > "$issues_file"

decision="$(python3 - "$REPORT" "$issues_file" <<'PY'
import json
import pathlib
import sys

report_path = pathlib.Path(sys.argv[1])
issues_path = pathlib.Path(sys.argv[2])
report_text = report_path.read_text(encoding="utf-8")
issues = json.loads(issues_path.read_text(encoding="utf-8"))

if not issues:
    print("create")
    sys.exit(0)

issues.sort(key=lambda item: int(item["number"]))
issue = issues[0]
number = int(issue["number"])
existing = (issue.get("body") or "").replace("\r\n", "\n").rstrip("\n")
incoming = report_text.replace("\r\n", "\n").rstrip("\n")

if existing == incoming:
    print(f"unchanged {number}")
else:
    print(f"edit {number}")
PY
)"

read -r action issue_number <<< "$decision"

case "$action" in
  create)
    gh issue create \
      --repo "$GITHUB_REPOSITORY" \
      --title "$TITLE" \
      --label "$LABEL" \
      --body-file "$REPORT"
    ;;
  edit)
    gh issue edit "$issue_number" \
      --repo "$GITHUB_REPOSITORY" \
      --body-file "$REPORT"
    ;;
  unchanged)
    echo "Issue #${issue_number} already matches report; no update needed."
    ;;
  *)
    echo "unexpected decision: $decision" >&2
    exit 1
    ;;
esac
