// The parts of Plan IR and Run IR this back end reads and writes. The full
// schemas are in the Proofstack repo, under schema/.

export interface Plan {
  schema: string;
  title: string;
  ticket?: string;
  spec?: string;
  target?: { base_url?: string };
  vars?: Var[];
  scenarios: Scenario[];
}

export interface Var {
  name: string;
  value?: string;
  secret?: boolean;
}

export interface Scenario {
  id: string;
  title: string;
  summary?: string;
  covers?: string[];
  critical?: boolean;
  source?: Source;
  steps: Step[];
}

export interface Source {
  file: string;
  line?: number;
}

export interface Step {
  id: string;
  kind: string;
  name: string;
  covers?: string[];
  critical?: boolean;
  request?: unknown;
  ui?: UI;
  cli?: unknown;
  wait?: unknown;
  native?: Native;
  expect?: Expect[];
  capture?: unknown[];
  retry?: unknown;
  source?: Source;
}

export interface UI {
  action: string;
  target?: UITarget;
  value?: string;
  url?: string;
}

export interface UITarget {
  role?: string;
  name?: string;
  text?: string;
  test_id?: string;
}

export interface Native {
  format: string;
  code: string;
}

export interface Expect {
  subject: string;
  name?: string;
  path?: string;
  op: string;
  value?: unknown;
  not?: boolean;
  raw?: string;
}

export interface Gap {
  scenario: string;
  step?: string;
  message: string;
}

export interface File {
  name: string;
  content: string;
  exec?: boolean;
}

export interface Report {
  schema: 'proofstack.run/v1';
  plan: { title: string; ticket?: string };
  format: string;
  target?: string;
  started_at: string;
  duration_ms: number;
  status: string;
  summary: Summary;
  scenarios: RunScenario[];
}

export interface Summary {
  passed: number;
  failed: number;
  skipped: number;
  errored: number;
}

export interface RunScenario {
  id: string;
  title: string;
  status: string;
  duration_ms: number;
  steps: RunStep[];
}

export interface RunStep {
  id: string;
  name: string;
  status: string;
  duration_ms: number;
  expects?: ExpectResult[];
  error?: string;
  attachments?: Attachment[];
}

export interface ExpectResult {
  subject: string;
  path?: string;
  op: string;
  expected?: unknown;
  actual?: unknown;
  status: string;
  message?: string;
}

export interface Attachment {
  name: string;
  path: string;
  type?: string;
}

/** The name of this format, as Proofstack knows it. */
export const FORMAT = 'playwright';

/** What this back end can write and run, in Proofstack's caps names.
 * native covers plain Playwright code: parse keeps any line it can't type as
 * a native step or check, and emit writes it back as it was. emit still
 * refuses native code from another format, so claiming it lets lint pass a
 * hand-written spec without letting Hurl or curl code into one. */
export const CAPS = {
  kinds: ['ui', 'native'],
  subjects: ['element', 'native'],
  ops: ['contains', 'count', 'equals', 'exists', 'native'],
  features: ['not'],
};

/** META holds the plan's title, target and variables beside the specs. */
export const META = 'playwright-plan.json';

/** RUNTIME is the helper module every spec imports. */
export const RUNTIME = 'proofstack.ts';

/** BadInput is a problem with what Proofstack sent or with the folder: exit 2. */
export class BadInput extends Error {}

/** MissingTool is something to install, such as a browser: exit 3. */
export class MissingTool extends Error {}
