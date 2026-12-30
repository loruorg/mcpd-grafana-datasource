import { expect, test } from '@grafana/plugin-e2e';

const TYPE = 'mcpd-mcpd-datasource';

/** Where Grafana finds the servers. The defaults are their names in Docker Compose. */
const {
  TEST_MCPD = 'http://mcpd:4317',
  TEST_MCPD_KEYS = 'http://mcpd-keys:4317',
  TEST_PROMETHEUS = 'http://prometheus:9090',
} = process.env;

/** What a person sees after "Save & test", for each way in which it can go. */
const CASES = [
  {
    name: 'a daemon without keys',
    url: TEST_MCPD,
    ok: true,
    says: /Connected to mcpd .+ Project default has \d+ runs/,
  },
  { name: 'a read key', url: TEST_MCPD_KEYS, key: 'test-read', says: /project "default" holds no data/ },
  { name: 'no key', url: TEST_MCPD_KEYS, says: /mcpd wants a key/ },
  { name: 'a wrong key', url: TEST_MCPD_KEYS, key: 'nope', says: /does not know this key/ },
  { name: 'an ingest key', url: TEST_MCPD_KEYS, key: 'test-ingest', says: /not valid for reading/ },
  {
    name: 'a wrong project',
    url: TEST_MCPD,
    project: 'defualt',
    says: /"defualt" holds no data.+Projects with data: default/,
  },
  {
    name: 'a dead daemon',
    url: 'http://localhost:4999',
    says: /No answer from mcpd.+refused.+localhost is that container/,
  },
  { name: 'another server', url: TEST_PROMETHEUS, says: /not like mcpd/ },
];

for (const c of CASES) {
  test(`Save & test with ${c.name}`, async ({ createDataSourceConfigPage, page }) => {
    const config = await createDataSourceConfigPage({ type: TYPE });
    await page.locator('#mcpd-url').fill(c.url);
    if (c.key) {
      await page.locator('#mcpd-key').fill(c.key);
    }
    if (c.project) {
      await page.locator('#mcpd-project').fill(c.project);
    }
    const answer = await config.saveAndTest();
    expect(answer.ok()).toBe(c.ok ?? false);
    await expect(page.getByText(c.says)).toBeVisible();
  });
}
