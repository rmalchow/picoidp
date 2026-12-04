import { defineConfig } from 'vitest/config';

// Shared Vitest settings for `ng test` (angular.json "runnerConfig"): CI runners are slower than a laptop.
// Dates are formed in the browser's time zone (platform "Times in UTC"): the tests run in one that is
// not UTC, so that local days and UTC days differ and a test can tell them apart.
process.env.TZ = 'Europe/Berlin';

export default defineConfig({
  test: {
    env: { TZ: 'Europe/Berlin' },
    testTimeout: 30_000,
    hookTimeout: 30_000,
  },
});
