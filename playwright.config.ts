import type { PluginOptions } from '@grafana/plugin-e2e';
import { defineConfig } from '@playwright/test';

import baseConfig from './.config/playwright.config';

export default defineConfig<PluginOptions>(baseConfig, {
  // A monitor of mcpd looks once a minute, and a test waits for it.
  timeout: 120_000,
  expect: { timeout: 20_000 },
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    locale: 'en-GB',
    timezoneId: 'Europe/London',
    viewport: { width: 1440, height: 1000 },
  },
});
