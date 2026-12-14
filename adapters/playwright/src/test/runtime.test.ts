// Tests for the parts of the spec runtime that need no browser: hiding
// secrets in a recording's captions, and saying why a step failed.
import { test } from 'node:test';
import * as assert from 'node:assert/strict';
import * as fs from 'fs';
import * as path from 'path';
import * as ts from 'typescript';

const RUNTIME = path.join(__dirname, '..', '..', 'runtime', 'proofstack.ts');

/** load compiles the runtime the way Playwright would and returns its exports. */
function load(): {
  hide: (s: string, list: string[]) => string;
  failure: (e: unknown) => string;
  secrets: (env: string | undefined, values: Record<string, string>) => string[] | undefined;
  reason: (e: unknown) => { expected?: string; got?: string; text: string };
  pace: (ch: string, i: number) => number;
} {
  const out = ts.transpileModule(fs.readFileSync(RUNTIME, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true },
  }).outputText;
  const mod = { exports: {} as Record<string, unknown> };
  // Resolve its imports from the adapter's own node_modules.
  const req = require('module').createRequire(RUNTIME) as NodeRequire;
  new Function('require', 'module', 'exports', out)(req, mod, mod.exports);
  return mod.exports as ReturnType<typeof load>;
}

test('hide takes every secret out of a caption, the longest first', () => {
  const { hide } = load();
  assert.equal(hide('SC-1 · got tok-1234 and tok-12345', ['tok-1234', 'tok-12345']), 'SC-1 · got •••• and ••••');
  assert.equal(hide('nothing here', []), 'nothing here');
  // Playwright's errors show strings escaped, and patterns with backslashes.
  assert.equal(hide('Expected: "a\\"b-9876"', ['a"b-9876']), 'Expected: "••••"');
  assert.equal(hide('Expected pattern: /tok\\.1234/', ['tok.1234']), 'Expected pattern: /••••/');
});

test('secrets: no list or a bad one means no screenshots; an empty list means none to hide', () => {
  const { secrets } = load();
  const values = { code: 'GIFT-0000', pin: '12', base_url: 'http://x' };
  assert.deepEqual(secrets('["code","pin","missing"]', values), ['GIFT-0000']);
  assert.deepEqual(secrets('[]', values), []);
  assert.equal(secrets('null', values), undefined);
  assert.equal(secrets(undefined, values), undefined);
  assert.equal(secrets('{"code":1}', values), undefined);
  assert.equal(secrets('not json', values), undefined);
});

test('failure says what was expected and what came back', () => {
  const { failure } = load();
  const err = new Error('expect(locator).toHaveText(expected) failed\n\nLocator: locator(\'#out\')\nExpected: "Hello Ada (Small)"\nReceived: "Hello Ada (Large)"\nTimeout: 5000ms');
  assert.equal(failure(err), 'expected "Hello Ada (Small)", got "Hello Ada (Large)"');
  assert.equal(failure(new Error('Error: locator.click: Timeout 5000ms exceeded.\nCall log:\n- waiting')), 'locator.click: Timeout 5000ms exceeded.');
  assert.equal(failure(undefined), 'it stopped');
});

test('reason splits a failed check into what was expected and what came back', () => {
  const { reason } = load();
  const err = new Error('Expected: "Hello Ada (Small)"\nReceived: "Hello Ada (Large)"');
  assert.deepEqual(reason(err), { expected: '"Hello Ada (Small)"', got: '"Hello Ada (Large)"', text: 'expected "Hello Ada (Small)", got "Hello Ada (Large)"' });
  assert.deepEqual(reason(new Error('boom')), { text: 'boom' });
});

test('pace types at a steady, slightly varied speed, the same every run', () => {
  const { pace } = load();
  const word = [...'Ada Lovelace'].map((c, i) => pace(c, i));
  assert.deepEqual(word, [...'Ada Lovelace'].map((c, i) => pace(c, i)));
  for (const ms of word) assert.ok(ms >= 65 && ms <= 185, `${ms}ms`);
  assert.ok(new Set(word).size > 3, 'letters should not all take the same time');
  assert.ok(pace(' ', 3) > pace('a', 3), 'a space takes a little longer');
});
