// Shared helpers for the fixture's specs, the way a real suite keeps them.
import type { Page } from '@playwright/test';
import { v } from './proofstack';

/** openForm opens the order form. */
export async function openForm(page: Page): Promise<void> {
  await page.goto(v('{{base_url}}/form.html'));
}
