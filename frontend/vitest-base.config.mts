import { defineConfig } from 'vitest/config';

// Shared Vitest settings for `ng test` (angular.json "runnerConfig"): CI runners are slower than a laptop.
export default defineConfig({
  test: {
    testTimeout: 30_000,
    hookTimeout: 30_000,
  },
});
