package main

import "html/template"

const style = `<style>
*{box-sizing:border-box}
body{margin:0;background:#0B0D11;color:#E6E8EB;font:13px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;padding:32px}
.mono,code,pre{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
.muted{color:#9AA3AF}
a{color:#79C0FF;text-decoration:none}a:hover{text-decoration:underline}
.win{max-width:1180px;margin:0 auto;border-radius:12px;background:#161A21;border:1px solid #2A313C;box-shadow:0 30px 80px rgba(0,0,0,.55);overflow:hidden}
.bar{display:flex;align-items:center;gap:8px;padding:10px 14px;background:#1C2129;border-bottom:1px solid #2A313C}
.dot{width:12px;height:12px;border-radius:50%}.r{background:#FF5F57}.y{background:#FEBC2E}.g{background:#28C840}
.bar .t{flex:1;text-align:center;color:#9AA3AF;font-size:12px}
.body{padding:22px 24px}
h1{margin:0 0 4px;font-size:20px;font-weight:600}
h2{margin:0 0 8px;font-size:14px;font-weight:600}
.flow{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:16px 0 4px;color:#9AA3AF;font-size:12px}
.flow b{color:#E6E8EB;font-weight:600;padding:3px 10px;border:1px solid #2A313C;border-radius:999px;background:#1C2129}
table{width:100%;border-collapse:collapse;margin-top:18px}
th{text-align:left;font-weight:500;color:#9AA3AF;font-size:12px;padding:8px 10px;border-bottom:1px solid #2A313C}
td{padding:12px 10px;border-bottom:1px solid #20262F;vertical-align:top}
td a.cell{display:block;padding:10px 12px;border:1px solid #2A313C;border-radius:8px;background:#1C2129}
td a.cell:hover{border-color:#79C0FF;text-decoration:none}
.ok{color:#56D364}.bad{color:#FF7B72}.warn{color:#E3B341}
.cols{display:grid;grid-template-columns:1fr 1fr;gap:16px;margin-top:16px}
@media(max-width:860px){.cols{grid-template-columns:1fr}}
.pane{border:1px solid #2A313C;border-radius:8px;background:#0F1217;overflow:hidden;min-width:0}
.pane .h{padding:8px 12px;background:#1C2129;border-bottom:1px solid #2A313C;font-size:12px;color:#9AA3AF;display:flex;justify-content:space-between}
pre{margin:0;padding:12px;font-size:12px;line-height:1.6;color:#C9D1D9;overflow:auto;max-height:560px;white-space:pre}
details{border-top:1px solid #2A313C}
summary{cursor:pointer;padding:8px 12px;font-size:12px;color:#9AA3AF}
.links{display:flex;gap:10px;flex-wrap:wrap;margin-top:14px}
.links a{padding:8px 14px;border:1px solid #2A313C;border-radius:8px;background:#1C2129}
ul.gaps{margin:8px 0 0;padding-left:18px;color:#E3B341}
</style>`

var indexPage = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} in every format · Proofstack</title>` + style + `</head>
<body><div class="win"><div class="bar"><span class="dot r"></span><span class="dot y"></span><span class="dot g"></span><span class="t">Proofstack · formats side by side</span></div>
<div class="body">
<h1>One feature, every format</h1>
<p class="muted">The <code>{{.Title}}</code> example is written once as EARS and once as Gherkin, and its test plan is emitted to each test format and run against the example API. Pick a pair to see the spec and the tests side by side.</p>
<div class="flow"><b>spec</b> → <b>Spec IR</b> → <b>Plan IR</b> → <b>tests</b> → <b>run</b> → <b>evidence</b></div>
<p class="muted">{{if .SameSpec}}<span class="ok">Both spec formats read to the same Spec IR.</span>{{else}}<span class="bad">The spec formats read to different Spec IR.</span>{{end}} Every test format gets the same Plan IR.</p>
<table><thead><tr><th>Spec \ Tests</th>{{range .Tests}}<th>{{.Name}} <span class="muted">· {{.Note}}</span></th>{{end}}</tr></thead>
<tbody>{{range $s := .Specs}}<tr><td><b>{{$s.Name}}</b><div class="muted mono">{{$s.File}}</div><div class="muted">{{$s.Requirements}} requirements</div></td>
{{range $t := $.Tests}}<td><a class="cell" href="pairs/{{$s.ID}}-{{$t.ID}}.html">{{template "verdict" $t}}</a></td>{{end}}</tr>{{end}}</tbody></table>
<h2 style="margin-top:22px">Pages per test format</h2>
<table><tbody>{{range .Tests}}<tr><td><b>{{.Name}}</b></td><td><a href="{{.ID}}/plan.html">Plan</a></td><td><a href="{{.ID}}/evidence.html">Evidence</a></td><td>{{template "verdict" .}}</td></tr>{{end}}</tbody></table>
</div></div></body></html>
{{define "verdict"}}<span class="{{if eq .Status "passed"}}ok{{else}}bad{{end}}">{{.Passed}} of {{.Total}} steps passed</span><div class="muted">{{.PlanScen}} scenarios, {{.PlanSteps}} steps written{{if .Gaps}} · <span class="warn">{{len .Gaps}} gaps</span>{{end}}</div>{{end}}`))

var pairPage = template.Must(template.New("pair").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Spec.Name}} to {{.Test.Name}} · Proofstack</title>` + style + `</head>
<body><div class="win"><div class="bar"><span class="dot r"></span><span class="dot y"></span><span class="dot g"></span><span class="t">{{.Spec.Name}} → {{.Test.Name}}</span></div>
<div class="body">
<p><a href="../index.html">← All pairs</a></p>
<h1>{{.Spec.Name}} to {{.Test.Name}}</h1>
<div class="flow"><b>{{.Spec.Requirements}} requirements</b> → <b>{{.Test.PlanScen}} scenarios, {{.Test.PlanSteps}} steps</b> → <b class="{{if eq .Test.Status "passed"}}ok{{else}}bad{{end}}">{{.Test.Passed}} of {{.Test.Total}} steps passed</b></div>
{{if .Test.Gaps}}<p class="warn">{{.Test.Name}} can't write every step of this plan, so it leaves them out and says so:</p>
<ul class="gaps">{{range .Test.Gaps}}<li><span class="mono">{{.Step}}</span>: {{.Message}}</li>{{end}}</ul>{{end}}
<div class="links"><a href="../{{.Test.ID}}/plan.html">Plan page</a><a href="../{{.Test.ID}}/evidence.html">Evidence page</a></div>
<div class="cols">
<div class="pane"><div class="h"><span>Spec · {{.Spec.Name}}</span><span class="mono">{{.Spec.File}}</span></div><pre>{{.Spec.Source}}</pre></div>
<div class="pane"><div class="h"><span>Tests · {{.Test.Name}}</span><span>{{len .Test.Files}} files</span></div>
{{range .Test.Files}}{{if not .Support}}<div class="h"><span class="mono">{{.Name}}</span></div><pre>{{.Body}}</pre>{{end}}{{end}}
{{range .Test.Files}}{{if .Support}}<details><summary class="mono">{{.Name}}</summary><pre>{{.Body}}</pre></details>{{end}}{{end}}
</div></div>
</div></div></body></html>`))
