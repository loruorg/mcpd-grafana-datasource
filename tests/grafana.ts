import { type APIRequestContext, expect, type Page } from '@playwright/test';

import { type McpdQuery } from '../src/types';

export const DATASOURCE = { type: 'mcpd-mcpd-datasource', uid: 'mcpd' };

interface Frame {
  schema: { fields: Array<{ name: string; labels?: Record<string, string> }> };
  data: { values: unknown[][] };
}

/** Sends a query as a panel does, and gives back each frame with its columns by name. */
export async function ask(request: APIRequestContext, query: Omit<McpdQuery, 'refId'>, from = 'now-6h') {
  const answer = await request.post('/api/ds/query', {
    data: {
      from,
      to: 'now',
      queries: [{ refId: 'A', datasource: DATASOURCE, intervalMs: 300_000, maxDataPoints: 500, ...query }],
    },
  });
  const body: { results: Record<string, { error?: string; frames?: Frame[] }> } = await answer.json();
  const result = body.results.A;
  return {
    error: result.error,
    frames: (result.frames ?? []).map((frame) => ({
      labels: frame.schema.fields.map((f) => f.labels ?? {}),
      columns: Object.fromEntries(frame.schema.fields.map((f, i) => [f.name, frame.data.values[i]])),
    })),
  };
}

export async function noPanelFails(page: Page) {
  await expect(page.getByTestId('data-testid Panel status error')).toHaveCount(0);
  await expect(page.getByText('No data', { exact: true })).toHaveCount(0);
}

/** A picture of the page in both themes, for a person to look at. */
export async function picture(page: Page, name: string, url: string, height: number, settle: () => Promise<void>) {
  await page.setViewportSize({ width: 1440, height });
  // The menu at the side takes a fifth of the picture.
  await page.addInitScript(() => localStorage.setItem('grafana.navigation.docked', 'false'));
  for (const theme of ['light', 'dark']) {
    await page.goto(`${url}${url.includes('?') ? '&' : '?'}theme=${theme}`);
    await settle();
    await page.waitForTimeout(1500);
    await page.screenshot({ path: `test-results/pictures/${name}-${theme}.png` });
  }
}
