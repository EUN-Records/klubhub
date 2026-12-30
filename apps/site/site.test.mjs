/**
 * Smoke-tests for the static KlubHub site. Each test re-runs
 * `node apps/site/build.mjs` so a clean checkout (no dist/site yet)
 * is exercised end-to-end and a CSS/theme regression cannot pass
 * silently.
 *
 * What is asserted:
 *   - The custom domain + canonical + sitemap + robots + .nojekyll
 *     are published and mutually consistent.
 *   - Every local href resolves on disk and every section id in
 *     index.html is unique.
 *   - The synthesised theme.css exposes the application's design
 *     tokens (--color-surface, --color-primary, --radius) and bundles
 *     exactly three local WOFF2 fonts.
 *   - The marketing copy separates current product (KLUBHUB DJ) from
 *     roadmap products (PROMOTER / LABEL) and ships no third-party
 *     script (the newsletter.js handler is local).
 *   - The newsletter signup wires to Plunk's public track endpoint
 *     with a Plunk public key (pk_*) injected from PLUNK_PUBLIC_KEY
 *     at build time, and the JS handler is shipped as a local static
 *     asset (no third-party script tag, no Mailtrap-shaped residue).
 *   - The build fails closed when PLUNK_PUBLIC_KEY is missing or is
 *     still the placeholder.
 *   - The page links to the browser demo (https://klubhub.io/demo/),
 *     which is kept out of the sitemap.
 *
 * Run via `node --test apps/site/site.test.mjs` or
 * `pnpm exec nx run site:test`.
 */
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile, stat } from 'node:fs/promises';
import { execFileSync, spawnSync } from 'node:child_process';

// A valid-looking but obviously-fake public key for tests. Plunk's track
// endpoint accepts the same shape as a real key; the build only checks
// the prefix and that it isn't the placeholder.
const TEST_KEY = 'pk_test_abcd1234abcd1234abcd1234abcd1234';
const PLACEHOLDER_KEY = 'pk_replace_me_in_your_fork';

execFileSync(process.execPath, ['apps/site/build.mjs'], {
  env: { ...process.env, PLUNK_PUBLIC_KEY: TEST_KEY },
});
const read = (file) => readFile(`dist/site/${file}`, 'utf8');

test('publishes the custom domain and discoverability metadata', async () => {
  assert.equal(await read('CNAME'), 'klubhub.io\n');
  const html = await read('index.html');
  assert.match(html, /rel="canonical" href="https:\/\/klubhub.io\/"/);
  assert.match(await read('sitemap.xml'), /<loc>https:\/\/klubhub.io\/<\/loc>/);
  assert.match(await read('robots.txt'), /Sitemap: https:\/\/klubhub.io\/sitemap.xml/);
  await stat('dist/site/.nojekyll');
});

test('local links resolve and section IDs are unique', async () => {
  const html = await read('index.html');
  const ids = [...html.matchAll(/\bid="([^"]+)"/g)].map((match) => match[1]);
  assert.equal(ids.length, new Set(ids).size);
  for (const [, href] of html.matchAll(/href="([^"]+)"/g)) {
    if (href.startsWith('#')) assert.ok(ids.includes(href.slice(1)), href);
    else if (href.startsWith('./')) await stat(`dist/site/${href.slice(2)}`);
    else assert.ok(href.startsWith('https://'), href);
  }
});

test('links to the browser demos, which stay out of the sitemap', async () => {
  const html = await read('index.html');
  // Hero actions and the KlubHub DJ panel (next to "Get started").
  const links = html.match(/href="https:\/\/klubhub\.io\/demo\/"/g) ?? [];
  assert.ok(links.length >= 2, `expected two demo links, found ${links.length}`);
  assert.match(html, /Try the demo/);
  assert.match(html, /href="https:\/\/klubhub\.io\/demo\/promoter\/"/);
  // The demo is noindex (docs/DEMO.md), so it is not listed for crawlers.
  assert.doesNotMatch(await read('sitemap.xml'), /\/demo\//);
});

test('the 404 page sends Promoter demo links back into the demo, and nothing else', async () => {
  const html = await read('404.html');
  const script = html.match(/<script>([\s\S]*?)<\/script>/)[1];
  const visit = (pathname) => {
    const saved = {};
    let to = null;
    new Function('location', 'sessionStorage', script)(
      { pathname, search: '?a=1', hash: '', replace: (url) => { to = url; } },
      { setItem: (key, value) => { saved[key] = value; } },
    );
    return { to, path: saved['klubhub-demo-path'] };
  };
  assert.deepEqual(visit('/demo/promoter/events/e-1/guests'), { to: '/demo/promoter/', path: '/demo/promoter/events/e-1/guests?a=1' });
  assert.deepEqual(visit('/nothing-here'), { to: null, path: undefined });
});

test('uses application design tokens and ships all local fonts', async () => {
  const theme = await read('theme.css');
  assert.match(theme, /--color-surface:\s+#0E0E0F/);
  assert.match(theme, /--color-primary:\s+#96F8FF/);
  assert.match(theme, /--radius:\s+0px/);
  const fonts = [...theme.matchAll(/url\('\.\/(fonts\/[^']+)'\)/g)];
  assert.equal(fonts.length, 3);
  for (const [, font] of fonts) {
    const bytes = await readFile(`dist/site/${font}`);
    assert.equal(bytes.subarray(0, 4).toString(), 'wOF2');
  }
});

test('separates future products and SaaS from available source', async () => {
  const html = await read('index.html');
  for (const name of ['KLUBHUB DJ', 'KLUBHUB PROMOTER', 'KLUBHUB LABEL']) {
    assert.ok(html.includes(name));
  }
  assert.match(html, /No hosted service is available from this site today/);
  assert.match(html, /Pricing and launch dates have not been announced/);
});

test('lists the shipped KlubHub DJ modules and the editions', async () => {
  const html = await read('index.html');
  for (const feature of [
    'Tracklist artwork', 'Social scheduling', 'Press kits',
    'Gig tracking', 'Rider templates', 'Booking outreach', 'Invoices and agreements', 'E-invoices',
    'Expenses and receipts', 'Resident Advisor import', 'Release planner',
  ]) {
    assert.ok(html.includes(feature), feature);
  }
  for (const edition of ['SELF-HOSTED', 'MANAGED CLOUD', 'HOSTED PAGES']) {
    assert.ok(html.includes(edition), edition);
  }
  // The open-core plan has no separate commercial licence for the MIT code.
  assert.doesNotMatch(html, /COMMERCIAL LICENSE|DJ PRO/);
  // The business model is stated: own data and legal duties are free.
  assert.match(html, /your own data, and anything the law asks of you[^.]*is free/);
  // Shipped features are not listed as still to come.
  assert.doesNotMatch(html, /Rider templates, release planning|ships in the next release/);
  // Only tracklist sources the parser really reads are claimed.
  assert.doesNotMatch(html, /1001/);
  assert.match(html, /Rekordbox history export/);
  // Resident Advisor import is claimed with its limits: on request only, not in the demo.
  assert.match(html, /only contacts Resident Advisor when you start an import/);
  assert.match(html, /Not available in the browser demo/);
  // The e-invoice claim is scoped: the EU standard is named, and the US is
  // covered for invoicing only, never claimed as an e-invoice format.
  assert.match(html, /EN 16931/);
  assert.match(html, /Invoicing also covers the US/);
  assert.doesNotMatch(html, /US e-invoice|USA e-invoice|United States e-invoice/i);
});

test('lists the KlubHub Promoter modules the same way, as a preview', async () => {
  const html = await read('index.html');
  const panel = html.match(/<article id="promoter"[\s\S]*?<\/article>/)[0];
  for (const feature of [
    'Events and lineups', 'Venue book', 'Guest lists', 'Ticket import', 'Door app', 'Event report',
    'Announcement pack', 'Audience list', 'Booking offers', 'Sealed ban list', 'Guest privacy',
  ]) {
    assert.ok(panel.includes(`</span>${feature}</dt>`), feature);
  }
  assert.match(panel, /SELF-HOSTING PREVIEW/);
  // Claimed with their limits.
  assert.match(panel, /only where your provider permits it/);
  assert.match(panel, /Not part of the browser demo/);
  assert.match(html, /<a class="signal-next" href="#promoter">/);
});

// Prices in the business plan are hypotheses that no customer has been asked
// about. The page may say what is free and what will be hosted, but it must not
// quote a price, a plan name with a price, or a billing period.
test('promises no prices', async () => {
  const html = await read('index.html');
  assert.doesNotMatch(html, /[€$£]\s?\d/);
  assert.doesNotMatch(html, /\d\s?(€|EUR|USD|\$)/);
  assert.doesNotMatch(html, /per month|\/\s?month|per year|\/\s?year|free trial/i);
});

test('newsletter form is wired to Plunk public-key track endpoint', async () => {
  const html = await read('index.html');
  const js = await read('newsletter.js');

  // HTML wiring — the build injected the exact env-supplied public key.
  assert.match(html, new RegExp(`<meta name="plunk-public-key" content="${TEST_KEY}">`));
  assert.doesNotMatch(html, new RegExp(`content="${PLACEHOLDER_KEY}"`));
  assert.match(html, /<form[^>]*\bdata-newsletter\b/);
  assert.match(html, /<script src="\.\/newsletter\.js" defer>/);
  assert.match(html, /id="newsletter-email"[^>]*type="email"/);
  assert.match(html, /aria-live="polite"/);

  // JS wiring — POSTs to Plunk's /v1/track with Bearer pk_* and the namespaced
  // custom event `klubhub.subscribed`. Plunk's documented `contact.subscribed`
  // system event is unreliable on /v1/track upserts, so the static site
  // fires its own custom event that the welcome workflow listens for.
  // The handler only treats the response as success when Plunk's documented
  // envelope is present (success === true with a data.contact string).
  // Permissive parsing would mask an upstream regression that returns a
  // non-envelope 200.
  assert.match(js, /https:\/\/next-api\.useplunk\.com\/v1\/track/);
  assert.match(js, /Bearer ' \+ publicKey/);
  assert.match(js, /event:\s*'klubhub\.subscribed'/);
  assert.match(js, /Subscribing\.\.\./);
  assert.match(js, /Subscribed\. We will be in touch/);
  assert.match(js, /body\.success === true/);
  assert.match(js, /body\.data\.contact/);

  // No leftover Mailtrap references anywhere.
  assert.doesNotMatch(js, /mailtrap/i);
  assert.doesNotMatch(html, /mailtrap/i);

  // The newsletter.js file is shipped as a local asset (not a third-party CDN).
  await stat('dist/site/newsletter.js');
  assert.doesNotMatch(html, /<script[^>]+src="https?:/);
});

test('publishes the one-line installer and shows its command', async () => {
  const [published, source, html] = await Promise.all([
    read('install.sh'), readFile('scripts/install.sh', 'utf8'), read('index.html'),
  ]);
  assert.equal(published, source, 'dist/site/install.sh must be scripts/install.sh byte for byte');
  assert.match(published, /^#!\/usr\/bin\/env bash/);
  assert.match(html, /<code id="install-command">curl -fsSL https:\/\/klubhub\.io\/install\.sh \| bash<\/code>/);
  assert.match(html, /data-copy="install-command"/);
  assert.match(html, /<script src="\.\/install\.js" defer>/);
  await stat('dist/site/install.js');
  assert.match(html, /href="#install">Get started/);
});

test('build fails closed when PLUNK_PUBLIC_KEY is missing', () => {
  const result = spawnSync(process.execPath, ['apps/site/build.mjs'], {
    env: {
      ...process.env,
      PLUNK_PUBLIC_KEY: '',
      PLUNK_PUBLIC_KEY_STAGING: '',
      PLUNK_PUBLIC_KEY_PREVIEW: '',
    },
    encoding: 'utf8',
  });
  assert.notEqual(result.status, 0, 'build should fail when key is missing');
  assert.match(
    result.stderr + result.stdout,
    /PLUNK_PUBLIC_KEY is required to build the KlubHub site/,
  );
});

test('build fails closed when PLUNK_PUBLIC_KEY is the placeholder', () => {
  const result = spawnSync(process.execPath, ['apps/site/build.mjs'], {
    env: { ...process.env, PLUNK_PUBLIC_KEY: PLACEHOLDER_KEY },
    encoding: 'utf8',
  });
  assert.notEqual(result.status, 0, 'build should fail when key is placeholder');
  assert.match(
    result.stderr + result.stdout,
    /PLUNK_PUBLIC_KEY is still the placeholder value/,
  );
});

test('build fails closed when key is the wrong prefix (sk_*)', () => {
  const result = spawnSync(process.execPath, ['apps/site/build.mjs'], {
    env: { ...process.env, PLUNK_PUBLIC_KEY: 'sk_secret_leak' },
    encoding: 'utf8',
  });
  assert.notEqual(result.status, 0, 'build should fail when key is secret-prefixed');
  assert.match(result.stderr + result.stdout, /must start with `pk_`/);
});

// The CI workflow (`.github/workflows/pages.yml`) injects this exact
// placeholder on PR builds because PR runs cannot read environment
// secrets. The build must accept it (it does) — this test pins the
// placeholder so a rename of the workflow string surfaces as a CI
// failure rather than a silent "PR build fails closed" regression.
test('PR preview placeholder is accepted by the build', () => {
  const result = spawnSync(process.execPath, ['apps/site/build.mjs'], {
    env: {
      ...process.env,
      PLUNK_PUBLIC_KEY: 'pk_ci_pr_preview_only_do_not_subscribe',
      PLUNK_PUBLIC_KEY_STAGING: '',
      PLUNK_PUBLIC_KEY_PREVIEW: '',
    },
    encoding: 'utf8',
  });
  assert.equal(result.status, 0, 'PR preview placeholder must build cleanly');
});
