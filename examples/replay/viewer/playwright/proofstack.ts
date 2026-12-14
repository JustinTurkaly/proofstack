// Written by proofstack-playwright. The specs beside this file import it.
// It adds three things to @playwright/test:
//   v("{{base_url}}/page") fills in the plan's variables from PROOFSTACK_VARS.
//   step(id, name, body) is test.step that also fails when a soft check in
//   it failed, so a failed step stops the test and every check still shows.
//   When PROOFSTACK_RECORD_DIR is set (proofstack run --record), step()
//   takes a screenshot of the page after each step, with a caption, for a
//   recording of the flow. Secret values are hidden in the screenshot.
import { test as base, expect, type Page } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';

export { expect };

let values: Record<string, string> | undefined;

function vars(): Record<string, string> {
  if (values === undefined) {
    values = JSON.parse(process.env.PROOFSTACK_VARS || '{}') as Record<string, string>;
  }
  return values;
}

/** v fills in {{name}} from the JSON object in PROOFSTACK_VARS. */
export function v(text: string): string {
  return text.replace(/\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g, (_, name: string) => {
    const value = vars()[name];
    if (value === undefined) {
      throw new Error(`proofstack: no value for {{${name}}}; set it in vars.env or PROOFSTACK_VAR_${name}`);
    }
    return value;
  });
}

const recordDir = process.env.PROOFSTACK_RECORD_DIR;
let current: Page | undefined;

// When recording, an automatic fixture keeps hold of the test's page, so
// step() can take its picture.
export const test: typeof base = recordDir
  ? (base.extend<{ proofstackPage: void }>({
      proofstackPage: [
        async ({ page }, use) => {
          current = page;
          await use();
          current = undefined;
        },
        { auto: true },
      ],
    }) as unknown as typeof base)
  : base;

/** step runs one plan step as test.step, titled "ID: name". */
export async function step(id: string, name: string, body: () => Promise<void>): Promise<void> {
  await test.step(`${id}: ${name}`, async () => {
    const info = test.info();
    const before = info.errors.length;
    let thrown: unknown;
    try {
      await body();
    } catch (e) {
      thrown = e;
    }
    const failed = info.errors.length - before;
    if (recordDir && current) {
      const why = thrown ?? (failed > 0 ? info.errors[info.errors.length - 1] : undefined);
      await snap(recordDir, current, info.title.split(': ')[0], id, name, why);
    }
    if (thrown !== undefined) throw thrown;
    if (failed > 0) {
      throw new Error(`proofstack: ${failed} check${failed === 1 ? '' : 's'} failed in ${id}`);
    }
  });
}

/**
 * secrets are the values of the variables Proofstack says are secret, or
 * undefined when it didn't say: then no screenshot is taken, rather than one
 * that might show a secret.
 */
export function secrets(env: string | undefined, values: Record<string, string>): string[] | undefined {
  let names: unknown;
  try {
    names = JSON.parse(env ?? '');
  } catch {
    return undefined;
  }
  if (!Array.isArray(names)) return undefined;
  // As in Proofstack's own masking, values shorter than 4 characters are left alone.
  return names.map((n) => values[String(n)]).filter((s): s is string => typeof s === 'string' && s.length >= 4);
}

/** forms are the ways a secret can be written: as is, escaped in JSON, escaped in a pattern. */
function forms(list: string[]): string[] {
  const out = new Set<string>();
  for (const x of list) {
    out.add(x);
    out.add(JSON.stringify(x).slice(1, -1));
    out.add(x.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&'));
  }
  return [...out].sort((a, b) => b.length - a.length);
}

/** hide replaces each secret in s, in any of its written forms. */
export function hide(s: string, list: string[]): string {
  for (const x of forms(list)) s = s.split(x).join('••••');
  return s;
}

/** failure says in one line why a step failed: expected and got, when the error says. */
export function failure(e: unknown): string {
  const text = String((e as { message?: string })?.message ?? e ?? '').replace(/\u001b\[[0-9;]*m/g, '');
  const want = text.match(/^Expected(?: string| pattern)?:\s*(.*)$/m);
  const got = text.match(/^Received(?: string)?:\s*(.*)$/m);
  if (want && got) return `expected ${want[1].trim()}, got ${got[1].trim()}`;
  return text.replace(/^Error: /, '').split('\n').find((l) => l.trim())?.trim().slice(0, 160) ?? 'it stopped';
}

const slug = (s: string): string => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'x';

/** snap takes the step's picture and lists it in frames.jsonl. It never fails the test. */
async function snap(dir: string, page: Page, scenario: string, id: string, name: string, why: unknown): Promise<void> {
  const list = secrets(process.env.PROOFSTACK_SECRET_VARS, vars());
  if (list === undefined) return;
  const status = why === undefined ? 'passed' : 'failed';
  let caption = `${scenario} · ${name}`;
  if (why !== undefined) caption += ` · failed: ${failure(why)}`;
  caption = hide(caption, list);
  const file = `${slug(scenario)}-${slug(id)}.png`;
  try {
    // Let a step that started loading a page finish, so the page checked is
    // the page in the picture.
    await page.waitForLoadState('load', { timeout: 3000 }).catch(() => undefined);
    const masked = await page.evaluate(markSecrets, forms(list)).catch(() => -1);
    if (masked < 0 && list.length) return; // the page could not be checked for secrets: no picture
    await page.evaluate(showCaption, caption).catch(() => undefined);
    // Check again just before the picture: if the page changed since, skip it.
    if (list.length && (await page.evaluate(markSecrets, forms(list)).catch(() => -1)) !== masked) return;
    await page.screenshot({
      path: path.join(dir, file),
      animations: 'disabled',
      caret: 'hide',
      timeout: 5000,
      // Frames are not searched for secrets, so with secrets set they are covered whole.
      mask: [
        page.locator('input[type=password]'),
        page.locator('[data-proofstack-mask]'),
        ...(list.length ? [page.locator('iframe, frame')] : []),
      ],
      maskColor: '#3D4654',
    });
    fs.appendFileSync(path.join(dir, 'frames.jsonl'), JSON.stringify({ scenario, step: id, status, file, caption, masked: Math.max(masked, 0) }) + '\n');
  } catch {
    // A page that closed or hung leaves this step out of the recording.
  } finally {
    await page.evaluate(clearMarks).catch(() => undefined);
  }
}

// These three run in the page.

/**
 * markSecrets flags each field and text holding a secret, for the
 * screenshot's mask, and returns how many it flagged. It looks inside open
 * shadow roots, and finds text split across elements by marking the
 * innermost element whose text holds the secret. Frames are not searched:
 * snap covers them whole when any secret is set.
 */
function markSecrets(list: string[]): number {
  const has = (s: string | null | undefined): boolean => !!s && list.some((x) => s.includes(x));
  const marked = new Set<Element>();
  const mark = (el: Element): void => {
    // An option shows through its closed select.
    const target = el.closest('select') ?? el;
    target.setAttribute('data-proofstack-mask', '');
    marked.add(target);
  };
  // visit marks the innermost elements under el whose text holds a secret,
  // and says whether it found any.
  const visit = (el: Element): boolean => {
    if (!has(el.textContent)) return false;
    let inner = false;
    for (const child of Array.from(el.children)) if (visit(child)) inner = true;
    if (!inner) mark(el);
    return true;
  };
  const roots: (Document | ShadowRoot)[] = [document];
  for (let i = 0; i < roots.length; i++) {
    const root = roots[i];
    const all = Array.from(root.querySelectorAll('*'));
    for (const el of all) {
      if (el.shadowRoot) roots.push(el.shadowRoot);
      const f = el as HTMLInputElement;
      if ((f.tagName === 'INPUT' || f.tagName === 'TEXTAREA' || f.tagName === 'SELECT') && has(f.value)) mark(el);
      if (has(el.getAttribute('placeholder')) || has(el.getAttribute('value'))) mark(el);
    }
    if (root instanceof Document) {
      // Text sitting right in <body> counts too: then the body is masked.
      visit(root.body ?? root.documentElement);
    } else {
      let inner = false;
      for (const child of Array.from(root.children)) if (visit(child)) inner = true;
      // Text sitting right in a shadow root masks its host.
      if (!inner && has(root.textContent)) mark(root.host);
    }
  }
  return marked.size;
}

function showCaption(text: string): void {
  const bar = document.createElement('div');
  bar.id = 'proofstack-caption';
  bar.textContent = text;
  bar.setAttribute(
    'style',
    'position:fixed;left:0;right:0;bottom:0;z-index:2147483647;pointer-events:none;' +
      'background:rgba(13,17,23,.92);color:#E6EDF3;font:600 15px/1.4 system-ui,sans-serif;padding:10px 18px;' +
      'white-space:nowrap;overflow:hidden;text-overflow:ellipsis',
  );
  (document.body ?? document.documentElement).appendChild(bar);
}

function clearMarks(): void {
  document.getElementById('proofstack-caption')?.remove();
  const roots: (Document | ShadowRoot)[] = [document];
  for (let i = 0; i < roots.length; i++) {
    for (const el of Array.from(roots[i].querySelectorAll('*'))) {
      if (el.shadowRoot) roots.push(el.shadowRoot);
      el.removeAttribute('data-proofstack-mask');
    }
  }
}
