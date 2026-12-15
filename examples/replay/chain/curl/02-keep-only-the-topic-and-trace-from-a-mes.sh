#!/usr/bin/env bash
# Proofstack curl test, written by `proofstack emit --to curl`.
# Each "# plan:" line is the step as Plan IR. Change the plan and emit again
# rather than editing this file: `proofstack read` refuses a changed script.

# scenario: SC-2 Keep only the topic and trace from a message
# plan: {"id":"SC-2","title":"Keep only the topic and trace from a message","covers":["REQ-2","REQ-3"],"steps":null}
source "$(dirname "${BASH_SOURCE[0]}")/proofstack.sh"

# step: SC-2.1 Read the kitchen's message request
# plan: {"id":"SC-2.1","kind":"cli","name":"Read the kitchen's message request","cli":{"command":"sh","args":["-c","jq -cn --slurpfile k /tmp/chain-run/.proofstack/replay/kitchen.json --slurpfile o /tmp/chain-run/.proofstack/replay/orders.json '([$k[0].requests[] | select(.kind == \"message\")][0]) as $m | {entry: $m.entry, topic: $m.topic, same_trace: ($m.trace_id == ([$o[0].requests[] | select(.path == \"/orders\")][0].trace_id)), keys: ($m | keys | join(\",\"))}'"]},"expect":[{"subject":"exit_code","op":"equals","value":0},{"subject":"json","path":"$.entry","op":"equals","value":"main.(*kitchen).handle"},{"subject":"json","path":"$.topic","op":"ends_with","value":"/tea-orders"},{"subject":"json","path":"$.same_trace","op":"equals","value":true},{"subject":"json","path":"$.keys","op":"equals","value":"duration_ms,entry,kind,method,path,seq,started_at,stops,topic,trace_id"}]}
step_1() {
	ps_cli 'sh' \
		--arg '-c' \
		--arg 'jq -cn --slurpfile k /tmp/chain-run/.proofstack/replay/kitchen.json --slurpfile o /tmp/chain-run/.proofstack/replay/orders.json '\''([$k[0].requests[] | select(.kind == "message")][0]) as $m | {entry: $m.entry, topic: $m.topic, same_trace: ($m.trace_id == ([$o[0].requests[] | select(.path == "/orders")][0].trace_id)), keys: ($m | keys | join(","))}'\'''
	[ "${1:-}" != request ] || return 0
	ps_expect exit_code '' equals '0'
	ps_expect json '.entry' equals '"main.(*kitchen).handle"'
	ps_expect json '.topic' ends_with '"/tea-orders"'
	ps_expect json '.same_trace' equals 'true'
	ps_expect json '.keys' equals '"duration_ms,entry,kind,method,path,seq,started_at,stops,topic,trace_id"'
}

ps_run step_1 'SC-2.1' 0 0 || exit 1
