#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A fetched file with the wrong checksum is refused
# plan: {"id":"SC-3","title":"A fetched file with the wrong checksum is refused","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Bring the stack up from a mirror with a fake WireMock jar
# plan: {"id":"SC-3.1","kind":"cli","name":"Bring the stack up from a mirror with a fake WireMock jar","cli":{"command":"bash","args":["-c","m=$(mktemp -d); c=$(mktemp -d); echo 'not the real jar' > \"$m/wiremock-standalone-3.9.1.jar\"; ENVSTACK_FETCH_MIRROR=\"$m\" ENVSTACK_CACHE=\"$c\" envstack up --driver native --file examples/envstack-recipes/stack/envstack.yaml >\"$m/out\" 2>&1; echo \"exit=$? files_left=$(find \"$c\" -type f ! -name .lock | wc -l)\"; cat \"$m/out\""]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"exit=3 files_left=0"},{"subject":"stdout","op":"contains","value":"doesn't match its pinned checksum: want sha256:723a880d50d3b0a145af0df07e578c2cb85e77feb2231e6991c9a1366926912c, got sha256:"},{"subject":"stdout","op":"contains","value":"the file was deleted"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'm=$(mktemp -d); c=$(mktemp -d); echo '\''not the real jar'\'' > "$m/wiremock-standalone-3.9.1.jar"; ENVSTACK_FETCH_MIRROR="$m" ENVSTACK_CACHE="$c" envstack up --driver native --file examples/envstack-recipes/stack/envstack.yaml >"$m/out" 2>&1; echo "exit=$? files_left=$(find "$c" -type f ! -name .lock | wc -l)"; cat "$m/out"'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"exit=3 files_left=0"'
	ps_expect stdout '' contains '"doesn'\''t match its pinned checksum: want sha256:723a880d50d3b0a145af0df07e578c2cb85e77feb2231e6991c9a1366926912c, got sha256:"'
	ps_expect stdout '' contains '"the file was deleted"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
