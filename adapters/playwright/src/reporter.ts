// A Playwright reporter that writes what proofstack-playwright needs to
// build Run IR: each test's top-level test.step blocks, the expect() calls
// inside each, and the test's screenshots and errors.
import * as fs from 'fs';
import { CheckOut, Results, clean } from './results';
import type { FullResult, Reporter, TestCase, TestError, TestResult, TestStep } from '@playwright/test/reporter';

const message = (e: TestError | undefined): string | undefined => (e ? clean(e.message ?? e.value ?? 'unknown error') : undefined);

/** checks are the expect() calls in a step, in order, not counting nested test.step blocks. */
function checks(step: TestStep): CheckOut[] {
  const out: CheckOut[] = [];
  for (const s of step.steps) {
    if (s.category === 'expect') out.push({ title: s.title, error: message(s.error) });
    else if (s.category !== 'test.step') out.push(...checks(s));
  }
  return out;
}

export default class ProofstackReporter implements Reporter {
  private results: Results = { tests: [], errors: [], status: '' };

  constructor(private options: { outputFile: string }) {}

  printsToStdio(): boolean {
    return false;
  }

  onTestEnd(test: TestCase, result: TestResult): void {
    this.results.tests.push({
      file: test.location.file,
      title: test.title,
      status: result.status,
      duration: result.duration,
      errors: result.errors.map((e) => message(e)!),
      steps: result.steps
        .filter((s) => s.category === 'test.step')
        .map((s) => ({ title: s.title, duration: s.duration, error: message(s.error), checks: checks(s) })),
      attachments: result.attachments.map((a) => ({ name: a.name, path: a.path, contentType: a.contentType })),
    });
  }

  onError(error: TestError): void {
    this.results.errors.push(message(error)!);
  }

  onEnd(result: FullResult): void {
    this.results.status = result.status;
    fs.writeFileSync(this.options.outputFile, JSON.stringify(this.results, null, 2));
  }
}
