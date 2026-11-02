#!/usr/bin/env bash
# Install the implement E2E fixture as changes/e2e-smoke.
#
#   reset.sh          phase 1 open, the default
#   reset.sh done     every task ticked (implement should refuse)
#   reset.sh broken   a phase with no Docs: task (implement should refuse)
set -euo pipefail

variant="${1:-open}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
slug="e2e-smoke"
src="$root/test/e2e/implement/change"
dest="$root/changes/$slug"

case "$variant" in
	open) design="design.md" ;;
	done) design="design-all-done.md" ;;
	broken) design="design-bad-grammar.md" ;;
	*)
		echo "usage: $0 [open|done|broken]" >&2
		exit 2
		;;
esac

rm -rf "$dest" "$root/tmp/e2e"
mkdir -p "$dest"
cp "$src/proposal.md" "$dest/proposal.md"
cp "$src/$design" "$dest/design.md"

echo "installed changes/$slug from $design"
echo "next: ./good-vibes implement $slug --print"
