import { expect, test } from '@grafana/plugin-e2e';

import { ask, noPanelFails, picture } from './grafana';

test.describe.serial('the dashboards in the plugin', () => {
  test('are imported from the page of the data source', async ({ page }) => {
    await page.goto('/connections/datasources/edit/mcpd/dashboards');
    for (const title of ['Agents: cost and failures', 'mcpd daemon']) {
      const row = page.getByRole('row').filter({ hasText: title });
      await row.getByRole('button', { name: /^(re-)?import$/i }).click();
      await expect(row.getByRole('button', { name: 'Re-import' })).toBeVisible();
    }
  });

  test('show agents, with their variables', async ({ page }) => {
    await picture(page, 'agents', '/d/mcpd-agents', 1450, async () => {
      await expect(page.getByText('support_agent').first()).toBeVisible();
      await expect(page.getByText('claude-sonnet-4-5').first()).toBeVisible();
      await noPanelFails(page);
    });
    await page.goto('/d/mcpd-agents?var-model=gpt-4o');
    await expect(page.getByText('support_agent').first()).toBeVisible();
    await expect(page.getByText('claude-sonnet-4-5')).toHaveCount(0);
    await noPanelFails(page);
  });

  test('lead from a run to mcpd and to its trace', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 1450 });
    await page.goto('/d/mcpd-agents');
    const run = page.getByRole('link', { name: 'research_agent' }).first();
    await expect(run).toHaveAttribute('href', /\/app\?screen=runs&project=default&trace=[0-9a-f]{32}$/);
    const inMcpd = (await run.getAttribute('href')) ?? '';
    const trace = page.getByRole('link', { name: /^[0-9a-f]{32}$/ }).first();
    await page.goto((await trace.getAttribute('href')) ?? '');
    await expect(page.getByText('Service & Operation')).toBeVisible();
    await page.goto(inMcpd);
    await expect(page.getByText('web_search').first()).toBeVisible();
    await page.screenshot({ path: 'test-results/pictures/mcpd.png' });
  });

  test('show the daemon from its Prometheus metrics', async ({ page }) => {
    await picture(page, 'daemon', '/d/mcpd-daemon?from=now-5m&to=now', 1250, async () => {
      await expect(page.getByText('Audit lost')).toBeVisible();
      await expect(page.getByTestId('data-testid Panel status error')).toHaveCount(0);
    });
  });
});

test('a monitor of mcpd that fires is an annotation', async ({ request }) => {
  await expect(async () => {
    const { frames, error } = await ask(request, { queryType: 'monitors', history: true });
    expect(error).toBeUndefined();
    expect(frames[0].columns.title).toContain('Agents fail too often');
  }).toPass({ timeout: 100_000, intervals: [3000] });
  const now = await ask(request, { queryType: 'monitors' });
  expect(now.frames[0].columns.Condition).toContain('tripped');
});

test('an alert rule on cost fires for each model', async ({ request }) => {
  await expect(async () => {
    const answer = await request.get('/api/prometheus/grafana/api/v1/rules');
    const body: {
      data: {
        groups: Array<{
          rules: Array<{
            name: string;
            state: string;
            health: string;
            lastError?: string;
            alerts?: Array<{ labels: Record<string, string> }>;
          }>;
        }>;
      };
    } = await answer.json();
    const rule = body.data.groups.flatMap((g) => g.rules).find((r) => r.name.startsWith('Agents cost more'));
    expect(rule?.lastError ?? '').toBe('');
    expect(rule?.state).toBe('firing');
    expect(rule?.alerts?.map((a) => a.labels.model)).toContain('gpt-4o');
  }).toPass({ timeout: 100_000, intervals: [3000] });
});
