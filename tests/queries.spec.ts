import { expect, test } from '@grafana/plugin-e2e';

import { ask, DATASOURCE, picture } from './grafana';

test('cost by model is a line for each model, and the totals agree', async ({ request }) => {
  const query = {
    queryType: 'numbers',
    source: 'spans',
    groupBy: ['model'],
    measures: [{ agg: 'sum', field: 'cost', label: 'Cost' }],
  } as const;
  const lines = await ask(request, {
    ...query,
    measures: [...query.measures],
    groupBy: [...query.groupBy],
    format: 'series',
  });
  const totals = await ask(request, {
    ...query,
    measures: [...query.measures],
    groupBy: [...query.groupBy],
    format: 'totals',
  });
  expect(lines.error).toBeUndefined();
  const { model, Cost } = totals.frames[0].columns;
  expect(model).toEqual(expect.arrayContaining(['gpt-4o', 'gpt-4o-mini', 'claude-sonnet-4-5']));
  for (const [i, name] of (model as string[]).entries()) {
    const line = lines.frames.find((f) => f.labels[1].model === name);
    const sum = (line?.columns.Cost as number[]).reduce((a, b) => a + b, 0);
    expect(sum).toBeCloseTo((Cost as number[])[i], 1);
  }
});

test('a filter on a model reaches runs, and "All" is no filter', async ({ request }) => {
  const count = async (values: string[]) => {
    const { frames } = await ask(request, {
      queryType: 'numbers',
      format: 'totals',
      measures: [{ agg: 'count', label: 'Runs' }],
      filters: [{ field: 'model', op: 'eq', values }],
    });
    return Number(frames[0].columns.Runs[0]);
  };
  const all = await count(['*']);
  const some = await count(['gpt-4o']);
  expect(some).toBeGreaterThan(0);
  expect(all).toBeGreaterThan(some);
});

test('scores are lines for each scorer', async ({ request }) => {
  const { frames } = await ask(request, {
    queryType: 'numbers',
    source: 'scores',
    groupBy: ['scorer_id'],
    measures: [{ agg: 'mean', field: 'value', label: 'Mean score' }],
  });
  expect(frames.map((f) => f.labels[1].scorer_id)).toEqual(
    expect.arrayContaining(['faithfulness', 'answer_relevance'])
  );
});

test('a mistake in a query says what to change', async ({ request }) => {
  const wrong = await ask(request, { queryType: 'numbers', measures: [{ agg: 'sum', field: 'name' }] });
  expect(wrong.error).toMatch(/name is not a number/);
  const hidden = await ask(request, {
    queryType: 'numbers',
    source: 'spans',
    measures: [{ agg: 'count' }],
    groupBy: ['attributes.prompt'],
  });
  expect(hidden.error).toMatch(/An administrator can turn on/);
});

test('a run from the table opens as a trace, without its texts', async ({ page, request }) => {
  const runs = await ask(request, {
    queryType: 'runs',
    limit: 5,
    filters: [
      { field: 'outcome', op: 'eq', values: ['failed'] },
      { field: 'name', op: 'eq', values: ['refund_agent'] },
    ],
  });
  const traceId = String(runs.frames[0].columns['Trace ID'][0]);
  const run = await ask(request, { queryType: 'run', traceId });
  expect(JSON.stringify(run.frames)).not.toContain('where is my parcel');

  const panes = {
    a: {
      datasource: 'mcpd',
      queries: [{ refId: 'A', datasource: DATASOURCE, queryType: 'run', traceId }],
      range: { from: 'now-6h', to: 'now' },
    },
  };
  const url = `/explore?schemaVersion=1&orgId=1&panes=${encodeURIComponent(JSON.stringify(panes))}`;
  await picture(page, 'trace', url, 1160, async () => {
    await expect(page.getByText('returns_policy').first()).toBeVisible();
    await page.getByText('chat gpt-4o-mini').first().click();
    await expect(page.getByText('finish_reason').first()).toBeVisible();
  });
});

test('the editor builds a query that a person clicks together', async ({ panelEditPage, page }) => {
  await panelEditPage.datasource.set('mcpd');
  await panelEditPage.setVisualization('Table');
  const row = panelEditPage.getQueryEditorRow('A');
  await row.getByRole('combobox', { name: 'Read' }).click();
  await page.getByRole('option', { name: /^Steps/ }).click();
  await row.getByRole('radio', { name: 'Totals' }).check();
  await row.getByRole('combobox', { name: 'Number' }).click();
  await page.getByRole('option', { name: 'Cost', exact: true }).click();
  await row.getByRole('combobox', { name: 'Group by' }).click();
  await page.getByRole('option', { name: 'Model', exact: true }).click();
  await page.keyboard.press('Escape');
  await expect(panelEditPage.refreshPanel()).toBeOK();
  await expect(panelEditPage.panel.fieldNames).toContainText(['model', 'Cost']);
  await expect(panelEditPage.panel.data).toContainText(['gpt-4o']);
  await page.screenshot({ path: 'test-results/pictures/editor-numbers.png' });

  await row.getByRole('radio', { name: 'Runs' }).check();
  await row.getByRole('button', { name: 'Condition' }).click();
  await row.getByRole('combobox', { name: 'Field' }).click();
  await page.getByRole('option', { name: 'Release', exact: true }).click();
  await row.getByRole('combobox', { name: 'Value' }).click();
  await page.getByRole('option', { name: '2.4.0' }).click();
  await page.keyboard.press('Escape');
  await expect(panelEditPage.refreshPanel()).toBeOK();
  await expect(panelEditPage.panel.fieldNames).toContainText(['Started', 'Run', 'Outcome']);
  await page.screenshot({ path: 'test-results/pictures/editor-runs.png' });
});
