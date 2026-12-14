// Tests for the parts of the spec runtime that need no browser: hiding
// secrets in a recording's captions, and saying why a step failed.
import { test } from 'node:test';
import * as assert from 'node:assert/strict';
import * as fs from 'fs';
import * as path from 'path';
import * as ts from 'typescript';

const RUNTIME = path.join(__dirname, '..', '..', 'runtime', 'proofstack.ts');

/** load compiles the runtime the way Playwright would and returns its exports. */
function load(): { hide: (s: string, list: string[]) => string; failure: (e: unknown) => string } {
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
});

test('failure says what was expected and what came back', () => {
  const { failure } = load();
  const err = new Error('expect(locator).toHaveText(expected) failed\n\nLocator: locator(\'#out\')\nExpected: "Hello Ada (Small)"\nReceived: "Hello Ada (Large)"\nTimeout: 5000ms');
  assert.equal(failure(err), 'expected "Hello Ada (Small)", got "Hello Ada (Large)"');
  assert.equal(failure(new Error('Error: locator.click: Timeout 5000ms exceeded.\nCall log:\n- waiting')), 'locator.click: Timeout 5000ms exceeded.');
  assert.equal(failure(undefined), 'it stopped');
});
