// run runs a folder of specs with Playwright and turns what happened into
// Run IR: one Run IR step per test.step, one check result per expect().
import { spawnSync } from 'child_process';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { parse } from './parse';
import { BadInput, Expect, ExpectResult, FORMAT, MissingTool, Plan, Report, RunScenario, RunStep, Scenario, Step, Summary } from './plan';
import { Results, StepOut, TestOut, clean } from './results';

/** ARTIFACTS is where screenshots go, inside the test folder. */
export const ARTIFACTS = path.join('.proofstack', 'artifacts');

const PASSED = 'passed';
const FAILED = 'failed';
const SKIPPED = 'skipped';
const ERRORED = 'errored';

/** A step whose checks failed throws this, from step() in the runtime. */
const checksFailed = /^(?:Error: )?proofstack: \d+ checks? failed in /;

const missingBrowser = /Executable doesn't exist|Please run the following command to download new browsers/;

/** firstLines keeps an error short enough to read on a page. */
function firstLines(s: string, n = 6): string {
  return clean(s).replace(/^Error: /, '').split('\n').filter((l) => l.trim()).slice(0, n).join('\n');
}

/** received reads the value a failed matcher saw, when it printed one. */
export function received(msg: string): { actual?: unknown; message?: string } {
  const text = clean(msg);
  if (/element\(s\) not found/.test(text)) return { message: 'no element matches the selector' };
  const m = text.match(/^Received(?: string)?:\s*(.*)$/m);
  if (!m) return {};
  try {
    return { actual: JSON.parse(m[1]) };
  } catch {
    return { actual: m[1] };
  }
}

function checkResult(e: Expect, error?: string): ExpectResult {
  const r: ExpectResult = { subject: e.subject, op: e.op, status: error ? FAILED : PASSED };
  if (e.path) r.path = e.path;
  if (e.value !== undefined) r.expected = e.value;
  if (!error) return r;
  if (e.subject === 'native') {
    r.message = firstLines(error, 3);
    return r;
  }
  if (e.op !== 'exists') Object.assign(r, received(error));
  return r;
}

function scenarioStatus(steps: RunStep[]): string {
  let status = SKIPPED;
  for (const s of steps) {
    if (s.status === ERRORED) return ERRORED;
    if (s.status === FAILED) status = FAILED;
    else if (s.status === PASSED && status === SKIPPED) status = PASSED;
  }
  return status;
}

/** screenshot copies a test's failure screenshot into the folder. */
function screenshot(dir: string, sc: Scenario, stepId: string, t: TestOut): RunStep['attachments'] {
  const shot = t.attachments.find((a) => a.name === 'screenshot' && a.path && fs.existsSync(a.path));
  if (!shot) return undefined;
  const name = `${sc.id}-${stepId}`.toLowerCase().replace(/[^a-z0-9.]+/g, '-') + '.png';
  const rel = path.join(ARTIFACTS, name);
  fs.copyFileSync(shot.path!, path.join(dir, rel));
  return [{ name: 'Screenshot when the step stopped', path: rel.split(path.sep).join('/'), type: shot.contentType }];
}

/** scenarioResult holds one scenario's plan steps up to its test's result. */
export function scenarioResult(dir: string, sc: Scenario, t: TestOut | undefined): RunScenario {
  const byId = new Map<string, StepOut>();
  for (const s of t?.steps ?? []) byId.set(s.title.split(': ')[0], s);
  // Code a person put between steps runs outside every test.step, so it has
  // no result of its own: it ran if a step after it did.
  let lastRan = -1;
  sc.steps.forEach((st, i) => {
    if (byId.has(st.id)) lastRan = i;
  });
  const steps: RunStep[] = [];
  let stopped = false;
  sc.steps.forEach((st, i) => {
    const got = byId.get(st.id);
    const out: RunStep = { id: st.id, name: st.name, status: SKIPPED, duration_ms: 0 };
    steps.push(out);
    if (stopped) return;
    if (!got) {
      if (i < lastRan) out.status = PASSED;
      return;
    }
    out.duration_ms = Math.round(got.duration);
    // A step edited into code has checks the plan doesn't type: report
    // them as native checks.
    const plan = st.expect ?? [];
    const results = got.checks.map((c, j) => checkResult(plan[j] ?? { subject: 'native', op: 'native' }, c.error));
    if (results.length) out.expects = results;
    if (!got.error) {
      out.status = PASSED;
      return;
    }
    stopped = true;
    // Soft checks end the step with our own error; a plain expect() throws
    // the check's own message.
    const err = clean(got.error);
    const byCheck = checksFailed.test(err) || got.checks.some((c) => c.error && clean(c.error) === err);
    out.status = byCheck ? FAILED : ERRORED;
    if (out.status === ERRORED) out.error = firstLines(got.error);
  });
  // An error outside every step, such as a fixture that failed, stops the
  // first step that did not pass.
  if (t && !stopped && t.status !== PASSED && t.status !== SKIPPED) {
    const first = steps.find((s) => s.status !== PASSED);
    if (first) {
      first.status = ERRORED;
      first.error = firstLines(t.errors[0] ?? `the test ended ${t.status}`);
    }
  }
  const bad = steps.find((s) => s.status === FAILED || s.status === ERRORED);
  if (t && bad) {
    const a = screenshot(dir, sc, bad.id, t);
    if (a) bad.attachments = a;
  }
  return {
    id: sc.id,
    title: sc.title,
    status: scenarioStatus(steps),
    duration_ms: Math.round(t?.duration ?? 0),
    steps,
  };
}

/** report builds Run IR from the plan and what the reporter wrote. */
export function report(dir: string, plan: Plan, results: Results, started: Date, durationMs: number, target?: string): Report {
  const tests = new Map<string, TestOut>();
  for (const t of results.tests) tests.set(path.basename(t.file), t);
  const scenarios = plan.scenarios.map((sc) => scenarioResult(dir, sc, tests.get(sc.source?.file ?? '')));
  const summary: Summary = { passed: 0, failed: 0, skipped: 0, errored: 0 };
  for (const sc of scenarios) for (const st of sc.steps) summary[st.status as keyof Summary]++;
  let status = PASSED;
  if (summary.failed) status = FAILED;
  else if (summary.errored) status = ERRORED;
  else if (!summary.passed) status = SKIPPED;
  const r: Report = {
    schema: 'proofstack.run/v1',
    plan: { title: plan.title },
    format: FORMAT,
    started_at: started.toISOString(),
    duration_ms: durationMs,
    status,
    summary,
    scenarios,
  };
  if (plan.ticket) r.plan.ticket = plan.ticket;
  if (target) r.target = target;
  return r;
}

/** config is the Playwright config each run writes to a fresh folder. */
function config(dir: string, work: string): string {
  const reporter = path.join(__dirname, 'reporter.js');
  // proofstack run --record asks the specs for a screenshot after each step
  // (see runtime/proofstack.ts); they are taken at the recording's size.
  const recording = !!process.env.PROOFSTACK_RECORD_DIR;
  return `// Written by proofstack-playwright for one run.
module.exports = {
  testDir: ${JSON.stringify(dir)},
  testMatch: '*.spec.ts',
  outputDir: ${JSON.stringify(path.join(work, 'test-results'))},
  reporter: [[${JSON.stringify(reporter)}, { outputFile: ${JSON.stringify(path.join(work, 'results.json'))} }]],
  workers: 1,
  retries: 0,
  timeout: 60000,
  globalTimeout: 900000,
  expect: { timeout: Number(process.env.PROOFSTACK_PLAYWRIGHT_EXPECT_TIMEOUT || 5000) },
  use: {
    browserName: 'chromium',
    headless: true,
    screenshot: 'only-on-failure',${recording ? "\n    viewport: { width: 1280, height: 800 }," : ''}
    actionTimeout: Number(process.env.PROOFSTACK_PLAYWRIGHT_ACTION_TIMEOUT || 5000),
    navigationTimeout: 15000,
  },
};
`;
}

/** run runs every spec in dir with the given variables. */
export function run(dir: string, vars: Record<string, string>): Report {
  const plan = parse(dir);
  const values: Record<string, string> = {};
  // A secret's value is never in the files, so it must come from vars.
  for (const v of plan.vars ?? []) if (v.value) values[v.name] = v.value;
  Object.assign(values, vars);
  fs.rmSync(path.join(dir, ARTIFACTS), { recursive: true, force: true });
  fs.mkdirSync(path.join(dir, ARTIFACTS), { recursive: true });
  const work = fs.mkdtempSync(path.join(os.tmpdir(), 'proofstack-playwright-'));
  try {
    const cfg = path.join(work, 'playwright.config.js');
    fs.writeFileSync(cfg, config(dir, work));
    const modules = path.resolve(path.dirname(require.resolve('@playwright/test/package.json')), '..', '..');
    const cli = require.resolve('@playwright/test/cli');
    const started = new Date();
    const t0 = Date.now();
    const done = spawnSync(process.execPath, [cli, 'test', '--config', cfg], {
      cwd: work,
      encoding: 'utf8',
      maxBuffer: 64 * 1024 * 1024,
      env: {
        ...process.env,
        PROOFSTACK_VARS: JSON.stringify(values),
        // The specs import @playwright/test; this lets them find ours.
        NODE_PATH: [modules, process.env.NODE_PATH].filter(Boolean).join(path.delimiter),
        FORCE_COLOR: '0',
      },
    });
    const took = Date.now() - t0;
    if (done.error) throw done.error;
    const out = `${done.stdout ?? ''}\n${done.stderr ?? ''}`;
    let results: Results;
    try {
      results = JSON.parse(fs.readFileSync(path.join(work, 'results.json'), 'utf8')) as Results;
    } catch {
      if (missingBrowser.test(out)) throw new MissingTool(browserFix);
      throw new Error(`Playwright exited ${done.status} without a result: ${firstLines(out, 12)}`);
    }
    const errors = [...results.errors, ...results.tests.flatMap((t) => t.errors)];
    if (errors.some((e) => missingBrowser.test(e))) throw new MissingTool(browserFix);
    if (results.errors.length) {
      throw new BadInput(`Playwright could not load the specs: ${firstLines(results.errors[0], 12)}`);
    }
    return report(dir, plan, results, started, took, values.base_url);
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
}

const browserFix = "Playwright's Chromium is not installed. Install it with: npx playwright install --with-deps chromium (run it in the proofstack-playwright package folder)";

