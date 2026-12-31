// compare holds pairs of pictures against each other with Playwright's own
// picture check, toMatchSnapshot, and keeps the picture of what differs.
//
// That check only works inside a Playwright test, so this writes one small
// test per pair into a temporary folder and runs them. No browser starts.
import { spawnSync } from 'child_process';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { BadInput } from './plan';
import { clean } from './results';

export interface Pair {
  /** Absolute paths: the older picture, the newer one, and where to write the picture of what differs. */
  before: string;
  after: string;
  diff: string;
}

export interface CompareRequest {
  pairs: Pair[];
  /** How far a pixel's color may move before it counts, from 0 (any change) to 1. */
  threshold?: number;
}

export interface Compared {
  same: boolean;
  /** How many pixels differ, when the check said. */
  pixels?: number;
  /** What the check said when it gave no number, such as two sizes. */
  note?: string;
  /** Whether a picture of what differs was written. */
  diff: boolean;
}

/** checkPairs refuses a request the comparison can't follow. */
export function checkPairs(req: CompareRequest): void {
  if (!req || !Array.isArray(req.pairs)) throw new BadInput('give pairs as a list');
  const t = req.threshold ?? 0;
  if (typeof t !== 'number' || !(t >= 0 && t <= 1)) throw new BadInput('give threshold as a number from 0 to 1');
  for (const [i, p] of req.pairs.entries()) {
    for (const key of ['before', 'after', 'diff'] as const) {
      if (typeof p?.[key] !== 'string' || !path.isAbsolute(p[key])) throw new BadInput(`pair ${i + 1}: give ${key} as an absolute path`);
    }
    for (const key of ['before', 'after'] as const) {
      if (!fs.existsSync(p[key])) throw new BadInput(`pair ${i + 1}: no picture at ${p[key]}`);
    }
  }
}

/** said reads what a failed check printed: how many pixels, or why it couldn't count them. */
export function said(message: string): { pixels?: number; note?: string } {
  const text = clean(message);
  const count = text.match(/(\d+) pixels \(ratio/);
  const sizes = text.match(/Expected an image (\d+)px by (\d+)px, received (\d+)px by (\d+)px/);
  if (sizes) return { ...(count && { pixels: Number(count[1]) }), note: `was ${sizes[1]} by ${sizes[2]}, is ${sizes[3]} by ${sizes[4]}` };
  if (count) return { pixels: Number(count[1]) };
  const line = text.replace(/^Error: /, '').split('\n').find((l) => l.trim());
  return { note: line?.trim() ?? 'the pictures differ' };
}

const SPEC = `
const { test, expect } = require(process.env.PS_COMPARE_LIB);
const fs = require('fs');
const path = require('path');
const { pairs, threshold } = JSON.parse(fs.readFileSync(path.join(__dirname, 'request.json'), 'utf8'));
pairs.forEach((pair, i) => test(String(i), ({}, info) => {
  const out = { same: true, diff: false };
  try {
    expect(fs.readFileSync(pair.after)).toMatchSnapshot(i + '.png', { threshold, maxDiffPixels: 0 });
  } catch (e) {
    out.same = false;
    out.message = e.message;
    const made = info.attachments.find((a) => a.name.endsWith('-diff.png') && a.path);
    if (made) {
      fs.mkdirSync(path.dirname(pair.diff), { recursive: true });
      fs.copyFileSync(made.path, pair.diff);
      out.diff = true;
    }
  }
  fs.writeFileSync(path.join(__dirname, i + '.json'), JSON.stringify(out));
}));
`;

const CONFIG = `module.exports = {
  testDir: __dirname, testMatch: 'compare.spec.js', outputDir: __dirname + '/out', reporter: 'line',
  snapshotPathTemplate: '{testDir}/before/{arg}{ext}', updateSnapshots: 'none', fullyParallel: true,
};
`;

export function compare(req: CompareRequest): { results: Compared[] } {
  checkPairs(req);
  if (req.pairs.length === 0) return { results: [] };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'proofstack-compare-'));
  try {
    fs.mkdirSync(path.join(dir, 'before'));
    req.pairs.forEach((p, i) => fs.copyFileSync(p.before, path.join(dir, 'before', `${i}.png`)));
    fs.writeFileSync(path.join(dir, 'request.json'), JSON.stringify({ pairs: req.pairs, threshold: req.threshold ?? 0 }));
    fs.writeFileSync(path.join(dir, 'compare.spec.js'), SPEC);
    fs.writeFileSync(path.join(dir, 'playwright.config.js'), CONFIG);
    const cli = path.join(path.dirname(require.resolve('@playwright/test/package.json')), 'cli.js');
    const ran = spawnSync(process.execPath, [cli, 'test', '--config', path.join(dir, 'playwright.config.js')], {
      cwd: dir,
      encoding: 'utf8',
      maxBuffer: 64 * 1024 * 1024,
      env: { ...process.env, PS_COMPARE_LIB: require.resolve('@playwright/test') },
    });
    const results = req.pairs.map((_, i): Compared => {
      const file = path.join(dir, `${i}.json`);
      if (!fs.existsSync(file)) {
        const why = clean(`${ran.stdout}\n${ran.stderr}`).split('\n').filter((l) => l.trim()).slice(-6).join('\n');
        throw new Error(`the comparison of ${req.pairs[i].after} did not finish: ${why || ran.error?.message}`);
      }
      const { message, ...rest } = JSON.parse(fs.readFileSync(file, 'utf8')) as Compared & { message?: string };
      return message === undefined ? rest : { ...rest, ...said(message) };
    });
    return { results };
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
