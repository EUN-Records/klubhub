import { defineConfig, devices } from '@playwright/test';
import { nxE2EPreset } from '@nx/playwright/preset';
import { workspaceRoot } from '@nx/devkit';

// For CI, you may want to set BASE_URL to the deployed application.
const baseURL = process.env['BASE_URL'] || 'http://localhost:4200';

/**
 * Read environment variables from file.
 * https://github.com/motdotla/dotenv
 */
// require('dotenv').config();

/**
 * See https://playwright.dev/docs/test-configuration.
 */
export default defineConfig({
  ...nxE2EPreset(__filename, { testDir: './src' }),
  /* Shared settings for all the projects below. See https://playwright.dev/docs/api/class-testoptions. */
  use: {
    baseURL,
    /* Collect trace when retrying the failed test. See https://playwright.dev/docs/trace-viewer */
    trace: 'on-first-retry',
  },
  /* Builds and serves the static app. Only Playwright starts it: package.json
     turns off nx's inferred serve-static, which would run a second build. */
  webServer: {
    command: 'pnpm exec nx run @dev/dj:serve-static',
    // Production builds require an API address. The specs answer /api/v1 themselves.
    env: { NUXT_PUBLIC_API_BASE: 'http://api:8080' },
    url: 'http://localhost:4200',
    reuseExistingServer: true,
    cwd: workspaceRoot,
    // The build can take longer than Playwright's 60s default.
    timeout: 240_000,
  },
  projects: [
    {
      name: 'chromium',
      use: {
        ...devices['Desktop Chrome'],
        // Set PLAYWRIGHT_CHANNEL=chrome to drive the system Chrome install
        // on machines without the Playwright browser cache (e.g. macOS
        // dev boxes): PLAYWRIGHT_CHANNEL=chrome pnpm nx e2e @dev/dj-e2e
        ...(process.env['PLAYWRIGHT_CHANNEL']
          ? { channel: process.env['PLAYWRIGHT_CHANNEL'] }
          : {}),
      },
    },
  ],
});
