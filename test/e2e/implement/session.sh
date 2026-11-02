#!/usr/bin/env bash
# Install the implement E2E fixture and start one interactive session.
# Extra arguments go to `good-vibes implement`, for example:
#   ./test/e2e/implement/session.sh --print
#   ./test/e2e/implement/session.sh --harness claude
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/../../.." && pwd)"

"$here/reset.sh" open >/dev/null
cd "$root"
exec go run ./cmd/good-vibes implement e2e-smoke "$@"
