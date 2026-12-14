// record plays a storyboard on a page in Chromium and takes a screenshot
// for each frame. Proofstack writes the storyboard (core/record) and turns
// the screenshots into a GIF, an MP4 or a folder of PNGs; this side only
// does what it is told:
//
//   top     scroll to the top of the page
//   scroll  scroll an element (by id) to the middle of the window, taking
//           `frames` screenshots on the way, `ms` each
//   open    open a <details> element (by id) and mark it as the focus
//   hold    take one screenshot shown for `ms`
//
// A `caption` on any action shows in a bar at the bottom of the window from
// then on. Captions are set as text, never as HTML.
import * as fs from 'fs';
import * as path from 'path';
import { pathToFileURL } from 'url';
import { BadInput, MissingTool } from './plan';

export interface Action {
  do: 'top' | 'scroll' | 'open' | 'hold';
  target?: string;
  frames?: number;
  ms?: number;
  caption?: string;
}

export interface RecordRequest {
  page: string;
  out: string;
  width?: number;
  height?: number;
  actions: Action[];
}

export interface Frame {
  file: string;
  ms: number;
}

const missingBrowser = /Executable doesn't exist|Please run the following command to download new browsers/;

/** CAPTION_CSS draws the caption bar and the focus ring. */
const CAPTION_CSS = `
#ps-rec-caption{position:fixed;left:0;right:0;bottom:0;z-index:2147483647;padding:10px 18px;
  font:600 15px/1.4 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;color:#fff;
  background:rgba(13,17,23,.92);border-top:1px solid rgba(255,255,255,.12);letter-spacing:.1px}
#ps-rec-caption:empty{display:none}
.ps-rec-focus{outline:3px solid #79c0ff;outline-offset:-3px;border-radius:8px}
html{scroll-behavior:auto !important}`;

/** check refuses a request the player can't follow. */
export function check(req: RecordRequest): void {
  if (!req || typeof req.page !== 'string' || !path.isAbsolute(req.page)) throw new BadInput('give page as an absolute path');
  if (typeof req.out !== 'string' || !path.isAbsolute(req.out)) throw new BadInput('give out as an absolute folder path');
  if (!Array.isArray(req.actions) || req.actions.length === 0) throw new BadInput('give at least one action');
  if (!fs.existsSync(req.page)) throw new BadInput(`no page at ${req.page}`);
  for (const [i, a] of req.actions.entries()) {
    if (!['top', 'scroll', 'open', 'hold'].includes(a.do)) throw new BadInput(`action ${i + 1}: unknown do ${JSON.stringify(a.do)}`);
    if ((a.do === 'scroll' || a.do === 'open') && !a.target) throw new BadInput(`action ${i + 1}: ${a.do} needs a target`);
  }
}

/** easeInOut makes scrolling start and stop gently. */
export function easeInOut(t: number): number {
  return t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2;
}

export async function record(req: RecordRequest): Promise<{ frames: Frame[] }> {
  check(req);
  // Loaded here so caps, emit and parse don't pay for it.
  const { chromium } = await import('@playwright/test');
  const width = req.width ?? 1280;
  const height = req.height ?? 800;
  fs.mkdirSync(req.out, { recursive: true });
  let browser;
  try {
    browser = await chromium.launch();
  } catch (e) {
    const msg = (e as Error).message;
    if (missingBrowser.test(msg)) {
      throw new MissingTool('Chromium is not installed: run `npx playwright install chromium` in adapters/playwright');
    }
    throw e;
  }
  const frames: Frame[] = [];
  try {
    const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 1, reducedMotion: 'reduce' });
    // The page is a local file; it has no reason to reach the network.
    await context.route(/^(?!file:)/, (route) => route.abort());
    const page = await context.newPage();
    await page.goto(pathToFileURL(req.page).href);
    await page.addStyleTag({ content: CAPTION_CSS });
    await page.evaluate(() => {
      const bar = document.createElement('div');
      bar.id = 'ps-rec-caption';
      document.body.appendChild(bar);
    });

    const shot = async (ms: number) => {
      const file = `f${String(frames.length + 1).padStart(4, '0')}.png`;
      await page.screenshot({ path: path.join(req.out, file), type: 'png' });
      frames.push({ file, ms: Math.max(20, Math.round(ms)) });
    };

    for (const a of req.actions) {
      if (a.caption !== undefined) {
        await page.evaluate((text) => {
          document.getElementById('ps-rec-caption')!.textContent = text;
        }, a.caption);
      }
      switch (a.do) {
        case 'top':
          await page.evaluate(() => window.scrollTo(0, 0));
          break;
        case 'open': {
          const found = await page.evaluate((id) => {
            const el = document.getElementById(id);
            if (!el) return false;
            if (el instanceof HTMLDetailsElement) el.open = true;
            document.querySelectorAll('.ps-rec-focus').forEach((e) => e.classList.remove('ps-rec-focus'));
            el.classList.add('ps-rec-focus');
            return true;
          }, a.target!);
          if (!found) process.stderr.write(`proofstack-playwright: record: no element with id ${a.target}; skipped\n`);
          break;
        }
        case 'scroll': {
          const to = await page.evaluate((id) => {
            const el = document.getElementById(id);
            if (!el) return null;
            const r = el.getBoundingClientRect();
            // The element's middle at the window's middle, or its top near
            // the top when it is taller than the window.
            const goal = r.height > window.innerHeight * 0.8 ? r.top - 24 : r.top + r.height / 2 - window.innerHeight / 2;
            const max = document.documentElement.scrollHeight - window.innerHeight;
            return { from: window.scrollY, to: Math.max(0, Math.min(max, window.scrollY + goal)) };
          }, a.target!);
          if (!to) {
            process.stderr.write(`proofstack-playwright: record: no element with id ${a.target}; skipped\n`);
            break;
          }
          const n = Math.max(1, a.frames ?? 1);
          for (let i = 1; i <= n; i++) {
            const y = to.from + (to.to - to.from) * easeInOut(i / n);
            await page.evaluate((y) => window.scrollTo(0, y), y);
            await shot(a.ms ?? 80);
          }
          break;
        }
        case 'hold':
          await shot(a.ms ?? 1000);
          break;
      }
    }
    await context.close();
  } finally {
    await browser.close();
  }
  return { frames };
}
