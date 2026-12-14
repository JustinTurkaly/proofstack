// parse reads a folder of specs back into Plan IR. The specs are the
// source of truth: a person may have edited them. Lines it knows become
// typed actions and checks; any other line keeps its step as Playwright
// code, and an expect() it can't type stays as a native check.
import * as fs from 'fs';
import * as path from 'path';
import { BadInput, Expect, META, Plan, Scenario, Step, UI, UITarget } from './plan';

const S = String.raw`"(?:[^"\\]|\\.)*"`;
const VAL = String.raw`(?:v\((${S})\)|(${S}))`;
const LOC = String.raw`page\.(?:getByRole\((${S})(?:, \{ name: (${S}), exact: true \})?\)|getByText\((${S}), \{ exact: true \}\)|getByTestId\((${S})\))`;

const reTest = new RegExp(String.raw`^test\((${S}), (?:async \(\{ page \}\) => \{|\{)$`);
const reNote = new RegExp(String.raw`^\{ type: (${S}), description: (${S}) \},?$`);
const reStep = new RegExp(String.raw`^await step\((${S}), (${S}), async \(\) => \{$`);
const reGoto = new RegExp(String.raw`^await page\.goto\(v\((${S})\)\);$`);
const reAct = new RegExp(String.raw`^await ${LOC}\.(click|fill|selectOption|press)\((?:${VAL})?\);$`);
const reKey = new RegExp(String.raw`^await page\.keyboard\.press\(${VAL}\);$`);
const reCheck = new RegExp(String.raw`^await expect\.soft\(page\.locator\((${S})\)(\.first\(\))?\)(\.not)?\.(toBeAttached|toHaveText|toContainText|toHaveCount)\((.*)\);$`);
const reCovers = /^\/\/ covers: (.*)$/;
const reCritical = /^\/\/ critical$/;

const str = (lit: string): string => JSON.parse(lit) as string;
const val = (a?: string, b?: string): string | undefined => (a ? str(a) : b ? str(b) : undefined);

function target(m: RegExpMatchArray, at: number): UITarget {
  if (m[at]) return m[at + 1] ? { role: str(m[at]), name: str(m[at + 1]) } : { role: str(m[at]) };
  if (m[at + 2]) return { text: str(m[at + 2]) };
  return { test_id: str(m[at + 3]) };
}

/** readAction types one line as a browser action, or returns undefined. */
function readAction(line: string): UI | undefined {
  let m = line.match(reGoto);
  if (m) return { action: 'goto', url: str(m[1]) };
  m = line.match(reKey);
  if (m) return { action: 'press', value: val(m[1], m[2]) };
  m = line.match(reAct);
  if (!m) return undefined;
  const t = target(m, 1);
  const value = val(m[6], m[7]);
  switch (m[5]) {
    case 'click':
      return value === undefined ? { action: 'click', target: t } : undefined;
    case 'fill':
      return value === undefined ? undefined : { action: 'fill', target: t, value };
    case 'selectOption':
      return value === undefined ? undefined : { action: 'select', target: t, value };
  }
  return value === undefined ? undefined : { action: 'press', target: t, value };
}

/** readCheck types one expect() line, or keeps it as a native check. */
function readCheck(line: string): Expect {
  const m = line.match(reCheck);
  const native: Expect = { subject: 'native', op: 'native', raw: line };
  if (!m) return native;
  const [, sel, first, not, matcher, arg] = m;
  const e: Expect = { subject: 'element', path: str(sel), op: '' };
  if (not) e.not = true;
  if (matcher === 'toBeAttached') {
    if (!first || arg !== '') return native;
    e.op = 'exists';
    return e;
  }
  if (first) return native;
  if (matcher === 'toHaveCount') {
    if (!/^\d+$/.test(arg)) return native;
    e.op = 'count';
    e.value = Number(arg);
    return e;
  }
  const v = arg.match(new RegExp(`^${VAL}$`));
  if (!v) return native;
  e.op = matcher === 'toHaveText' ? 'equals' : 'contains';
  e.value = val(v[1], v[2]);
  return e;
}

const covers = (list: string): string[] => list.split(',').map((x) => x.trim()).filter(Boolean);

/** readStep turns one step's lines (already dedented) into a plan step. */
function readStep(id: string, name: string, lines: string[]): Step {
  const st: Step = { id, kind: 'ui', name };
  const code: string[] = [];
  let ui: UI | undefined;
  let typed = true;
  const expects: Expect[] = [];
  for (const line of lines) {
    const t = line.trim();
    if (reCritical.test(t) && !st.critical && !st.covers && code.length === 0) {
      st.critical = true;
      continue;
    }
    const c = t.match(reCovers);
    if (c && !st.covers) {
      st.covers = covers(c[1]);
      continue;
    }
    code.push(line);
    if (!t) continue;
    if (t.startsWith('await expect')) {
      expects.push(readCheck(t));
      continue;
    }
    const a = readAction(t);
    if (a && !ui && expects.length === 0) ui = a;
    else typed = false;
  }
  if (typed && ui) {
    st.ui = ui;
    if (expects.length) st.expect = expects;
    return st;
  }
  st.kind = 'native';
  while (code.length && !code[code.length - 1].trim()) code.pop();
  while (code.length && !code[0].trim()) code.shift();
  st.native = { format: 'playwright', code: code.join('\n') };
  return st;
}

/** isStep is a step's first line, at the test's own indent. */
const isStep = (line: string): boolean => /^ {2}\S/.test(line) && reStep.test(line.trim());

const dedent = (line: string, n: number): string => line.replace(new RegExp(`^ {0,${n}}`), '');

/** readSpec reads one spec file into a scenario. */
export function readSpec(file: string, text: string): Scenario {
  const lines = text.replace(/\r\n/g, '\n').split('\n');
  const where = (i: number) => `${file}:${i + 1}`;
  let i = lines.findIndex((l) => l.startsWith('test('));
  if (i < 0) throw new BadInput(`${file} has no test(...) block; emit it again from the plan`);
  for (let j = 0; j < i; j++) {
    const t = lines[j].trim();
    if (t && !t.startsWith('//') && !t.startsWith('import ')) {
      throw new BadInput(`${where(j)}: code outside the test; proofstack reads one test per file, so move it into a step`);
    }
  }
  const head = lines[i].match(reTest);
  if (!head) throw new BadInput(`${where(i)}: write the test as test("ID: title", async ({ page }) => {`);
  const full = str(head[1]);
  const colon = full.indexOf(': ');
  const sc: Scenario = colon > 0
    ? { id: full.slice(0, colon), title: full.slice(colon + 2), steps: [] }
    : { id: path.basename(file, '.spec.ts'), title: full, steps: [] };
  sc.source = { file };
  i++;
  if (!head[0].endsWith('=> {')) {
    // test("...", { annotation: [ ... ] }, async ({ page }) => {
    for (; i < lines.length && lines[i].trim() !== '}, async ({ page }) => {'; i++) {
      const t = lines[i].trim();
      const n = t.match(reNote);
      if (t === 'tag: "@critical",') {
        sc.critical = true;
      } else if (n) {
        const type = str(n[1]);
        const desc = str(n[2]);
        if (type === 'summary') sc.summary = desc;
        else if (type === 'covers') sc.covers = covers(desc);
      } else if (t !== 'annotation: [' && t !== '],' && t !== ']') {
        throw new BadInput(`${where(i)}: proofstack reads the @critical tag and summary and covers annotations only`);
      }
    }
    if (i >= lines.length) throw new BadInput(`${file}: the test's annotations never close`);
    i++;
  }
  let loose = 0;
  for (; i < lines.length; i++) {
    const line = lines[i];
    if (line === '});') {
      for (let j = i + 1; j < lines.length; j++) {
        const rest = lines[j].trim();
        if (rest && !rest.startsWith('//')) throw new BadInput(`${where(j)}: code after the test; proofstack reads one test per file`);
      }
      return sc;
    }
    if (!line.trim()) continue;
    const m = isStep(line) ? line.trim().match(reStep) : null;
    if (m) {
      const start = i;
      const body: string[] = [];
      for (i++; i < lines.length && lines[i] !== '  });'; i++) body.push(dedent(lines[i], 4));
      if (i >= lines.length) throw new BadInput(`${where(start)}: the step never closes with "  });"`);
      const st = readStep(str(m[1]), str(m[2]), body);
      st.source = { file, line: start + 1 };
      sc.steps.push(st);
      continue;
    }
    // Code between steps becomes a step of its own, kept as code.
    const start = i;
    const body: string[] = [];
    for (; i < lines.length && lines[i] !== '});' && !isStep(lines[i]); i++) body.push(dedent(lines[i], 2));
    i--;
    loose++;
    sc.steps.push({
      id: `${sc.id}.code${loose}`,
      kind: 'native',
      name: 'Code between steps',
      native: { format: 'playwright', code: body.join('\n').trim() },
      source: { file, line: start + 1 },
    });
  }
  throw new BadInput(`${file}: the test never closes with "});"`);
}

/** specs lists the spec files in a folder, in run order. */
export function specs(dir: string): string[] {
  return fs.readdirSync(dir).filter((n) => n.endsWith('.spec.ts')).sort();
}

/** parse reads the folder emit wrote into Plan IR. */
export function parse(dir: string): Plan {
  let meta: Plan;
  try {
    meta = JSON.parse(fs.readFileSync(path.join(dir, META), 'utf8')) as Plan;
  } catch (e) {
    throw new BadInput(`${dir} has no readable ${META} (${(e as Error).message}); emit the plan with --to playwright first`);
  }
  const plan: Plan = { ...meta, schema: meta.schema || 'proofstack.plan/v1', scenarios: [] };
  const seen = new Map<string, string>();
  for (const name of specs(dir)) {
    const sc = readSpec(name, fs.readFileSync(path.join(dir, name), 'utf8'));
    const other = seen.get(sc.id);
    if (other) throw new BadInput(`${name} and ${other} both hold scenario ${sc.id}; give each test its own id`);
    seen.set(sc.id, name);
    plan.scenarios.push(sc);
  }
  return plan;
}
