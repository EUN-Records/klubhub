import { expect, test, type Locator, type Page } from '@playwright/test';

async function hydrated(page: Page) {
  await page.waitForFunction(() => Boolean((document.querySelector('#__nuxt') as { __vue_app__?: unknown } | null)?.__vue_app__));
}

const tag = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 5)}`;
const overflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);

/** Big enough for a gloved thumb. Only the rarely used header buttons are 56 px. */
async function tall(l: Locator, px = 64) {
  const box = await l.boundingBox();
  expect(box?.height ?? 0, `element is rendered at least ${px} px tall`).toBeGreaterThanOrEqual(px);
}

test.use({ viewport: { width: 375, height: 812 } });

test.describe('door (phone)', () => {
  test('fits 375 px with glove-size targets from PIN pad to check-in', async ({ page }) => {
    const asked: string[] = [];
    page.on('dialog', (d) => {
      asked.push(d.message());
      void d.accept();
    });
    const t = tag();
    // Prepare the device the way the DOOR tab does: register, keep the token in localStorage.
    await page.goto('/door');
    await hydrated(page);
    await expect(page.getByRole('heading', { name: 'SET UP THIS PHONE' })).toBeVisible();
    const d = await (await page.request.post('/api/v1/door/devices', { headers: { 'X-KlubHub-CSRF': '1' }, data: { label: `Phone ${t}` } })).json();
    await page.evaluate(rec => localStorage.setItem('klubhub-door-device', JSON.stringify(rec)), {
      ...d, event: { id: 'e-klubnacht', title: 'Klubnacht 03', starts_at: new Date().toISOString() },
    });
    await page.reload();
    await hydrated(page);

    await expect(page.getByRole('heading', { name: 'Klubnacht 03', level: 1 })).toBeVisible();
    for (const k of ['1', '5', '0']) await tall(page.getByRole('button', { name: k, exact: true }));
    expect(await overflow(page)).toBeLessThanOrEqual(0);

    // The mock refuses 000000 like a wrong PIN.
    for (let i = 0; i < 6; i++) {
      await page.getByRole('button', { name: '0', exact: true }).click();
      await page.waitForTimeout(170); // slower than a bounce, which counts once
    }
    await expect(page.getByRole('alert')).toContainText('Wrong PIN');
    for (const k of '135790') await page.getByRole('button', { name: k, exact: true }).click();

    const search = page.getByLabel('Search guests and tickets');
    await expect(search).toBeVisible();
    await tall(search);
    // Search sits right under the sticky header, so its results stay above the phone keyboard.
    const top = await search.evaluate(el => el.getBoundingClientRect().top);
    expect(top, 'search field top within the first 180 px').toBeLessThanOrEqual(180);
    await expect(page.getByTestId('door-inside')).toBeVisible(); // INSIDE n/cap lives in the header
    for (const name of ['Scan a QR code', 'WALK-UP +1', 'OUT −1', 'ADD GUEST']) {
      await tall(page.getByRole('button', { name }));
    }
    await tall(page.getByRole('button', { name: 'Door menu' }), 56);
    await tall(page.getByTestId('door-sync'), 56);
    expect(await overflow(page)).toBeLessThanOrEqual(0);

    // The scan mode switch lives in the scanner header.
    await page.getByRole('button', { name: 'Scan a QR code' }).click();
    for (const name of ['STANDARD', 'EXPRESS']) await tall(page.getByRole('dialog').getByRole('radio', { name }));
    expect(await overflow(page)).toBeLessThanOrEqual(0);
    await page.getByRole('button', { name: 'Close scanner' }).click();

    await search.fill('mara');
    const hit = page.getByRole('list', { name: 'Search results' }).getByRole('button').first();
    await tall(hit);
    await hit.click();
    const card = page.getByRole('article', { name: 'Mara Weiss' });
    await expect(card).toBeVisible();
    for (const l of [card.getByTestId('door-admit'), card.getByRole('button', { name: 'One more' }), card.getByRole('button', { name: 'BACK TO SEARCH' })]) await tall(l);
    expect(await overflow(page)).toBeLessThanOrEqual(0);

    // Walk-up: the undo toast moves no button; opening a card hides it, so it can never cover ADMIT.
    await card.getByRole('button', { name: 'BACK TO SEARCH' }).click();
    const walkup = page.getByRole('button', { name: 'WALK-UP +1' });
    const before = await walkup.boundingBox();
    await walkup.click();
    const toast = page.getByTestId('door-toast');
    await expect(toast).toContainText('WALK-UP +1');
    expect((await walkup.boundingBox())?.y).toBe(before?.y);
    await tall(toast.getByRole('button', { name: 'UNDO' }));
    await search.fill('mara');
    await page.getByRole('list', { name: 'Search results' }).getByRole('button').first().click();
    await expect(card.getByTestId('door-admit')).toBeVisible();
    const overlap = await page.evaluate(() => {
      const t = document.querySelector('[data-testid=door-toast]')?.getBoundingClientRect();
      const a = document.querySelector('[data-testid=door-admit]')?.getBoundingClientRect();
      return !!t && !!a && t.top < a.bottom && a.top < t.bottom && t.left < a.right && a.left < t.right;
    });
    expect(overlap, 'the toast does not overlap ADMIT').toBe(false);
    await expect(toast).toHaveCount(0);

    // The ADD sheet fits too.
    await card.getByRole('button', { name: 'BACK TO SEARCH' }).click();
    await page.getByRole('button', { name: 'ADD GUEST' }).click();
    const sheet = page.getByRole('dialog', { name: 'ADD AT THE DOOR' });
    await tall(sheet.getByLabel('NAME'));
    await tall(sheet.getByRole('button', { name: /ADD & ADMIT/ }));
    expect(await overflow(page)).toBeLessThanOrEqual(0);
    await page.keyboard.press('Escape');
    await expect(sheet).toHaveCount(0);

    // LOG OUT is in the header menu and always asks first.
    await page.getByRole('button', { name: 'Door menu' }).click();
    await tall(page.getByRole('button', { name: 'LOG OUT' }));
    await page.getByRole('button', { name: 'LOG OUT' }).click();
    expect(asked.at(-1)).toMatch(/^Log out\? You need the door PIN and a connection to log in again\./);
    await expect(page.getByRole('group', { name: 'DOOR PIN' })).toBeVisible();
  });

  test('gloves: a bouncing tap counts once, the header stays, the screen stays on', async ({ page }) => {
    await page.addInitScript(() => {
      const w = window as unknown as { wakeLocks: number };
      w.wakeLocks = 0;
      Object.defineProperty(navigator, 'wakeLock', { value: { request: async () => {
        w.wakeLocks++;
        return Object.assign(new EventTarget(), { type: 'screen', released: false, release: async () => undefined });
      } } });
    });
    const t = tag();
    const CSRF = { 'X-KlubHub-CSRF': '1' };
    await page.request.post('/api/v1/events/e-klubnacht/guests', {
      headers: CSRF, data: { list_id: 'gl-comp', allocation_id: null, source: 'manual', guests: [{ name: `Gigi Glove ${t}`, plus_n: 1, status: 'going' }] },
    });
    const { code } = await (await page.request.post('/api/v1/door/pairings', { headers: CSRF, data: { label: `Glove ${t}`, event_id: 'e-klubnacht' } })).json() as { code: string };
    await page.goto(`/door#pair=${code}`);
    await hydrated(page);
    await page.getByRole('button', { name: 'SET UP THIS PHONE' }).click();
    for (const k of '135790') await page.getByRole('button', { name: k, exact: true }).click();
    const search = page.getByLabel('Search guests and tickets');
    await expect(search).toBeVisible();
    expect(await page.evaluate(() => (window as unknown as { wakeLocks: number }).wakeLocks)).toBe(1);

    // Two taps on ADMIT's spot: the second lands on the search screen, and must do nothing there.
    await search.fill(`gigi ${t}`);
    await page.getByRole('list', { name: 'Search results' }).getByRole('button').first().click();
    const box = (await page.getByTestId('door-admit').boundingBox())!;
    const at = [box.x + box.width / 4, box.y + box.height / 2] as const;
    await page.mouse.click(...at);
    await expect(page.getByTestId('door-admit')).toHaveCount(0);
    await page.mouse.click(...at);
    await expect(page.getByTestId('door-toast')).toContainText(`Gigi Glove ${t} · 2 IN`);
    await expect(page.getByRole('dialog')).toHaveCount(0);
    const recent = page.getByRole('list', { name: 'RECENT' }).getByRole('listitem');
    await expect(recent).toHaveCount(1);

    // A bounce on WALK-UP is one person; a deliberate second tap is another.
    const walkup = page.getByRole('button', { name: 'WALK-UP +1', exact: true });
    await page.waitForTimeout(500);
    await walkup.dblclick();
    await expect(recent).toHaveCount(2);
    await page.waitForTimeout(170);
    await walkup.click();
    await expect(recent).toHaveCount(3);

    // INSIDE and the sync state stay on screen while the list scrolls.
    await page.setViewportSize({ width: 375, height: 420 });
    await page.mouse.wheel(0, 400);
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(50);
    await expect(page.getByTestId('door-inside')).toBeInViewport();
  });
});
