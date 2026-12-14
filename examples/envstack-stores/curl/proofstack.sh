# proofstack.sh: the runtime every Proofstack curl test sources.
# Written by `proofstack emit --to curl`. Needs bash, curl and jq.
#
# Each step runs a request or a command, saves captures, checks what came
# back and prints one JSON line: its status, tries, time, each check's
# result and the response (or the command's exit code and output). `proofstack run` reads those lines into Run IR and masks
# secrets. Run a script by hand and the lines go to stdout, unmasked.
#
# Settings, all optional:
#   PROOFSTACK_VARS_JSON  a file holding one JSON object of variables
#   PROOFSTACK_VARS       a name=value file (default: vars.env next to this file)
#   PROOFSTACK_OUT        where the JSON lines go (default: stdout)
#   PROOFSTACK_MAX_BODY   largest response body kept, in bytes (default 16384)
#   PROOFSTACK_TIMEOUT    seconds a request or command may take (default 30;
#                         commands are cut off only where timeout(1) exists)

PS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PS_OUT="${PROOFSTACK_OUT:-/dev/stdout}"
PS_WORK="$(mktemp -d)"
trap 'rm -rf "$PS_WORK"' EXIT

for ps_tool in curl jq; do
	command -v "$ps_tool" >/dev/null 2>&1 || { echo "proofstack: $ps_tool is not installed" >&2; exit 3; }
done

# The variables live in a file, not the shell, so a large captured value
# never has to fit on a command line.
# Cookies carry from step to step within the scenario, as Hurl does within a
# file; every scenario's script starts with an empty jar.
PS_COOKIES="$PS_WORK/cookies.txt"
: >"$PS_COOKIES"
PS_VARS="$PS_WORK/vars.json"
if [ -n "${PROOFSTACK_VARS_JSON:-}" ]; then
	jq -ce 'type == "object"' "$PROOFSTACK_VARS_JSON" >/dev/null || { echo "proofstack: $PROOFSTACK_VARS_JSON is not a JSON object" >&2; exit 2; }
	cp "$PROOFSTACK_VARS_JSON" "$PS_VARS"
else
	echo '{}' >"$PS_VARS"
	ps_file="${PROOFSTACK_VARS:-$PS_DIR/vars.env}"
	if [ -f "$ps_file" ]; then
		jq -Rn '[inputs | select(test("^\\s*(#|$)") | not) | capture("^\\s*(?<k>[^=]+?)\\s*=\\s*(?<v>.*?)\\s*$")] | map({(.k): .v}) | add // {}' <"$ps_file" >"$PS_VARS" || exit 2
	fi
fi

ps_now_ms() {
	if [ -n "${EPOCHREALTIME:-}" ]; then
		local t="${EPOCHREALTIME/[.,]/}"
		echo $((t / 1000))
	else
		echo $(($(date +%s) * 1000))
	fi
}

# ps_fail records why a step could not finish; later calls in the step do nothing.
ps_fail() { [ -n "$PS_ERR" ] || PS_ERR="$1"; }

# ps_fill TEXT replaces {{name}} with the variable's value and prints the
# result; ps_fill_json does the same with values escaped to sit inside a JSON
# string. TEXT is taken as is, even when it starts with a dash. Both run in a
# subshell, so on failure the caller calls ps_fill_failed.
ps_fill() { ps_fill_as false "$1"; }
ps_fill_json() { ps_fill_as true "$1"; }
ps_fill_as() {
	jq -jn --arg s "$2" --argjson json "$1" --slurpfile v "$PS_VARS" '$v[0] as $v | $s | gsub("\\{\\{\\s*(?<k>[A-Za-z_][A-Za-z0-9_.-]*)\\s*\\}\\}"; if $v[.k] == null then error("variable \(.k) is not set") else ($v[.k] | tostring | if $json then tojson | .[1:-1] else . end) end)' 2>"$PS_STEP/fill.err"
}

ps_fill_failed() { ps_fail "$(sed -e 's/^jq: error[^:]*: //' "$PS_STEP/fill.err" | head -n 1)"; }

# ps_request METHOD URL [--header 'Name: value'] [--query 'name=value'] [--json BODY | --data BODY]
ps_request() {
	[ -z "$PS_ERR" ] || return 0
	local method="$1" url v q=""
	url="$(ps_fill "$2")" || { ps_fill_failed; return 0; }
	shift 2
	local how=(-X "$method")
	[ "$method" != HEAD ] || how=(--head) # -X HEAD would wait for a body that never comes
	local args=(-sS "${how[@]}" -D "$PS_STEP/headers" -o "$PS_STEP/body" -w '%{http_code} %{time_total}' --max-time "${PROOFSTACK_TIMEOUT:-30}" -b "$PS_COOKIES" -c "$PS_COOKIES")
	while [ $# -gt 1 ]; do
		# The dot keeps a body's last newline, which $(...) would drop.
		if [ "$1" = --json ]; then v="$(ps_fill_json "$2" && echo .)"; else v="$(ps_fill "$2" && echo .)"; fi || { ps_fill_failed; return 0; }
		v="${v%.}"
		case "$1" in
		--header) args+=(-H "$v") ;;
		--query) q="$q&$(jq -rn --arg kv "$v" '$kv | capture("^(?<k>[^=]*)=?(?<v>.*)$") | "\(.k | @uri)=\(.v | @uri)"')" ;;
		--json | --data)
			printf '%s' "$v" >"$PS_STEP/request"
			args+=(--data-binary "@$PS_STEP/request")
			;;
		esac
		shift 2
	done
	if [ -n "$q" ]; then
		case "$url" in *\?*) url="$url$q" ;; *) url="$url?${q#&}" ;; esac
	fi
	local out
	if ! out="$(curl "${args[@]}" "$url" 2>"$PS_STEP/curl.err")"; then
		ps_fail "$(head -n 1 "$PS_STEP/curl.err")"
		return 0
	fi
	[ "$method" != HEAD ] || : >"$PS_STEP/body" # --head writes the headers there too
	PS_HTTP_STATUS="${out%% *}"
	PS_DURATION_MS="$(jq -n --arg t "${out##* }" '$t | tonumber * 1000 | floor')"
	tr -d '\r' <"$PS_STEP/headers" | awk 'BEGIN{RS=""} {b=$0} END{print b}' |
		jq -Rn '[inputs | select(test(":")) | capture("^(?<name>[^:]+):\\s*(?<value>.*)$")]' >"$PS_STEP/headers.json"
	jq -n --argjson status "$PS_HTTP_STATUS" --argjson ms "$PS_DURATION_MS" --slurpfile h "$PS_STEP/headers.json" \
		--rawfile body "$PS_STEP/body" '{status: $status, headers: $h[0], body: $body, duration_ms: $ms}' >"$PS_STEP/response.json"
}

# ps_cli COMMAND [--arg ARG] [--env 'NAME=value'] [--dir DIR] runs a command
# with no input and records its exit code, stdout, stderr and time. Without
# --dir it runs where the script was started.
ps_cli() {
	[ -z "$PS_ERR" ] || return 0
	local cmd v dir="" args=() envs=() to=() start code=0
	cmd="$(ps_fill "$1" && echo .)" || { ps_fill_failed; return 0; }
	cmd="${cmd%.}"
	shift
	while [ $# -gt 1 ]; do
		v="$(ps_fill "$2" && echo .)" || { ps_fill_failed; return 0; }
		v="${v%.}"
		case "$1" in
		--arg) args+=("$v") ;;
		--env) envs+=("$v") ;;
		--dir) dir="$v" ;;
		esac
		shift 2
	done
	if [ -n "$dir" ] && [ ! -d "$dir" ]; then
		ps_fail "the folder $dir does not exist"
		return 0
	fi
	# Look a bare name up with the step's own env, so a PATH it sets counts.
	case "$cmd" in
	*/*) ;;
	*)
		if ! (for e in ${envs[@]+"${envs[@]}"}; do export "$e"; done; command -v -- "$cmd" >/dev/null 2>&1); then
			ps_fail "$cmd is not installed or not on PATH"
			return 0
		fi
		;;
	esac
	local limit="${PROOFSTACK_TIMEOUT:-30}"
	if command -v timeout >/dev/null 2>&1; then
		to=(timeout -k 5 "$limit")
	elif command -v gtimeout >/dev/null 2>&1; then # coreutils on macOS
		to=(gtimeout -k 5 "$limit")
	fi
	start="$(ps_now_ms)"
	(
		[ -z "$dir" ] || cd "$dir" || exit 125
		for e in ${envs[@]+"${envs[@]}"}; do export "$e"; done
		if [ "${#to[@]}" -gt 0 ]; then
			exec "${to[@]}" "$cmd" ${args[@]+"${args[@]}"}
		fi
		exec -- "$cmd" ${args[@]+"${args[@]}"}
	) </dev/null >"$PS_STEP/stdout" 2>"$PS_STEP/stderr" || code=$?
	# timeout exits 124 (137 after -k); a command can exit 124 by itself too,
	# so it counts as a timeout only when the time limit was reached.
	if [ "${#to[@]}" -gt 0 ] && { [ "$code" -eq 124 ] || [ "$code" -eq 137 ]; } &&
		[ $(($(ps_now_ms) - start)) -ge "$(awk -v s="$limit" 'BEGIN { printf "%d", s * 1000 - 50 }')" ]; then
		ps_fail "$cmd ran longer than $limit seconds"
	fi
	jq -n --argjson code "$code" --argjson ms "$(($(ps_now_ms) - start))" \
		--rawfile out "$PS_STEP/stdout" --rawfile err "$PS_STEP/stderr" \
		'{exit_code: $code, stdout: $out, stderr: $err, duration_ms: $ms}' >"$PS_STEP/response.json"
}

# ps_value SUBJECT ARG prints the jq program that reads a subject from the
# response: ARG is the header name, or the jq filter for a json subject. For
# a command, json and text read its stdout.
ps_value() {
	case "$1" in
	status) echo '.status' ;;
	header) echo "(\$arg | ascii_downcase) as \$n | [.headers[]? | select(.name | ascii_downcase == \$n) | .value] | first" ;;
	json) echo "((.body // .stdout) | try fromjson catch null) | try ($2) catch null" ;;
	text) echo '.body // .stdout' ;;
	duration) echo '.duration_ms' ;;
	exit_code) echo '.exit_code' ;;
	stdout) echo '.stdout' ;;
	stderr) echo '.stderr' ;;
	*) echo 'null' ;;
	esac
}

# ps_capture NAME SUBJECT ARG saves a value for later steps.
ps_capture() {
	[ -z "$PS_ERR" ] || return 0
	local got="$PS_STEP/capture.json"
	jq -c --arg arg "$3" "$(ps_value "$2" "$3")" "$PS_STEP/response.json" >"$got" || { ps_fail "capture $1 could not be read"; return 0; }
	if ! jq -e '. != null' "$got" >/dev/null; then
		ps_fail "capture $1 found nothing"
		return 0
	fi
	jq -c --arg k "$1" --slurpfile g "$got" '.[$k] = $g[0]' "$PS_VARS" >"$PS_VARS.new" && mv "$PS_VARS.new" "$PS_VARS"
	jq -c --arg k "$1" '{name: $k, value: (if type == "string" then . else tojson end)}' "$got" >>"$PS_STEP/captures"
}

# ps_expect [--not] SUBJECT ARG OP [VALUE] checks the response. VALUE is JSON.
ps_expect() {
	local not=false
	if [ "$1" = --not ]; then
		not=true
		shift
	fi
	if [ -n "$PS_ERR" ]; then
		echo '{"status":"skipped"}' >>"$PS_STEP/checks"
		return 0
	fi
	local want="${4:-null}"
	want="$(ps_fill_json "$want")" || { ps_fill_failed; echo '{"status":"skipped"}' >>"$PS_STEP/checks"; return 0; }
	jq -c --arg arg "$2" --arg op "$3" --argjson e "$want" --argjson not "$not" "
		def actual: $(ps_value "$1" "$2");
		def num: type == \"number\";
		def ok(\$a):
			if \$op == \"equals\" then \$a == \$e
			elif \$op == \"contains\" then (if (\$a | type) == \"string\" then (\$e | type) == \"string\" and (\$a | contains(\$e))
				elif (\$a | type) == \"array\" then any(\$a[]; . == \$e) else false end)
			elif \$op == \"matches\" then (\$a | type) == \"string\" and (\$a | test(\$e))
			elif \$op == \"exists\" then \$a != null
			elif \$op == \"count\" then (\$a | type) == \"array\" and (\$a | length) == \$e
			elif \$op == \"less_than\" then (\$a | num) and \$a < \$e
			elif \$op == \"greater_than\" then (\$a | num) and \$a > \$e
			elif \$op == \"at_least\" then (\$a | num) and \$a >= \$e
			elif \$op == \"at_most\" then (\$a | num) and \$a <= \$e
			elif \$op == \"starts_with\" then (\$a | type) == \"string\" and (\$a | startswith(\$e))
			elif \$op == \"ends_with\" then (\$a | type) == \"string\" and (\$a | endswith(\$e))
			elif \$op == \"is_empty\" then ((\$a | type) as \$t | [\"string\", \"array\", \"object\"] | index(\$t)) != null and (\$a | length) == 0
			elif \$op == \"is_type\" then
				if \$e == \"integer\" then (\$a | num) and \$a == (\$a | floor)
				elif \$e == \"float\" then (\$a | num) and \$a != (\$a | floor)
				elif \$e == \"collection\" then (\$a | type) == \"array\" or (\$a | type) == \"object\"
				else (\$a | type) == \$e end
			else false end;
		def sized: (type as \$t | [\"string\", \"array\", \"object\"] | index(\$t)) != null;
		# For count and is_empty the actual value is the size, as Hurl reports it.
		def shown(\$a): if (\$op == \"count\" or \$op == \"is_empty\") and (\$a | sized) then \$a | length else \$a end;
		actual as \$a | {status: (if ok(\$a) != \$not then \"passed\" else \"failed\" end), actual: shown(\$a)}
	" "$PS_STEP/response.json" >>"$PS_STEP/checks" 2>"$PS_STEP/check.err" ||
		{ echo '{"status":"failed","message":"the check could not run"}' >>"$PS_STEP/checks"; }
}

# ps_run FUNCTION STEP_ID [RETRIES] [INTERVAL_MS] runs a step, again up to
# RETRIES times while it fails, and prints its JSON line. It returns 1 when
# the step did not pass, so the scenario stops there.
ps_run() {
	local fn="$1" id="$2" retries="${3:-0}" interval="${4:-1000}" try=0 status start
	local max_body="${PROOFSTACK_MAX_BODY:-16384}"
	start="$(ps_now_ms)"
	while :; do
		try=$((try + 1))
		PS_STEP="$PS_WORK/$fn.$try" # not the step id, which could hold a path
		mkdir -p "$PS_STEP"
		: >"$PS_STEP/checks"
		: >"$PS_STEP/captures"
		echo 'null' >"$PS_STEP/response.json"
		PS_ERR=""
		cp "$PS_VARS" "$PS_STEP/vars.before"
		"$fn"
		if [ -n "$PS_ERR" ]; then
			status=errored
		elif jq -e -s 'all(.status == "passed")' "$PS_STEP/checks" >/dev/null; then
			status=passed
		else
			status=failed
		fi
		[ "$status" = passed ] || [ "$try" -gt "$retries" ] && break
		cp "$PS_STEP/vars.before" "$PS_VARS"
		sleep "$(jq -n --argjson ms "$interval" '$ms / 1000')"
	done
	jq -cn --arg id "$id" --arg status "$status" --argjson tries "$try" --argjson ms "$(($(ps_now_ms) - start))" \
		--arg error "$PS_ERR" --argjson max "$max_body" \
		--slurpfile checks "$PS_STEP/checks" --slurpfile captures "$PS_STEP/captures" --slurpfile r "$PS_STEP/response.json" '
		def cut($k): if (.[$k] | utf8bytelength) > $max then {($k): .[$k][0:$max], truncated: true} else {($k): .[$k]} end;
		{step: $id, status: $status, tries: $tries, duration_ms: $ms, expects: $checks, captures: $captures}
		+ (if $error == "" then {} else {error: $error} end)
		+ (if $r[0] == null then {}
			elif ($r[0] | has("exit_code")) then {response: ($r[0] | {exit_code} + cut("stdout") + cut("stderr"))}
			else {response: ($r[0] | {status, headers} + cut("body"))} end)' >>"$PS_OUT"
	[ "$status" = passed ]
}
