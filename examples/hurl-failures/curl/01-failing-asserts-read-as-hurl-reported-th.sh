#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-1 Failing asserts read as Hurl reported them
# plan: {"id":"SC-1","title":"Failing asserts read as Hurl reported them","covers":["REQ-1"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-1.1 Run the fixture's three failing asserts
# plan: {"id":"SC-1.1","kind":"cli","name":"Run the fixture's three failing asserts","cli":{"command":"proofstack","args":["run","-o","/tmp/hurl-failures-run.json","--html","/tmp/hurl-failures-evidence.html","examples/hurl-failures/fixture"]},"expect":[{"subject":"exit_code","op":"equals","value":1},{"subject":"stdout","op":"contains","value":"jsonpath \"$.error[?(@.message)].message\" includes \"missing bearer token\""},{"subject":"stdout","op":"contains","value":"expected: include string <missing bearer token>"},{"subject":"stdout","op":"contains","value":"native native","not":true}]}
step_1() {
	ps_cli 'proofstack' \
		--arg 'run' \
		--arg '-o' \
		--arg '/tmp/hurl-failures-run.json' \
		--arg '--html' \
		--arg '/tmp/hurl-failures-evidence.html' \
		--arg 'examples/hurl-failures/fixture'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '1'
	ps_expect stdout '' contains '"jsonpath \"$.error[?(@.message)].message\" includes \"missing bearer token\""'
	ps_expect stdout '' contains '"expected: include string <missing bearer token>"'
	ps_expect --not stdout '' contains '"native native"'
}

# step: SC-1.2 Find each assert on the evidence page
# plan: {"id":"SC-1.2","kind":"cli","name":"Find each assert on the evidence page","cli":{"command":"sh","args":["-c","grep -o -e 'includes &#34;missing bearer token&#34;' -e 'expected: include string &lt;missing bearer token&gt;' -e 'expected: starts with string &lt;token&gt;' -e 'count == 2' -e 'invalid filter input type' /tmp/hurl-failures-evidence.html | sort -u"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"stdout","op":"contains","value":"expected: include string &lt;missing bearer token&gt;"},{"subject":"stdout","op":"contains","value":"expected: starts with string &lt;token&gt;"},{"subject":"stdout","op":"contains","value":"count == 2"},{"subject":"stdout","op":"contains","value":"invalid filter input type"}]}
step_2() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'grep -o -e '\''includes &#34;missing bearer token&#34;'\'' -e '\''expected: include string &lt;missing bearer token&gt;'\'' -e '\''expected: starts with string &lt;token&gt;'\'' -e '\''count == 2'\'' -e '\''invalid filter input type'\'' /tmp/hurl-failures-evidence.html | sort -u'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect stdout '' contains '"expected: include string &lt;missing bearer token&gt;"'
	ps_expect stdout '' contains '"expected: starts with string &lt;token&gt;"'
	ps_expect stdout '' contains '"count == 2"'
	ps_expect stdout '' contains '"invalid filter input type"'
}

ps_run step_1 'SC-1.1' 0 0 || exit 1
ps_run step_2 'SC-1.2' 0 0 || exit 1
