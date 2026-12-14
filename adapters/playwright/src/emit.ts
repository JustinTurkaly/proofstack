// emit writes Plan IR as Playwright tests: one spec file per scenario, one
// test.step per plan step, one soft expect per check.
import * as fs from 'fs';
import * as path from 'path';
import { Expect, File, Gap, META, Plan, RUNTIME, Scenario, Step, UITarget } from './plan';

const J = JSON.stringify;

/** text writes a string, wrapped in v() when it uses a {{variable}}. */
function text(s: string): string {
  return s.includes('{{') ? `v(${J(s)})` : J(s);
}

/** locator writes the Playwright locator for a target. */
export function locator(t: UITarget): string {
  if (t.role) {
    return t.name !== undefined
      ? `page.getByRole(${J(t.role)}, { name: ${J(t.name)}, exact: true })`
      : `page.getByRole(${J(t.role)})`;
  }
  if (t.text !== undefined) return `page.getByText(${J(t.text)}, { exact: true })`;
  return `page.getByTestId(${J(t.test_id)})`;
}

/** targetGap says what is wrong with a target, or '' when it is fine. */
function targetGap(t: UITarget | undefined): string {
  if (!t) return 'it needs a target element';
  const kinds = [t.role, t.text, t.test_id].filter((x) => x !== undefined && x !== '').length;
  if (kinds !== 1) return 'its target must name exactly one of role, text or test_id';
  if (t.name !== undefined && !t.role) return 'a target name only goes with a role';
  return '';
}

/** stepGaps lists what in a step Playwright can't express. */
export function stepGaps(st: Step): string[] {
  if (st.kind === 'native') {
    return st.native?.format === 'playwright' ? [] : [`native ${st.native?.format ?? ''} code can't run in Playwright`];
  }
  if (st.kind !== 'ui') return [`Playwright runs browser steps only, so it can't write ${st.kind} steps`];
  const gaps: string[] = [];
  if (st.capture?.length) gaps.push('the Playwright back end has no captures');
  if (st.retry) gaps.push('the Playwright back end has no retries');
  const ui = st.ui;
  if (!ui) return [...gaps, 'a ui step needs its ui action'];
  switch (ui.action) {
    case 'goto':
      if (!ui.url) gaps.push('goto needs a url');
      break;
    case 'click':
    case 'fill':
    case 'select': {
      const g = targetGap(ui.target);
      if (g) gaps.push(`${ui.action}: ${g}`);
      if (ui.action !== 'click' && ui.value === undefined) gaps.push(`${ui.action} needs a value`);
      break;
    }
    case 'press': {
      if (ui.target) {
        const g = targetGap(ui.target);
        if (g) gaps.push(`press: ${g}`);
      }
      if (!ui.value) gaps.push('press needs a key, such as Enter');
      break;
    }
    default:
      gaps.push(`Playwright has no ${ui.action} action`);
  }
  for (const e of st.expect ?? []) {
    const g = expectGap(e);
    if (g) gaps.push(g);
  }
  return gaps;
}

function expectGap(e: Expect): string {
  if (e.subject === 'native') {
    return e.raw?.startsWith('await expect') ? '' : 'a native check from another format can\'t run in Playwright';
  }
  if (e.subject !== 'element') return `Playwright checks elements, not ${e.subject}`;
  if (!e.path) return 'an element check needs a selector in path';
  switch (e.op) {
    case 'exists':
      return e.value === undefined ? '' : 'an exists check takes no value';
    case 'equals':
    case 'contains':
      return typeof e.value === 'string' ? '' : `an element ${e.op} check needs a text value`;
    case 'count':
      return Number.isInteger(e.value) && (e.value as number) >= 0 ? '' : 'a count check needs a whole number';
  }
  return `Playwright has no element ${e.op} check`;
}

function action(st: Step): string {
  const ui = st.ui!;
  switch (ui.action) {
    case 'goto':
      return `await page.goto(v(${J(ui.url)}));`;
    case 'click':
      return `await ${locator(ui.target!)}.click();`;
    case 'fill':
      return `await ${locator(ui.target!)}.fill(${text(ui.value ?? '')});`;
    case 'select':
      return `await ${locator(ui.target!)}.selectOption(${text(ui.value ?? '')});`;
  }
  return ui.target ? `await ${locator(ui.target)}.press(${text(ui.value!)});` : `await page.keyboard.press(${text(ui.value!)});`;
}

function check(e: Expect): string {
  if (e.subject === 'native') return e.raw!;
  const loc = `page.locator(${J(e.path)})`;
  const not = e.not ? '.not' : '';
  switch (e.op) {
    case 'exists':
      return `await expect.soft(${loc}.first())${not}.toBeAttached();`;
    case 'equals':
      return `await expect.soft(${loc})${not}.toHaveText(${text(e.value as string)});`;
    case 'contains':
      return `await expect.soft(${loc})${not}.toContainText(${text(e.value as string)});`;
  }
  return `await expect.soft(${loc})${not}.toHaveCount(${e.value as number});`;
}

/** body is the code inside one step, indented four spaces. */
function body(st: Step): string[] {
  const lines: string[] = [];
  if (st.critical) lines.push('// critical');
  if (st.covers?.length) lines.push(`// covers: ${st.covers.join(', ')}`);
  if (st.kind === 'native') {
    lines.push(...st.native!.code.replace(/\s+$/, '').split('\n'));
  } else {
    lines.push(action(st), ...(st.expect ?? []).map(check));
  }
  return lines.map((l) => (l.trim() ? '    ' + l : ''));
}

/** writeScenario is the spec file for one scenario. */
export function writeScenario(sc: Scenario): string {
  const out = [
    `// ${sc.id}: ${sc.title.replace(/\s+/g, ' ')}`,
    '// Written by proofstack-playwright from Plan IR. Edit it like any Playwright test:',
    '// proofstack read gives back the plan it holds, and proofstack run runs it.',
    "import { test, expect, step, v } from './proofstack';",
    '',
  ];
  const notes: string[] = [];
  if (sc.summary) notes.push(`    { type: "summary", description: ${J(sc.summary)} },`);
  if (sc.covers?.length) notes.push(`    { type: "covers", description: ${J(sc.covers.join(', '))} },`);
  const title = J(`${sc.id}: ${sc.title}`);
  if (notes.length || sc.critical) {
    out.push(`test(${title}, {`);
    // A critical scenario carries Playwright's own tag, so --grep @critical finds it.
    if (sc.critical) out.push('  tag: "@critical",');
    if (notes.length) out.push('  annotation: [', ...notes, '  ],');
    out.push('}, async ({ page }) => {');
  } else {
    out.push(`test(${title}, async ({ page }) => {`);
  }
  sc.steps.forEach((st, i) => {
    if (i > 0) out.push('');
    out.push(`  await step(${J(st.id)}, ${J(st.name)}, async () => {`, ...body(st), '  });');
  });
  out.push('});', '');
  return out.join('\n');
}

export function fileName(index: number, sc: Scenario): string {
  const slug = sc.id.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'scenario';
  return `${String(index + 1).padStart(3, '0')}-${slug}.spec.ts`;
}

/** emit writes every scenario it can and reports a gap for the rest. */
export function emit(plan: Plan, runtimeDir: string): { files: File[]; gaps: Gap[] } {
  const files: File[] = [];
  const gaps: Gap[] = [];
  for (const sc of plan.scenarios) {
    const found: Gap[] = sc.steps.flatMap((st) => stepGaps(st).map((message) => ({ scenario: sc.id, step: st.id, message })));
    if (sc.steps.length === 0) found.push({ scenario: sc.id, message: 'the scenario has no steps' });
    if (found.length) {
      gaps.push(...found);
      continue;
    }
    files.push({ name: fileName(files.length, sc), content: writeScenario(sc) });
  }
  const { scenarios: _, ...meta } = plan;
  // Secret values never go into a file; Proofstack passes them in at run time.
  if (meta.vars) meta.vars = meta.vars.map((x) => (x.secret ? { ...x, value: '' } : x));
  files.push({ name: META, content: J(meta, null, 2) + '\n' });
  files.push({ name: RUNTIME, content: fs.readFileSync(path.join(runtimeDir, RUNTIME), 'utf8') });
  return { files, gaps };
}
