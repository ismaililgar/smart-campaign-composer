import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: '.',
  // Below the folder the Makefile mounts, because Playwright removes it first.
  outputDir: '/results/last',
  // The tests share one database: the second needs the campaign of the first.
  workers: 1,
  fullyParallel: false,
  maxFailures: 1,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  use: {
    // The network of api is shared with this container: only on localhost does a
    // browser offer crypto.randomUUID over plain http.
    baseURL: 'http://127.0.0.1:8080',
    testIdAttribute: 'data-test',
    screenshot: 'only-on-failure',
    actionTimeout: 10_000,
  },
})
