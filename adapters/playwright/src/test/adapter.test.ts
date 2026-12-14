// Unit tests for the parts that need no browser: writing specs, reading them
// back, and turning Playwright's results into Run IR. The browser run itself
// is checked by the conformance suite in CI.
import { test } from 'node:test';
import * as assert from 'node:assert/strict';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { emit } from '../emit';
import { parse } from '../parse';
import { CAPS, Plan, Scenario } from '../plan';
import { TestOut } from '../results';
import { ARTIFACTS, received, report, scenarioResult } from '../run';

const RUNTIME_DIR = path.join(__dirname, '..', '..', 'runtime');

const plan: Plan = {
  schema: 'proofstack.plan/v1',
  title: 'Shop',
  ticket: 'DEMO-1',
  vars: [{ name: 'base_url', value: 'http://localhost:9' }, { name: 'token', value: 'abc', secret: true }],
  scenarios: [
    {
      id: 'UI-1',
      title: 'Order form',
      summary: 'Fill in the form.',
      covers: ['REQ-1'],
      steps: [
        {
          id: 'UI-1.1', kind: 'ui', name: 'Open the form',
          ui: { action: 'goto', url: '{{base_url}}/form' },
          expect: [
            { subject: 'element', path: 'h1', op: 'equals', value: 'Order form' },
            { subject: 'element', path: 'li.item', op: 'count', value: 2 },
            { subject: 'element', path: '.error', op: 'exists', not: true },
          ],
        },
        { id: 'UI-1.2', kind: 'ui', name: 'Type a name', covers: ['REQ-2'], ui: { action: 'fill', target: { role: 'textbox', name: 'Name' }, value: 'Ada' } },
        { id: 'UI-1.3', kind: 'ui', name: 'Pick a size', ui: { action: 'select', target: { test_id: 'size' }, value: 'Large' } },
        {
          id: 'UI-1.4', kind: 'ui', name: 'Send', ui: { action: 'press', target: { text: 'Send' }, value: 'Enter' },
          expect: [{ subject: 'element', path: '#out', op: 'contains', value: 'Ada' }],
        },
        { id: 'UI-1.5', kind: 'ui', name: 'Leave', ui: { action: 'press', value: 'Tab' } },
      ],
    },
  ],
};

function tmp(): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'ps-pw-test-'));
}

function write(plan: Plan): string {
  const dir = tmp();
  const { files, gaps } = emit(plan, RUNTIME_DIR);
  assert.deepEqual(gaps, []);
  for (const f of files) fs.writeFileSync(path.join(dir, f.name), f.content);
  return dir;
}

/** strip takes out what reading adds: where each part came from. */
function strip(p: Plan): Plan {
  return JSON.parse(JSON.stringify(p, (k, v) => (k === 'source' ? undefined : v)));
}

test('a written plan reads back the same', () => {
  const dir = write(plan);
  const files = fs.readdirSync(dir).sort();
  assert.deepEqual(files, ['001-ui-1.spec.ts', 'playwright-plan.json', 'proofstack.ts']);
  const spec = fs.readFileSync(path.join(dir, '001-ui-1.spec.ts'), 'utf8');
  assert.match(spec, /await step\("UI-1\.2", "Type a name", async \(\) => \{/);
  assert.match(spec, /page\.getByRole\("textbox", \{ name: "Name", exact: true \}\)\.fill\("Ada"\)/);
  assert.match(spec, /page\.goto\(v\("\{\{base_url\}\}\/form"\)\)/);
  const back = parse(dir);
  assert.deepEqual(strip(back), strip({ ...plan, vars: [plan.vars![0], { name: 'token', value: '', secret: true }] }));
  assert.equal(back.scenarios[0].source?.file, '001-ui-1.spec.ts');
  assert.ok((back.scenarios[0].steps[1].source?.line ?? 0) > 0);
  assert.doesNotMatch(fs.readFileSync(path.join(dir, 'playwright-plan.json'), 'utf8'), /abc/);
});

test('critical marks read back: a tag on the scenario, a comment in the step', () => {
  const marked: Plan = {
    ...plan,
    scenarios: [
      { ...plan.scenarios[0], critical: true },
      {
        id: 'UI-2', title: 'Plain', critical: true,
        steps: [
          { ...plan.scenarios[0].steps[1], id: 'UI-2.1', critical: true },
          { id: 'UI-2.2', kind: 'native', name: 'Hand-written', critical: true, native: { format: 'playwright', code: 'await page.reload();' } },
        ],
      },
    ],
  };
  marked.scenarios[0].steps = marked.scenarios[0].steps.map((st, i) => (i === 3 ? { ...st, critical: true } : st));
  const dir = write(marked);
  const spec = fs.readFileSync(path.join(dir, '001-ui-1.spec.ts'), 'utf8');
  assert.match(spec, /^ {2}tag: "@critical",$/m);
  assert.match(spec, /^ {4}\/\/ critical$/m);
  const plain = fs.readFileSync(path.join(dir, '002-ui-2.spec.ts'), 'utf8');
  assert.match(plain, /^test\("UI-2: Plain", \{\n {2}tag: "@critical",\n\}, async \(\{ page \}\) => \{$/m);
  assert.deepEqual(strip(parse(dir)).scenarios, strip(marked).scenarios);
});

test('code the parser cannot type is kept as native code', () => {
  const dir = write(plan);
  const file = path.join(dir, '001-ui-1.spec.ts');
  let spec = fs.readFileSync(file, 'utf8');
  spec = spec.replace('.fill("Ada");', '.fill("Ada");\n    await page.mouse.wheel(0, 100);');
  spec = spec.replace('await expect.soft(page.locator("#out")).toContainText("Ada");', 'await expect.soft(page).toHaveTitle(/Shop/);');
  fs.writeFileSync(file, spec);
  const steps = parse(dir).scenarios[0].steps;
  assert.equal(steps[1].kind, 'native');
  assert.equal(steps[1].native?.format, 'playwright');
  assert.match(steps[1].native?.code ?? '', /mouse\.wheel/);
  assert.equal(steps[3].kind, 'ui');
  assert.deepEqual(steps[3].expect, [{ subject: 'native', op: 'native', raw: 'await expect.soft(page).toHaveTitle(/Shop/);' }]);
});

test('caps claim the native code parse keeps, so lint passes hand-written specs', () => {
  assert.ok(CAPS.kinds.includes('native'));
  assert.ok(CAPS.subjects.includes('native'));
  assert.ok(CAPS.ops.includes('native'));
});

test('steps it cannot write are reported, and their scenario left out', () => {
  const withApi: Plan = {
    ...plan,
    scenarios: [
      ...plan.scenarios,
      { id: 'API-1', title: 'API', steps: [{ id: 'API-1.1', kind: 'http', name: 'Get', request: { method: 'GET', url: '/x' } }] },
      { id: 'UI-2', title: 'Bad', steps: [{ id: 'UI-2.1', kind: 'ui', name: 'Click', ui: { action: 'click' } }] },
    ],
  };
  const { files, gaps } = emit(withApi, RUNTIME_DIR);
  assert.deepEqual(files.map((f) => f.name), ['001-ui-1.spec.ts', 'playwright-plan.json', 'proofstack.ts']);
  assert.equal(gaps.length, 2);
  assert.match(gaps[0].message, /can't write http steps/);
  assert.equal(gaps[1].step, 'UI-2.1');
});

const shotDir = (): string => {
  const dir = tmp();
  fs.mkdirSync(path.join(dir, ARTIFACTS), { recursive: true });
  return dir;
};

function out(over: Partial<TestOut>): TestOut {
  return { file: '/x/001-ui-1.spec.ts', status: 'passed', duration: 12, errors: [], steps: [], attachments: [], ...over };
}

const sc: Scenario = plan.scenarios[0];

test('a test that passed gives passed steps and checks', () => {
  const steps = sc.steps.map((st) => ({ title: `${st.id}: ${st.name}`, duration: 3, checks: (st.expect ?? []).map(() => ({})) }));
  const r = scenarioResult(shotDir(), sc, out({ steps }));
  assert.equal(r.status, 'passed');
  assert.deepEqual(r.steps.map((s) => s.status), ['passed', 'passed', 'passed', 'passed', 'passed']);
  assert.deepEqual(r.steps[0].expects?.map((e) => e.status), ['passed', 'passed', 'passed']);
});

test('failed checks give the values Playwright saw, a screenshot, and skip the rest', () => {
  const dir = shotDir();
  const png = path.join(tmp(), 'test-failed-1.png');
  fs.writeFileSync(png, 'png');
  const t = out({
    status: 'failed',
    steps: [{
      title: 'UI-1.1: Open the form', duration: 9, error: 'Error: proofstack: 2 checks failed in UI-1.1',
      checks: [
        { error: 'Error: expect(locator).toHaveText(expected) failed\n\nLocator: locator(\'h1\').first()\nExpected string: "Order form"\nReceived string: "Order"\nTimeout: 5000ms' },
        { error: 'Error: expect(locator).toHaveCount(expected) failed\n\nExpected: 2\nReceived: 3' },
        {},
      ],
    }],
    attachments: [{ name: 'screenshot', path: png, contentType: 'image/png' }],
  });
  const r = scenarioResult(dir, sc, t);
  assert.equal(r.status, 'failed');
  const first = r.steps[0];
  assert.equal(first.status, 'failed');
  assert.deepEqual(first.expects?.map((e) => [e.status, e.actual]), [['failed', 'Order'], ['failed', 3], ['passed', undefined]]);
  assert.equal(first.attachments?.[0].path, '.proofstack/artifacts/ui-1-ui-1.1.png');
  assert.ok(fs.existsSync(path.join(dir, first.attachments![0].path)));
  assert.deepEqual(r.steps.slice(1).map((s) => s.status), ['skipped', 'skipped', 'skipped', 'skipped']);
});

test('an error that is not a check errors the step', () => {
  const t = out({
    status: 'failed',
    steps: [
      { title: 'UI-1.1: Open the form', duration: 1, checks: [] },
      { title: 'UI-1.2: Type a name', duration: 1, error: 'Error: locator.fill: Timeout 5000ms exceeded.\nCall log:\n  - waiting for getByRole(\'textbox\')', checks: [] },
    ],
  });
  const r = scenarioResult(shotDir(), sc, t);
  assert.equal(r.status, 'errored');
  assert.equal(r.steps[1].status, 'errored');
  assert.match(r.steps[1].error ?? '', /^locator\.fill: Timeout/);
});

test('an error outside every step errors the first step that did not pass', () => {
  const r = scenarioResult(shotDir(), sc, out({ status: 'failed', errors: ['browserType.launch: boom'] }));
  assert.equal(r.steps[0].status, 'errored');
  assert.equal(r.steps[0].error, 'browserType.launch: boom');
});

test('a scenario with no test result is skipped, and the report adds up', () => {
  const r = report(shotDir(), plan, { tests: [], errors: [] }, new Date(0), 5, 'http://localhost:9');
  assert.equal(r.status, 'skipped');
  assert.deepEqual(r.summary, { passed: 0, failed: 0, skipped: 5, errored: 0 });
  assert.equal(r.plan.ticket, 'DEMO-1');
});

test('received reads what a matcher saw', () => {
  assert.deepEqual(received('Expected: "a"\nReceived: "b"'), { actual: 'b' });
  assert.deepEqual(received('\u001b[31mReceived string: "Hello"\u001b[39m'), { actual: 'Hello' });
  assert.deepEqual(received('Received: 3'), { actual: 3 });
  assert.deepEqual(received('Received: <element(s) not found>'), { message: 'no element matches the selector' });
  assert.deepEqual(received('Timeout'), {});
});

const native: Scenario = {
  id: 'UI-9', title: 'Edited', steps: [
    { id: 'UI-9.1', kind: 'ui', name: 'Open', ui: { action: 'goto', url: '/' } },
    { id: 'UI-9.code1', kind: 'native', name: 'Code between steps', native: { format: 'playwright', code: 'await page.waitForTimeout(1);' } },
    { id: 'UI-9.2', kind: 'native', name: 'Check by hand', native: { format: 'playwright', code: '' } },
  ],
};

test('code between steps passes when a later step ran', () => {
  const t = out({ steps: [{ title: 'UI-9.1: Open', duration: 1, checks: [] }, { title: 'UI-9.2: Check by hand', duration: 1, checks: [] }] });
  const r = scenarioResult(shotDir(), native, t);
  assert.deepEqual(r.steps.map((s) => s.status), ['passed', 'passed', 'passed']);
});

test('checks in a hand-written step are reported, and a plain expect fails it', () => {
  const err = 'Error: expect(locator).toHaveText(expected) failed\n\nExpected string: "a"\nReceived string: "b"';
  const t = out({
    status: 'failed',
    steps: [
      { title: 'UI-9.1: Open', duration: 1, checks: [] },
      { title: 'UI-9.2: Check by hand', duration: 1, error: err, checks: [{ error: err }] },
    ],
  });
  const r = scenarioResult(shotDir(), native, t);
  const st = r.steps[2];
  assert.equal(st.status, 'failed');
  assert.equal(st.error, undefined);
  assert.deepEqual(st.expects?.map((e) => [e.subject, e.status]), [['native', 'failed']]);
  assert.match(st.expects?.[0].message ?? '', /toHaveText/);
});
