// These run the real comparison: it needs Playwright's test runner, which is
// a dependency, and no browser.
import { test } from 'node:test';
import * as assert from 'node:assert/strict';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import * as zlib from 'zlib';
import { BadInput } from '../plan';
import { checkPairs, compare, said } from '../compare';

/** png draws a plain picture with one square of another color in it. */
function png(width: number, height: number, square: [number, number, number]): Buffer {
  const rows: Buffer[] = [];
  for (let y = 0; y < height; y++) {
    const row = Buffer.alloc(1 + width * 3, 40);
    row[0] = 0;
    if (y >= 10 && y < 20) for (let x = 10; x < 20; x++) row.set(square, 1 + x * 3);
    rows.push(row);
  }
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const out = Buffer.alloc(body.length + 8);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(zlib.crc32(body), body.length + 4);
    return out;
  };
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  head.set([8, 2, 0, 0, 0], 8);
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', head), chunk('IDAT', zlib.deflateSync(Buffer.concat(rows))), chunk('IEND', Buffer.alloc(0)),
  ]);
}

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ps-compare-test-'));
const save = (name: string, bytes: Buffer) => {
  const file = path.join(dir, name);
  fs.writeFileSync(file, bytes);
  return file;
};
const red = save('red.png', png(60, 40, [200, 0, 0]));
const redder = save('redder.png', png(60, 40, [204, 0, 0]));
const wide = save('wide.png', png(80, 40, [200, 0, 0]));
const pair = (before: string, after: string, name: string) => ({ before, after, diff: path.join(dir, name) });

test('it counts every pixel that moved, however little, and draws them', () => {
  const { results } = compare({ pairs: [pair(red, red, 'd1.png'), pair(red, redder, 'd2.png'), pair(red, wide, 'd3.png')] });
  assert.deepEqual(results[0], { same: true, diff: false });
  assert.deepEqual(results[1], { same: false, diff: true, pixels: 100 });
  assert.equal(results[2].same, false);
  assert.equal(results[2].note, 'was 60 by 40, is 80 by 40');
  assert.equal(fs.existsSync(path.join(dir, 'd1.png')), false);
  assert.equal(fs.existsSync(path.join(dir, 'd2.png')), true);
  assert.equal(fs.existsSync(path.join(dir, 'd3.png')), true);
});

test('a threshold lets a small change of color pass', () => {
  assert.deepEqual(compare({ pairs: [pair(red, redder, 'd4.png')], threshold: 0.2 }).results, [{ same: true, diff: false }]);
});

test('no pairs is no work', () => {
  assert.deepEqual(compare({ pairs: [] }), { results: [] });
});

test('it refuses what it cannot compare', () => {
  assert.throws(() => checkPairs({ pairs: [pair('red.png', red, 'd.png')] }), BadInput);
  assert.throws(() => checkPairs({ pairs: [pair(path.join(dir, 'none.png'), red, 'd.png')] }), BadInput);
  assert.throws(() => checkPairs({ pairs: [], threshold: 2 }), BadInput);
});

test('it says why a check gave no number', () => {
  assert.deepEqual(said('Error: something else\nmore'), { note: 'something else' });
});
