import { expect, test, type Page } from '@playwright/test';

async function hydrated(page: Page) {
  await page.waitForFunction(() => Boolean((document.querySelector('#__nuxt') as { __vue_app__?: unknown } | null)?.__vue_app__));
}

const overflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);

// Read-only on shared mock events: e-klubnacht-01 starts erased; e-klubnacht-02 is only looked at (the dialog is cancelled).
// EMERGENCY ERASE runs on an event the test creates.
test.describe('privacy and retention (mobile)', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
  });

  test('settings retention fits the phone width with 44 px choices', async ({ page }) => {
    await page.goto('/settings#retention');
    await hydrated(page);
    const section = page.locator('#retention');
    await expect(section.getByTestId('retention-recent')).toContainText('Klubnacht 01');
    const chip = section.locator('label', { hasText: 'CUSTOM' });
    await chip.scrollIntoViewIfNeeded();
    expect((await chip.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(await overflow(page)).toBeLessThanOrEqual(0);
  });

  test('erased guest table and banner fit the phone width', async ({ page }) => {
    await page.goto('/events/e-klubnacht-01/guests');
    await hydrated(page);
    await expect(page.getByTestId('privacy-banner-text')).toContainText('were erased on');
    await expect(page.getByTestId('erased-name').first()).toBeVisible();
    const link = page.getByRole('link', { name: 'RETENTION SETTINGS →' });
    expect((await link.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(await overflow(page)).toBeLessThanOrEqual(0);
  });

  test('the erase dialog fits the phone and its buttons are in reach', async ({ page }) => {
    await page.request.post('/api/v1/auth/login', { data: { email: 'owner@example.org', password: 'x', totp: '' } }); // fresh sign-in (step-up)
    await page.goto('/events/e-klubnacht-02/guests');
    await hydrated(page);
    await page.getByTestId('erase-now').click();
    const dialog = page.getByRole('dialog', { name: 'ERASE GUEST DATA NOW?' });
    const cancel = dialog.getByRole('button', { name: 'CANCEL' });
    await cancel.scrollIntoViewIfNeeded();
    await expect(cancel).toBeInViewport();
    const box = await dialog.boundingBox();
    expect(box?.width ?? 999).toBeLessThanOrEqual(375);
    expect((await cancel.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect((await dialog.getByRole('button', { name: 'Close' }).boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(await overflow(page)).toBeLessThanOrEqual(0);
    await cancel.click();
    await expect(dialog).toHaveCount(0);
  });

  test('EMERGENCY ERASE during the night: owner signed out, the open door phone empties itself', async ({ page, browser, baseURL }) => {
    const title = `Live ${Date.now().toString(36)}${Math.random().toString(36).slice(2, 5)}`;
    const start = new Date(Date.now() - 2 * 3_600_000);
    const headers = { 'X-KlubHub-CSRF': '1' };
    const post = async (path: string, data: object) => (await page.request.post(`/api/v1${path}`, { headers, data })).json();
    const ev = await post('/events', {
      title, starts_at: start.toISOString(), ends_at: new Date(start.getTime() + 8 * 3_600_000).toISOString(),
      doors_at: null, timezone: 'Europe/Berlin', venue_id: null, city: 'Berlin', location_mode: 'city_only', location_reveal_at: null,
      visibility: 'public', publish_at: null, min_age: null, genres: [], description_md: '', cost_text: '', external_ticket_url: null, capacity: null,
    });
    const list = await post(`/events/${ev.id}/lists`, {
      name: 'Comp', type: 'comp', collect_contact: false, entry_terms: { price_mode: 'free', reduced_price_text: '', cutoff_at: null, perks: [] },
    });
    await post(`/events/${ev.id}/guests`, { list_id: list.id, source: 'paste', guests: [{ name: 'Mara Weiss', plus_n: 1 }] });

    // A second phone, set up with a code and open at the door.
    const phone = await (await browser.newContext({ baseURL, viewport: { width: 375, height: 812 } })).newPage();
    const code = await post('/door/pairings', { label: 'Front', event_id: ev.id });
    const paired = await post('/door/pair', { code: code.code });
    await phone.goto('/door');
    await phone.evaluate(d => localStorage.setItem('klubhub-door-device', JSON.stringify(d)), paired);
    await phone.reload();
    await hydrated(phone);
    for (const k of '135790') await phone.getByRole('button', { name: k, exact: true }).click();
    await phone.getByLabel('Search guests and tickets').fill('mara');
    await expect(phone.getByRole('list', { name: 'Search results' })).toContainText('Mara Weiss');

    await page.request.post('/api/v1/auth/login', { data: { email: 'owner@example.org', password: 'x', totp: '' } });
    await page.goto(`/events/${ev.id}/guests`);
    await hydrated(page);
    const trigger = page.getByTestId('emergency-erase');
    expect((await trigger.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await trigger.click();
    const dialog = page.getByRole('dialog', { name: 'EMERGENCY ERASE?' });
    await expect(dialog.getByTestId('erase-cutoff')).toContainText('Everyone is signed out');
    const confirm = dialog.getByRole('button', { name: 'ERASE AND SIGN EVERYONE OUT' });
    await expect(confirm).toBeDisabled();
    await dialog.getByTestId('erase-confirm-input').fill(title);
    await confirm.scrollIntoViewIfNeeded();
    expect((await confirm.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(await dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: test.info().outputPath('emergency-erase.png') });
    await confirm.click();
    await expect(page).toHaveURL(/\/login\?why=erased$/);
    await expect(page.getByTestId('login-why')).toHaveText('Guest data erased. Every door phone is revoked and everyone is signed out.');

    await phone.evaluate(() => window.dispatchEvent(new Event('online'))); // sync now rather than on the timer
    await expect(phone.getByRole('heading', { name: 'SET UP THIS PHONE' })).toBeVisible();
    await expect(phone.getByText('Mara Weiss')).toHaveCount(0);
    expect(await phone.evaluate(() => localStorage.getItem('klubhub-door-device'))).toBeNull();
    await phone.context().close();
  });

  test('EMERGENCY ERASE with an old sign-in comes back to its own dialog', async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: 'kh_mock_auth_at', value: String(Date.now() - 20 * 60_000), url: baseURL ?? 'http://localhost:4400' }]);
    await page.goto('/events/e-klubnacht/guests');
    await hydrated(page);
    await page.getByTestId('emergency-erase').click();
    const dialog = page.getByRole('dialog', { name: 'EMERGENCY ERASE?' });
    await dialog.getByRole('link', { name: 'SIGN IN AGAIN' }).click();
    await page.getByLabel('EMAIL').fill('owner@example.org');
    await page.getByLabel('PASSWORD').fill('x');
    await page.getByRole('button', { name: 'SIGN IN' }).click();
    await expect(page).toHaveURL(/\/events\/e-klubnacht\/guests$/);
    await expect(dialog.getByTestId('erase-confirm-input')).toBeVisible();
    await dialog.getByRole('button', { name: 'CANCEL' }).click();
    await expect(dialog).toHaveCount(0);
  });
});
