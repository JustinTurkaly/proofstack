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

/** secrets are the values of the variables Proofstack says are secret. */
function secrets(): string[] {
  let names: string[] = [];
  try {
    names = JSON.parse(process.env.PROOFSTACK_SECRET_VARS || '[]') as string[];
  } catch {
    names = [];
  }
  // As in Proofstack's own masking, values shorter than 4 characters are left alone.
  return names.map((n) => vars()[n]).filter((s): s is string => typeof s === 'string' && s.length >= 4);
}

/** hide replaces each secret in s. */
export function hide(s: string, list: string[]): string {
  for (const x of [...list].sort((a, b) => b.length - a.length)) s = s.split(x).join('••••');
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
  const list = secrets();
  const status = why === undefined ? 'passed' : 'failed';
  let caption = `${scenario} · ${name}`;
  if (why !== undefined) caption += ` · failed: ${failure(why)}`;
  caption = hide(caption, list);
  const file = `${slug(scenario)}-${slug(id)}.png`;
  try {
    const masked = await page.evaluate(markSecrets, list).catch(() => -1);
    if (masked < 0 && list.length) return; // the page could not be checked for secrets: no picture
    await page.evaluate(showCaption, caption).catch(() => undefined);
    await page.screenshot({
      path: path.join(dir, file),
      animations: 'disabled',
      caret: 'hide',
      timeout: 5000,
      mask: [page.locator('input[type=password]'), page.locator('[data-proofstack-mask]')],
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

/** markSecrets flags each field and text holding a secret, for the screenshot's mask. */
function markSecrets(list: string[]): number {
  const has = (s: string | null | undefined): boolean => !!s && list.some((x) => s.includes(x));
  let n = 0;
  const mark = (el: Element): void => {
    el.setAttribute('data-proofstack-mask', '');
    n++;
  };
  for (const el of Array.from(document.querySelectorAll('input, textarea, select'))) {
    if (has((el as HTMLInputElement).value)) mark(el);
  }
  const walk = document.createTreeWalker(document.body ?? document.documentElement, NodeFilter.SHOW_TEXT);
  for (let t = walk.nextNode(); t; t = walk.nextNode()) {
    if (has(t.nodeValue) && t.parentElement) mark(t.parentElement);
  }
  return n;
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
  for (const el of Array.from(document.querySelectorAll('[data-proofstack-mask]'))) el.removeAttribute('data-proofstack-mask');
}
