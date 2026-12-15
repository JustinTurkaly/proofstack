#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-6 The plan and evidence pages publish on main, with a preview per PR
# plan: {"id":"SC-6","title":"The plan and evidence pages publish on main, with a preview per PR","covers":["REQ-6"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-6.1 Read which pages the Pages workflow publishes, and when
# plan: {"id":"SC-6.1","kind":"cli","name":"Read which pages the Pages workflow publishes, and when","cli":{"command":"bash","args":["-c","set -o pipefail; grep -c 'examples/envstack-' .github/workflows/cloudflare.yml | awk '{ print ($1 >= 10) ? \"many\" : \"few\" }'; grep -Ec '^  (push|pull_request):' .github/workflows/cloudflare.yml"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"equals","value":"many\n2\n"}]}
step_1() {
	ps_cli 'bash' \
		--arg '-c' \
		--arg 'set -o pipefail; grep -c '\''examples/envstack-'\'' .github/workflows/cloudflare.yml | awk '\''{ print ($1 >= 10) ? "many" : "few" }'\''; grep -Ec '\''^  (push|pull_request):'\'' .github/workflows/cloudflare.yml'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' equals '"many\n2\n"'
}

ps_run step_1 'SC-6.1' 0 0 || exit 1
