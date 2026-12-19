import { defineConfig, devices } from '@playwright/test'

// The e2e tests run against a built lighthouse binary (LIGHTHOUSE_BIN), not the Vite dev server.
export default defineConfig({
  testDir: 'e2e',
  // vitest only picks up *.test.* and *.spec.*, so it never runs these.
  testMatch: '**/*.e2e.ts',
  retries: 0,
  reporter: 'list',
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    // UI-13 under a coarse pointer: touch on a desktop viewport, without isMobile (no mobile layout
    // or zoom). Only the design checks run here; they measure the target size.
    { name: 'touch', testMatch: '**/design.e2e.ts', use: { ...devices['Desktop Chrome'], hasTouch: true } },
  ],
})
