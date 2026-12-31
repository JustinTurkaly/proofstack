// proofstack-playwright speaks Proofstack's plugin protocol (version 1):
//
//   proofstack-playwright caps        -> {"protocol": 1, "caps": {...}}
//   proofstack-playwright emit        Plan IR on stdin -> {"files": [...], "gaps": [...]}
//   proofstack-playwright parse DIR   -> Plan IR
//   proofstack-playwright run DIR     {"vars": {...}} on stdin -> Run IR
//   proofstack-playwright record      {"page", "out", "actions"} on stdin -> {"frames": [...]}
//   proofstack-playwright compare     {"pairs", "threshold"} on stdin -> {"results": [...]}
//
// record and compare are extras, not part of protocol 1: Proofstack uses
// record to film the evidence page for a recorded walkthrough (see
// src/record.ts), and compare to find what changed between two folders of
// pictures (see src/compare.ts).
//
// Exit 2 means bad input, exit 3 a missing tool such as the browser.
import * as fs from 'fs';
import * as path from 'path';
import { compare, CompareRequest } from './compare';
import { emit } from './emit';
import { parse } from './parse';
import { BadInput, CAPS, MissingTool, Plan } from './plan';
import { record, RecordRequest } from './record';
import { run } from './run';

const RUNTIME_DIR = path.join(__dirname, '..', 'runtime');

function stdinJSON<T>(): T {
  const text = fs.readFileSync(0, 'utf8');
  try {
    return JSON.parse(text) as T;
  } catch (e) {
    throw new BadInput(`stdin is not JSON: ${(e as Error).message}`);
  }
}

function folder(args: string[]): string {
  if (args.length !== 1 || !path.isAbsolute(args[0])) throw new BadInput('give one absolute folder path');
  return args[0];
}

async function handle(args: string[]): Promise<unknown> {
  const [cmd, ...rest] = args;
  switch (cmd) {
    case 'caps':
      return { protocol: 1, caps: CAPS };
    case 'emit': {
      const plan = stdinJSON<Plan>();
      if (!Array.isArray(plan.scenarios)) throw new BadInput('stdin is not a Plan IR document: it has no scenarios');
      return emit(plan, RUNTIME_DIR);
    }
    case 'parse':
      return parse(folder(rest));
    case 'run': {
      const dir = folder(rest);
      const req = stdinJSON<{ vars?: Record<string, string> }>();
      return run(dir, req.vars ?? {});
    }
    case 'record':
      return record(stdinJSON<RecordRequest>());
    case 'compare':
      return compare(stdinJSON<CompareRequest>());
  }
  throw new BadInput('usage: proofstack-playwright caps | emit | parse DIR | run DIR | record | compare');
}

export async function main(args: string[]): Promise<void> {
  try {
    process.stdout.write(JSON.stringify(await handle(args)));
  } catch (e) {
    const err = e as Error;
    process.stderr.write(`proofstack-playwright: ${err.message}\n`);
    process.exitCode = err instanceof MissingTool ? 3 : err instanceof BadInput ? 2 : 1;
  }
}
