// What the reporter writes for proofstack-playwright to read.

export interface CheckOut {
  title: string;
  error?: string;
}

export interface StepOut {
  title: string;
  duration: number;
  error?: string;
  checks: CheckOut[];
}

export interface TestOut {
  file: string;
  title: string;
  status: string;
  duration: number;
  errors: string[];
  steps: StepOut[];
  attachments: { name: string; path?: string; contentType: string }[];
}

export interface Results {
  tests: TestOut[];
  errors: string[];
  status: string;
}

// eslint-disable-next-line no-control-regex
const ansi = /\u001b\[[0-9;]*m/g;
/** clean takes the colour codes out of Playwright's messages. */
export const clean = (s: string | undefined): string => (s ?? '').replace(ansi, '');
