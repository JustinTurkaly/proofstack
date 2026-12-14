// Unit tests for the recorder's parts that need no browser. Filming itself
// runs in CI, where Chromium is installed.
import { test } from 'node:test';
import * as assert from 'node:assert/strict';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { BadInput } from '../plan';
import { check, easeInOut, RecordRequest } from '../record';

const page = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'ps-rec-')), 'evidence.html');
fs.writeFileSync(page, '<html><body><details id="SC-1.1"></details></body></html>');

const ok: RecordRequest = { page, out: '/tmp/frames', actions: [{ do: 'scroll', target: 'SC-1.1', frames: 3 }, { do: 'hold', ms: 500 }] };

test('a good storyboard passes the check', () => {
  assert.doesNotThrow(() => check(ok));
});

test('the check refuses what the player cannot follow', () => {
  const bad: Array<[string, Partial<RecordRequest>]> = [
    ['relative page', { page: 'evidence.html' }],
    ['missing page', { page: '/no/such/page.html' }],
    ['relative out', { out: 'frames' }],
    ['no actions', { actions: [] }],
    ['unknown action', { actions: [{ do: 'click' as 'hold' }] }],
    ['scroll without a target', { actions: [{ do: 'scroll' }] }],
    ['open without a target', { actions: [{ do: 'open' }] }],
  ];
  for (const [name, change] of bad) {
    assert.throws(() => check({ ...ok, ...change }), BadInput, name);
  }
});

test('scrolling eases in and out and ends where it should', () => {
  assert.equal(easeInOut(0), 0);
  assert.equal(easeInOut(0.5), 0.5);
  assert.equal(easeInOut(1), 1);
  assert.ok(easeInOut(0.1) < 0.1, 'starts slowly');
  assert.ok(easeInOut(0.9) > 0.9, 'stops slowly');
});
