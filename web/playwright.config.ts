import { defineConfig, devices } from '@playwright/test';
import {
  APP_PASSWORD,
  APP_PORT,
  APP_URL,
  FIXTURE_PORT,
  FIXTURE_URL,
  STORAGE_STATE,
} from './e2e/env';

const requireEnv = (name: string): string => {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is not set; run the suite with \`e2e\``);
  }
  return value;
};

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI
    ? [['github'], ['html', { open: 'never' }]]
    : [['list']],
  use: {
    baseURL: APP_URL,
    locale: 'zh-CN',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    { name: 'setup', testMatch: /\.setup\.ts$/ },
    {
      name: 'chromium',
      // nixpkgs ships full Chromium without chrome-headless-shell.
      use: {
        ...devices['Desktop Chrome'],
        channel: 'chromium',
        storageState: STORAGE_STATE,
      },
      dependencies: ['setup'],
    },
  ],
  webServer: [
    {
      command: `node e2e/fixtures/server.ts ${FIXTURE_PORT}`,
      url: `${FIXTURE_URL}/healthz`,
      reuseExistingServer: false,
    },
    {
      command: requireEnv('E2E_LANTERN_BIN'),
      url: `${APP_URL}/healthz`,
      reuseExistingServer: false,
      env: {
        APP_PASSWORD,
        APP_URL,
        PORT: String(APP_PORT),
        DATA_DIR: requireEnv('E2E_DATA_DIR'),
        ALLOW_PRIVATE_NETWORK: 'true',
      },
      gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    },
  ],
});
