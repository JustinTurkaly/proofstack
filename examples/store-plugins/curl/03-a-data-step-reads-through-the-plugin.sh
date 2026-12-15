#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-3 A data step reads through the plugin
# plan: {"id":"SC-3","title":"A data step reads through the plugin","covers":["REQ-1","REQ-2"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-3.1 Insert Acme through the plugin and read it in a data step
# plan: {"id":"SC-3.1","kind":"cli","name":"Insert Acme through the plugin and read it in a data step","covers":["REQ-1","REQ-2"],"cli":{"command":"sh","args":["-c","rm -rf /tmp/store-plugins/data /tmp/store-plugins-read && cp -r examples/store-plugins/fixtures/read /tmp/store-plugins-read && echo '{\"protocol\":1,\"url\":\"jsonfile:///tmp/store-plugins/data\",\"path\":\"customers\",\"record\":{\"name\":\"Acme\",\"plan\":\"pro\"}}' | /tmp/store-plugins/bin/envstack-store-jsonfile insert >&2 && PATH=/tmp/store-plugins/bin:$PATH PROOFSTACK_VAR_docs_url=jsonfile:///tmp/store-plugins/data proofstack run -o /tmp/store-plugins-read.json /tmp/store-plugins-read >&2; jq '{status, steps: [.scenarios[0].steps[] | {id, status, query: .query.text, count: .query.row_count}]}' /tmp/store-plugins-read.json"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.status","op":"equals","value":"passed"},{"subject":"json","path":"$.steps[0].status","op":"equals","value":"passed"},{"subject":"json","path":"$.steps[0].query","op":"equals","value":"read through envstack-store-jsonfile at customers"},{"subject":"json","path":"$.steps[0].count","op":"equals","value":1},{"subject":"json","path":"$.steps[1].status","op":"equals","value":"passed"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'rm -rf /tmp/store-plugins/data /tmp/store-plugins-read && cp -r examples/store-plugins/fixtures/read /tmp/store-plugins-read && echo '\''{"protocol":1,"url":"jsonfile:///tmp/store-plugins/data","path":"customers","record":{"name":"Acme","plan":"pro"}}'\'' | /tmp/store-plugins/bin/envstack-store-jsonfile insert >&2 && PATH=/tmp/store-plugins/bin:$PATH PROOFSTACK_VAR_docs_url=jsonfile:///tmp/store-plugins/data proofstack run -o /tmp/store-plugins-read.json /tmp/store-plugins-read >&2; jq '\''{status, steps: [.scenarios[0].steps[] | {id, status, query: .query.text, count: .query.row_count}]}'\'' /tmp/store-plugins-read.json'
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.status' equals '"passed"'
	ps_expect json '.steps[0].status' equals '"passed"'
	ps_expect json '.steps[0].query' equals '"read through envstack-store-jsonfile at customers"'
	ps_expect json '.steps[0].count' equals '1'
	ps_expect json '.steps[1].status' equals '"passed"'
}

ps_run step_1 'SC-3.1' 0 0 || exit 1
