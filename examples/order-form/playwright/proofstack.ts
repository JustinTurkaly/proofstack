// Written by proofstack-playwright. The specs beside this file import it.
// It adds three things to @playwright/test:
//   v("{{base_url}}/page") fills in the plan's variables from PROOFSTACK_VARS.
//   step(id, name, body) is test.step that also fails when a soft check in
//   it failed, so a failed step stops the test and every check still shows.
//   When PROOFSTACK_RECORD_DIR is set (proofstack run --record), step()
//   takes a screenshot of the page after each step, with a caption, for a
//   recording of the flow. Clicks and typing are filmed too: a pointer
//   glides to what is clicked and shows the click, and text goes into a
//   field letter by letter. Secret values are hidden in every screenshot.
import { test as base, expect, type Locator, type Page } from '@playwright/test';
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
          pointer = undefined;
          filmActions(Object.getPrototypeOf(page.locator('html')) as Locator);
          await use();
          current = undefined;
          inStep = undefined;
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
    const [scenario, ...rest] = info.title.split(': ');
    inStep = { scenario, title: rest.join(': '), id, name };
    let thrown: unknown;
    try {
      await body();
    } catch (e) {
      thrown = e;
    }
    inStep = undefined;
    const failed = info.errors.length - before;
    if (recordDir && current) {
      const why = thrown ?? (failed > 0 ? info.errors[info.errors.length - 1] : undefined);
      await snap(recordDir, current, { scenario, title: rest.join(': '), id, name }, why);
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

/** Why is why a step failed: what was expected and what came back, when the error says, or its first line. */
export type Why = { expected?: string; got?: string; text: string };

/** reason reads why a step failed out of its error. */
export function reason(e: unknown): Why {
  const text = String((e as { message?: string })?.message ?? e ?? '').replace(/\u001b\[[0-9;]*m/g, '');
  const want = text.match(/^Expected(?: string| pattern)?:\s*(.*)$/m);
  const got = text.match(/^Received(?: string)?:\s*(.*)$/m);
  if (want && got) {
    const expected = want[1].trim();
    return { expected, got: got[1].trim(), text: `expected ${expected}, got ${got[1].trim()}` };
  }
  return { text: text.replace(/^Error: /, '').split('\n').find((l) => l.trim())?.trim().slice(0, 160) ?? 'it stopped' };
}

/** failure says in one line why a step failed: expected and got, when the error says. */
export function failure(e: unknown): string {
  return reason(e).text;
}

const slug = (s: string): string => s.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'x';

/** Where a picture belongs: its scenario and step. */
type At = { scenario: string; title: string; id: string; name: string };

/** The step running now, while its body runs. Actions are filmed only then. */
let inStep: At | undefined;

/** Where the pointer was last drawn, in the page's viewport. */
let pointer: { x: number; y: number } | undefined;

let motionCount = 0;

/** Chrome is what the recording draws over the page: which step, how it went, and the pointer. */
type Chrome = {
  scenario: string;
  title: string;
  step: string;
  name: string;
  status: 'running' | 'passed' | 'failed';
  why?: Why;
  key?: string;
  pointer?: { x: number; y: number; click: number };
};

/** snap takes the step's picture as it ends and lists it in frames.jsonl. It never fails the test. */
async function snap(dir: string, page: Page, at: At, why: unknown): Promise<void> {
  // Let a step that started loading a page finish, so the page checked is
  // the page in the picture.
  await page.waitForLoadState('load', { timeout: 3000 }).catch(() => undefined);
  await shoot(dir, page, at, why === undefined ? 'passed' : 'failed', why === undefined ? undefined : reason(why));
}

/**
 * shoot takes one picture of the page with the recording's chrome drawn
 * over it, and lists it in frames.jsonl. ms is set for a picture taken
 * during a step: how long the clip shows it. It never fails the test.
 */
async function shoot(
  dir: string,
  page: Page,
  at: At,
  status: Chrome['status'],
  why?: Why,
  ms?: number,
  extra: Pick<Chrome, 'key' | 'pointer'> = {},
): Promise<boolean> {
  const list = secrets(process.env.PROOFSTACK_SECRET_VARS, vars());
  if (list === undefined) return false;
  let caption = `${at.scenario} · ${at.name}`;
  if (status === 'failed' && why) caption += ` · failed: ${why.text}`;
  caption = hide(caption, list);
  const chrome: Chrome = {
    scenario: hide(at.scenario, list),
    title: hide(at.title, list),
    step: hide(at.id, list),
    name: hide(at.name, list),
    status,
    pointer: pointer && { x: pointer.x, y: pointer.y, click: 0 },
    ...extra,
  };
  if (why) chrome.why = { text: hide(why.text, list), expected: why.expected && hide(why.expected, list), got: why.got && hide(why.got, list) };
  const file = ms ? `${slug(at.scenario)}-${slug(at.id)}-r${test.info().retry}-m${String(++motionCount).padStart(4, '0')}.png` : `${slug(at.scenario)}-${slug(at.id)}.png`;
  try {
    const masked = await page.evaluate(markSecrets, forms(list)).catch(() => -1);
    if (masked < 0 && list.length) return false; // the page could not be checked for secrets: no picture
    await page.evaluate(drawChrome, chrome).catch(() => undefined);
    // Check again just before the picture: if the page changed since, skip it.
    if (list.length && (await page.evaluate(markSecrets, forms(list)).catch(() => -1)) !== masked) return false;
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
    const line: Record<string, unknown> = { scenario: at.scenario, step: at.id, status, file, caption, masked: Math.max(masked, 0) };
    if (ms) line.ms = Math.round(ms);
    fs.appendFileSync(path.join(dir, 'frames.jsonl'), JSON.stringify(line) + '\n');
    return true;
  } catch {
    // A page that closed or hung leaves this picture out of the recording.
    return false;
  } finally {
    await page.evaluate(clearMarks).catch(() => undefined);
  }
}

// Filming actions. While a step runs, a click shows the pointer gliding to
// the element, a short pause and a ripple; typing into a plain text field
// goes in letter by letter. The pacing is fixed, so the same run films the
// same way every time. The action itself is Playwright's own, unchanged,
// except that text is typed rather than pasted in; if typing leaves the
// field holding anything but the text, it is filled the usual way. Typing
// can still differ from fill for a field that acts on each key, such as one
// that searches as you type; set PROOFSTACK_RECORD_TYPE=0 to fill fields
// whole while recording. Actions through page.click(selector) and element
// handles are not filmed.

const ease = (t: number): number => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);

/** filming says where to film an action on this locator, or undefined to leave it alone. */
async function filming(loc: Locator, opts?: unknown): Promise<{ page: Page; at: At; x: number; y: number } | undefined> {
  const at = inStep;
  if (!recordDir || !current || !at || loc.page() !== current) return undefined;
  if (secrets(process.env.PROOFSTACK_SECRET_VARS, vars()) === undefined) return undefined;
  // A forced or trial action is left alone, as is an element not on screen
  // yet: the action waits for it as it always does.
  const o = (opts ?? {}) as { force?: boolean; trial?: boolean };
  if (o.force || o.trial) return undefined;
  try {
    if (!(await loc.isVisible())) return undefined;
    await loc.scrollIntoViewIfNeeded({ timeout: 2000 });
    const box = await loc.boundingBox({ timeout: 2000 });
    if (!box) return undefined;
    return { page: current, at, x: box.x + box.width / 2, y: box.y + box.height / 2 };
  } catch {
    // No single element yet: the action itself says why.
    return undefined;
  }
}

/** glide films the pointer moving to x, y and resting there a moment. */
async function glide(page: Page, at: At, x: number, y: number): Promise<void> {
  const vp = page.viewportSize() ?? { width: 1280, height: 800 };
  const from = pointer ?? { x: vp.width / 2, y: vp.height - 140 };
  const dist = Math.hypot(x - from.x, y - from.y);
  const n = dist < 4 ? 0 : Math.min(9, Math.max(4, Math.round(dist / 90)));
  for (let i = 1; i <= n; i++) {
    const t = ease(i / n);
    pointer = { x: from.x + (x - from.x) * t, y: from.y + (y - from.y) * t };
    await shoot(recordDir!, page, at, 'running', undefined, 45);
  }
  pointer = { x, y };
  await shoot(recordDir!, page, at, 'running', undefined, 260);
}

/** press films the click going down, before the action. */
async function press(page: Page, at: At): Promise<void> {
  await shoot(recordDir!, page, at, 'running', undefined, 110, { pointer: pointer && { ...pointer, click: 1 } });
}

/** release films the ripple spreading after the action. */
async function release(page: Page, at: At): Promise<void> {
  await shoot(recordDir!, page, at, 'running', undefined, 140, { pointer: pointer && { ...pointer, click: 2 } });
}

/** pace is how long the clip lingers on a typed letter: steady, a little longer after a space or a mark. */
export function pace(ch: string, i: number): number {
  const vary = ((ch.charCodeAt(0) * 31 + i * 17) % 50) - 20; // -20..29 ms, the same every run
  return 85 + vary + (/[\s.,!?@:;-]/.test(ch) ? 70 : 0);
}

/** typable says whether text can be typed into the field: a plain text field, not a password, and the text holds no secret. */
async function typable(loc: Locator, value: string): Promise<boolean> {
  if (process.env.PROOFSTACK_RECORD_TYPE === '0') return false;
  const list = secrets(process.env.PROOFSTACK_SECRET_VARS, vars()) ?? [];
  if (hide(value, list) !== value || value.length === 0 || value.length > 400) return false;
  // A tab moves on and, in a one-line field, a new line sends the form: fill does neither.
  if (/\t/.test(value)) return false;
  return loc
    .evaluate(
      (el, { length, newline }) => {
        const tag = el.tagName;
        const f = el as HTMLInputElement | HTMLTextAreaElement;
        if (f.readOnly || (f.maxLength >= 0 && length > f.maxLength)) return false;
        if (tag === 'TEXTAREA') return true;
        if (tag !== 'INPUT' || newline) return false;
        return ['text', 'search', 'email', 'url', 'tel', ''].includes(f.getAttribute('type')?.toLowerCase() ?? '');
      },
      { length: value.length, newline: /[\r\n]/.test(value) },
      { timeout: 2000 },
    )
    .catch(() => false);
}

let filmed = false;

/** filmActions wraps the locator's actions, once, so they are filmed while recording. */
function filmActions(proto: Locator): void {
  if (filmed) return;
  filmed = true;
  const p = proto as unknown as Record<string, (...a: unknown[]) => Promise<unknown>>;
  const wrapClick = (name: string): void => {
    const orig = p[name];
    if (typeof orig !== 'function') return;
    p[name] = async function (this: Locator, ...args: unknown[]) {
      const f = await filming(this, name === 'selectOption' ? args[1] : args[0]);
      if (!f) return orig.apply(this, args);
      await glide(f.page, f.at, f.x, f.y);
      await press(f.page, f.at);
      const out = await orig.apply(this, args);
      await release(f.page, f.at);
      return out;
    };
  };
  for (const name of ['click', 'dblclick', 'check', 'uncheck', 'tap', 'selectOption']) wrapClick(name);

  const hover = p.hover;
  if (typeof hover === 'function') {
    p.hover = async function (this: Locator, ...args: unknown[]) {
      const f = await filming(this, args[0]);
      if (f) await glide(f.page, f.at, f.x, f.y);
      return hover.apply(this, args);
    };
  }

  const keyPress = p.press;
  if (typeof keyPress === 'function') {
    p.press = async function (this: Locator, ...args: unknown[]) {
      const f = await filming(this, args[1]);
      if (!f) return keyPress.apply(this, args);
      await glide(f.page, f.at, f.x, f.y);
      const key = hide(String(args[0] ?? ''), secrets(process.env.PROOFSTACK_SECRET_VARS, vars()) ?? []);
      await shoot(recordDir!, f.page, f.at, 'running', undefined, 420, { key });
      return keyPress.apply(this, args);
    };
  }

  const fill = p.fill;
  if (typeof fill === 'function') {
    p.fill = async function (this: Locator, ...args: unknown[]) {
      const f = await filming(this, args[1]);
      if (!f) return fill.apply(this, args);
      const value = String(args[0] ?? '');
      await glide(f.page, f.at, f.x, f.y);
      await press(f.page, f.at);
      if (!(await typable(this, value))) {
        const out = await fill.apply(this, args);
        await release(f.page, f.at);
        return out;
      }
      await fill.call(this, '', args[1]);
      await release(f.page, f.at);
      // Long text goes in a few letters at a time, so the clip stays short.
      const size = Math.max(1, Math.ceil(value.length / 28));
      try {
        for (let i = 0; i < value.length; i += size) {
          const chunk = value.slice(i, i + size);
          await this.pressSequentially(chunk, { timeout: 5000 });
          let ms = 0;
          for (let j = 0; j < chunk.length; j++) ms += pace(chunk[j], i + j);
          await shoot(recordDir!, f.page, f.at, 'running', undefined, ms);
        }
        if ((await this.inputValue({ timeout: 2000 })) === value) return;
      } catch {
        // Fall through: fill the usual way.
      }
      return fill.apply(this, args);
    };
  }
}

// These run in the page.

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

/**
 * drawChrome draws the recording's chrome over the page: a card with the
 * step and how it went, a panel saying what a failed step expected and
 * got, a key being pressed, and the pointer. Text goes in as text, never
 * as markup. Nothing in it takes a click.
 */
function drawChrome(c: Chrome): void {
  const ns = 'http://www.w3.org/2000/svg';
  const el = (tag: string, style: string, text?: string): HTMLElement => {
    const e = document.createElement(tag);
    e.setAttribute('style', style);
    if (text !== undefined) e.textContent = text;
    return e;
  };
  const font = "font-family:Inter,ui-sans-serif,system-ui,-apple-system,'Segoe UI',sans-serif;";
  const mono = "font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;";
  const root = el('div', 'position:fixed;inset:0;z-index:2147483647;pointer-events:none;' + font);
  root.id = 'proofstack-caption';
  const tone = c.status === 'failed' ? '#F85149' : c.status === 'passed' ? '#3FB950' : '#58A6FF';

  // The step card, bottom left.
  const card = el(
    'div',
    'position:absolute;left:24px;bottom:24px;max-width:min(720px,calc(100% - 48px));box-sizing:border-box;' +
      'background:rgba(15,18,24,.9);border:1px solid rgba(255,255,255,.09);border-radius:14px;' +
      'box-shadow:0 12px 32px rgba(0,0,0,.35),0 2px 6px rgba(0,0,0,.25);padding:12px 16px 13px;color:#E6EDF3;' +
      `border-left:3px solid ${tone};`,
  );
  const top = el('div', 'display:flex;align-items:center;gap:8px;margin-bottom:5px;min-width:0');
  top.appendChild(el('span', mono + 'font-size:11.5px;font-weight:600;letter-spacing:.02em;color:#C9D1D9;background:rgba(255,255,255,.08);border-radius:6px;padding:2px 7px;flex:none', c.step));
  top.appendChild(el('span', 'font-size:12px;color:#8B949E;white-space:nowrap;overflow:hidden;text-overflow:ellipsis', c.title ? `${c.scenario} · ${c.title}` : c.scenario));
  card.appendChild(top);
  const line = el('div', 'display:flex;align-items:center;gap:9px;min-width:0');
  const mark = el('span', `flex:none;width:18px;height:18px;border-radius:50%;background:${tone};color:#0D1117;font-size:12px;font-weight:800;line-height:18px;text-align:center`, c.status === 'failed' ? '!' : c.status === 'passed' ? '✓' : '');
  if (c.status === 'running') mark.setAttribute('style', mark.getAttribute('style') + `;width:10px;height:10px;margin:0 4px;box-shadow:0 0 0 4px rgba(88,166,255,.25)`);
  line.appendChild(mark);
  line.appendChild(el('span', 'font-size:16px;font-weight:600;line-height:1.35;white-space:nowrap;overflow:hidden;text-overflow:ellipsis', c.name));
  card.appendChild(line);

  // What a failed step expected and got.
  if (c.status === 'failed' && c.why) {
    const box = el('div', 'margin-top:10px;padding:10px 12px;border-radius:10px;background:rgba(248,81,73,.1);border:1px solid rgba(248,81,73,.3);display:grid;grid-template-columns:auto 1fr;gap:4px 12px;align-items:baseline');
    const row = (label: string, value: string, color: string): void => {
      box.appendChild(el('span', 'font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:#8B949E', label));
      box.appendChild(el('span', mono + `font-size:13px;color:${color};white-space:pre-wrap;word-break:break-word`, value));
    };
    if (c.why.expected !== undefined && c.why.got !== undefined) {
      row('Expected', c.why.expected, '#7EE787');
      row('Got', c.why.got, '#FFA198');
    } else {
      row('Error', c.why.text, '#FFA198');
    }
    card.appendChild(box);
  }
  root.appendChild(card);

  // A key being pressed, beside the pointer.
  if (c.key && c.pointer) {
    root.appendChild(
      el(
        'div',
        mono + `position:absolute;left:${c.pointer.x + 22}px;top:${c.pointer.y - 34}px;padding:4px 10px;border-radius:7px;` +
          'background:#F6F8FA;color:#1F2328;font-size:13px;font-weight:700;border:1px solid #D0D7DE;box-shadow:0 2px 0 #D0D7DE,0 6px 16px rgba(0,0,0,.25)',
        c.key,
      ),
    );
  }

  // The pointer, with a ripple while it clicks.
  if (c.pointer) {
    const { x, y, click } = c.pointer;
    if (click) {
      const size = click === 1 ? 26 : 54;
      root.appendChild(
        el(
          'div',
          `position:absolute;left:${x - size / 2}px;top:${y - size / 2}px;width:${size}px;height:${size}px;border-radius:50%;` +
            (click === 1 ? 'background:rgba(88,166,255,.35);border:2px solid rgba(88,166,255,.9)' : 'background:rgba(88,166,255,.12);border:2px solid rgba(88,166,255,.45)'),
        ),
      );
    }
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('width', '22');
    svg.setAttribute('height', '28');
    svg.setAttribute('viewBox', '0 0 22 28');
    svg.setAttribute('style', `position:absolute;left:${x - 2}px;top:${y - 2}px;overflow:visible;filter:drop-shadow(0 2px 3px rgba(0,0,0,.35));transform-origin:2px 2px;transform:scale(${click === 1 ? 0.88 : 1})`);
    const arrow = document.createElementNS(ns, 'path');
    arrow.setAttribute('d', 'M2 2 L2 22 L7.5 16.8 L11.2 25.2 L14.6 23.7 L11 15.6 L18.6 15.6 Z');
    arrow.setAttribute('fill', '#FFFFFF');
    arrow.setAttribute('stroke', '#111418');
    arrow.setAttribute('stroke-width', '1.6');
    arrow.setAttribute('stroke-linejoin', 'round');
    svg.appendChild(arrow);
    root.appendChild(svg);
  }
  (document.body ?? document.documentElement).appendChild(root);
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
