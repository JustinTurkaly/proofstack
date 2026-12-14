"""Runtime for test scripts written by proofstack-pyhttp.

Each script builds one scenario with step() and expect() calls and ends
with done(), which prints the scenario's result as one JSON line. Vars come
from PROOFSTACK_VARS (a JSON object), which proofstack-pyhttp run sets from
the vars Proofstack passes. Standard library only.
"""

import http.client
import json
import os
import re
import sys
import time
import http.cookiejar
import urllib.error
import urllib.parse
import urllib.request

_VAR = re.compile(r"\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}")
_PATH = re.compile(r"\.([A-Za-z_][A-Za-z0-9_]*)|\[(\d+)\]")


def _vars():
    return json.loads(os.environ.get("PROOFSTACK_VARS") or "{}")


def _same(a, b):
    """JSON equality: types must match, so true is not 1, but 1.0 equals 1."""
    if isinstance(a, bool) or isinstance(b, bool):
        return type(a) is type(b) and a == b
    if isinstance(a, (int, float)) and isinstance(b, (int, float)):
        return a == b
    if isinstance(a, list) and isinstance(b, list):
        return len(a) == len(b) and all(_same(x, y) for x, y in zip(a, b))
    if isinstance(a, dict) and isinstance(b, dict):
        return a.keys() == b.keys() and all(_same(a[k], b[k]) for k in a)
    return type(a) is type(b) and a == b


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


# Each scenario's script runs in its own process, so cookies carry from step
# to step within a scenario, as Hurl does within a file, and no further.
_OPENER = urllib.request.build_opener(_NoRedirect, urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


class Missing(Exception):
    pass


def _json_path(doc, path):
    """Follows a simple JSONPath ($.a.b[0]) and raises Missing if it can't."""
    if not path.startswith("$"):
        raise Missing(path)
    rest, value = path[1:], doc
    while rest:
        m = _PATH.match(rest)
        if not m:
            raise Missing(path)
        key, index = m.group(1), m.group(2)
        try:
            value = value[key] if key is not None else value[int(index)]
        except (KeyError, IndexError, TypeError):
            raise Missing(path)
        rest = rest[m.end():]
    return value


class Scenario:
    def __init__(self, scenario_id, title):
        self.id, self.title = scenario_id, title
        self.vars = _vars()
        self.steps = []
        self.started = time.monotonic()

    def _fill(self, text):
        def one(m):
            if m.group(1) not in self.vars:
                raise KeyError(m.group(1))
            return self.vars[m.group(1)]
        return _VAR.sub(one, text)

    def _fill_json(self, value):
        if isinstance(value, str):
            return self._fill(value)
        if isinstance(value, list):
            return [self._fill_json(v) for v in value]
        if isinstance(value, dict):
            return {k: self._fill_json(v) for k, v in value.items()}
        return value

    def step(self, step_id, name, method, url, headers=(), query=(), json_body=None, text_body=None):
        self.steps.append({"id": step_id, "name": name, "method": method, "url": url,
                           "headers": list(headers), "query": list(query),
                           "json": json_body, "text": text_body, "expects": []})

    def expect(self, subject, op, value=None, name=None, path=None):
        self.steps[-1]["expects"].append({"subject": subject, "op": op, "value": value,
                                          "name": name, "path": path})

    def _send(self, st):
        url = self._fill(st["url"])
        if st["query"]:
            pairs = [(n, self._fill(v)) for n, v in st["query"]]
            url += ("&" if "?" in url else "?") + urllib.parse.urlencode(pairs)
        data = None
        headers = {n: self._fill(v) for n, v in st["headers"]}
        if st["json"] is not None:
            data = json.dumps(self._fill_json(st["json"])).encode()
            headers.setdefault("Content-Type", "application/json")
        elif st["text"] is not None:
            data = self._fill(st["text"]).encode()
        req = urllib.request.Request(url, data=data, method=st["method"], headers=headers)
        try:
            with _OPENER.open(req, timeout=30) as resp:
                return resp.status, resp.headers, resp.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as err:
            return err.code, err.headers, err.read().decode("utf-8", "replace")

    def _check(self, exp, status, headers, body):
        subject, op, want = exp["subject"], exp["op"], exp["value"]
        if subject == "status":
            actual = status
        elif subject == "header":
            actual = headers.get(exp["name"])
            if actual is None:
                return False, None
        elif subject == "text":
            actual = body
        else:  # json
            try:
                actual = _json_path(json.loads(body), exp["path"])
            except (ValueError, Missing):
                return False, None
        if op == "exists":
            return True, actual
        if op == "equals":
            return _same(actual, want), actual
        # contains: a substring of a string, or an item of an array
        if isinstance(actual, str):
            return isinstance(want, str) and want in actual, actual
        return isinstance(actual, list) and any(_same(item, want) for item in actual), actual

    def done(self):
        stopped = False
        out = []
        for st in self.steps:
            res = {"id": st["id"], "name": st["name"], "duration_ms": 0}
            out.append(res)
            if stopped:
                res["status"] = "skipped"
                continue
            began = time.monotonic()
            try:
                status, headers, body = self._send(st)
            except KeyError as err:
                res["status"], res["error"] = "errored", "no value for var %s" % err.args[0]
                stopped = True
                continue
            except (OSError, ValueError, http.client.HTTPException) as err:
                res["status"], res["error"] = "errored", str(err)
                stopped = True
                continue
            res["duration_ms"] = int((time.monotonic() - began) * 1000)
            res["response"] = {"status": status,
                               "headers": [{"name": n, "value": v} for n, v in headers.items()],
                               "body": body[:4096]}
            if len(body) > 4096:
                res["response"]["truncated"] = True
            checks = []
            for exp in st["expects"]:
                ok, actual = self._check(exp, status, headers, body)
                check = {"subject": exp["subject"], "op": exp["op"], "status": "passed" if ok else "failed"}
                for key in ("name", "path"):
                    if exp[key]:
                        check[key] = exp[key]
                if exp["value"] is not None:
                    check["expected"] = exp["value"]
                if actual is not None:
                    check["actual"] = actual
                checks.append(check)
            if checks:
                res["expects"] = checks
            res["status"] = "passed" if all(c["status"] == "passed" for c in checks) else "failed"
            stopped = res["status"] != "passed"
        statuses = [s["status"] for s in out]
        if "errored" in statuses:
            rolled = "errored"
        elif "failed" in statuses:
            rolled = "failed"
        elif "passed" in statuses:
            rolled = "passed"
        else:
            rolled = "skipped"
        print(json.dumps({"id": self.id, "title": self.title, "status": rolled,
                          "duration_ms": int((time.monotonic() - self.started) * 1000), "steps": out}))
        sys.exit(0 if rolled == "passed" else 1)
