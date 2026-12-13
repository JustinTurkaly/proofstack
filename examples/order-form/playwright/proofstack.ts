// Written by proofstack-playwright. The specs beside this file import it.
// It adds two things to @playwright/test:
//   v("{{base_url}}/page") fills in the plan's variables from PROOFSTACK_VARS.
//   step(id, name, body) is test.step that also fails when a soft check in
//   it failed, so a failed step stops the test and every check still shows.
import { test, expect } from '@playwright/test';

export { test, expect };

let values: Record<string, string> | undefined;

/** v fills in {{name}} from the JSON object in PROOFSTACK_VARS. */
export function v(text: string): string {
  if (values === undefined) {
    values = JSON.parse(process.env.PROOFSTACK_VARS || '{}') as Record<string, string>;
  }
  return text.replace(/\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g, (_, name: string) => {
    const value = values![name];
    if (value === undefined) {
      throw new Error(`proofstack: no value for {{${name}}}; set it in vars.env or PROOFSTACK_VAR_${name}`);
    }
    return value;
  });
}

/** step runs one plan step as test.step, titled "ID: name". */
export async function step(id: string, name: string, body: () => Promise<void>): Promise<void> {
  await test.step(`${id}: ${name}`, async () => {
    const before = test.info().errors.length;
    await body();
    const failed = test.info().errors.length - before;
    if (failed > 0) {
      throw new Error(`proofstack: ${failed} check${failed === 1 ? '' : 's'} failed in ${id}`);
    }
  });
}
