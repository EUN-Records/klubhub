import { chromium, type Browser } from 'playwright-core';

export default defineNitroPlugin(async (nitroApp) => {
  // Nitro does not await this plugin: a browser still launching when prerendering
  // ends is never closed and keeps `nuxt build --prerender` alive forever.
  if (import.meta.prerender) return;

  try {
    const browser: Browser = await chromium.launch({
      headless: true,
      args: [
        '--no-sandbox',
        '--disable-setuid-sandbox',
        '--disable-dev-shm-usage',
        '--disable-gpu',
      ],
    });

    (nitroApp as any)._playwright = browser;

    nitroApp.hooks.hookOnce('close', async () => {
      await browser.close();
    });
  } catch {
    console.warn('[playwright] Browser unavailable — screenshot routes disabled. Run: npx playwright install chromium');
    (nitroApp as any)._playwright = null;
  }
});
