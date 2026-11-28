import assert from 'node:assert/strict';
import test from 'node:test';
import { createPocketPressClient, PocketPressError } from '@pocketpress/sdk';

const baseUrl = 'https://cms.example.com';
const category = { id: 'c1', name: 'News', slug: 'news', description: 'Updates' };
const tag = { id: 't1', name: 'Release', slug: 'release' };
const post = {
  id: 'p1', title: 'Release notes', slug: 'release-notes', excerpt: 'What changed',
  content_html: '<p>New dashboard</p>', cover_image: null, author: { id: 'u1', name: 'Author' },
  categories: [category], tags: [tag], featured: false,
  seo: { title: null, description: null, canonical_url: null, og_image_url: null },
  published_at: '2026-11-20T12:00:00Z', updated_at: '2026-11-20T12:00:00Z',
};
const meta = { page: 2, per_page: 1, total_items: 2, total_pages: 2 };
const page = { data: [post], meta };

test('sends every list filter and preserves pagination and the wire-format post', async () => {
  const client = createPocketPressClient({
    baseUrl: `${baseUrl}/cms///`,
    async fetch(input, init) {
      const url = new URL(input);
      assert.equal(url.origin, baseUrl);
      assert.equal(url.pathname, '/cms/api/v1/posts');
      assert.equal(new Headers(init.headers).get('accept'), 'application/json');
      assert.deepEqual(Object.fromEntries(url.searchParams), {
        page: '2', per_page: '1', category: 'news', tag: 'release', featured: 'false',
        author: 'u1', search: 'café & tea + notes', sort: '-title',
      });
      return Response.json(page);
    },
  });

  assert.deepEqual(await client.posts.list({
    page: 2, perPage: 1, category: 'news', tag: 'release', featured: false,
    author: 'u1', search: 'café & tea + notes', sort: '-title',
  }), page);
});

test('loads post and taxonomy resources and their scoped lists', async () => {
  const responses = new Map([
    ['/api/v1/posts/release-notes', { data: post }],
    ['/api/v1/categories', { data: [category] }],
    ['/api/v1/categories/news', { data: category }],
    ['/api/v1/categories/news/posts?tag=release&search=notes', page],
    ['/api/v1/tags', { data: [tag] }],
    ['/api/v1/tags/release', { data: tag }],
    ['/api/v1/tags/release/posts?category=news', page],
    ['/api/v1/posts/%C3%A9t%C3%A9%2Fx%3Fy%23z', { data: post }],
  ]);
  const client = createPocketPressClient({
    baseUrl,
    async fetch(input) {
      const url = new URL(input);
      const key = url.pathname + url.search;
      assert.ok(responses.has(key), `Unexpected request ${key}`);
      return Response.json(responses.get(key));
    },
  });

  assert.deepEqual(await client.posts.get('release-notes'), post);
  assert.deepEqual(await client.categories.list(), [category]);
  assert.deepEqual(await client.categories.get('news'), category);
  assert.deepEqual(await client.categories.posts('news', { tag: 'release', search: 'notes' }), page);
  assert.deepEqual(await client.tags.list(), [tag]);
  assert.deepEqual(await client.tags.get('release'), tag);
  assert.deepEqual(await client.tags.posts('release', { category: 'news' }), page);
  assert.deepEqual(await client.posts.get('été/x?y#z'), post);
  await assert.rejects(client.posts.get('..'), TypeError);
});

test('omits unset filters and accepts an empty page', async () => {
  const empty = { data: [], meta: { page: 1, per_page: 20, total_items: 0, total_pages: 0 } };
  const client = createPocketPressClient({
    baseUrl,
    async fetch(input) {
      assert.equal(input, `${baseUrl}/api/v1/posts`);
      return Response.json(empty);
    },
  });
  assert.deepEqual(await client.posts.list(), empty);
});

test('reports API errors and unexpected proxy or API responses', async () => {
  const cases = [
    [Response.json({ error: { code: 'post_not_found', message: 'Missing', details: { slug: 'missing' } } }, { status: 404 }),
      { status: 404, code: 'post_not_found', message: 'Missing', details: { slug: 'missing' } }],
    [new Response('<html>Bad gateway</html>', { status: 502 }), { status: 502, code: 'http_error' }],
    [new Response('<html>Login required</html>'), { status: 200, code: 'invalid_response' }],
    [Response.json({ data: [], meta: {} }), { status: 200, code: 'invalid_response' }],
  ];

  for (const [response, expected] of cases) {
    const client = createPocketPressClient({ baseUrl, fetch: async () => response });
    await assert.rejects(client.posts.list(), (error) => {
      assert.ok(error instanceof PocketPressError);
      for (const [key, value] of Object.entries(expected)) assert.deepEqual(error[key], value);
      return true;
    });
  }
});

test('forwards abort signals and preserves request failures', async () => {
  const signal = AbortSignal.abort();
  const client = createPocketPressClient({
    baseUrl,
    async fetch(_input, init) {
      assert.equal(init.signal, signal);
      init.signal.throwIfAborted();
    },
  });
  await assert.rejects(client.posts.list(undefined, { signal }), (error) => error === signal.reason);
});

test('rejects URLs that cannot identify a PocketPress instance', () => {
  for (const value of ['/cms', 'ftp://cms.example.com', `${baseUrl}/?foo=bar`, `${baseUrl}/#feed`, 'https://user@cms.example.com']) {
    assert.throws(() => createPocketPressClient({ baseUrl: value }), TypeError);
  }
});

test('reads pages with pagination and typed custom fields', async () => {
  const entry = { ...post, slug: 'about', custom_fields: { headline: 'About us', show_cta: false } };
  const client = createPocketPressClient({
    baseUrl,
    async fetch(input) {
      const url = new URL(input);
      if (url.pathname === '/api/v1/pages') {
        assert.deepEqual(Object.fromEntries(url.searchParams), { page: '2', per_page: '1', search: 'about', sort: 'title' });
        return Response.json({ data: [entry], meta });
      }
      assert.equal(url.pathname, '/api/v1/pages/about');
      return Response.json({ data: entry });
    },
  });
  assert.deepEqual(await client.pages.list({ page: 2, perPage: 1, search: 'about', sort: 'title' }), { data: [entry], meta });
  assert.deepEqual(await client.pages.get('about'), entry);
});

test('resolves historical post and page slugs and distinguishes misses from API failures', async () => {
  for (const collection of ['posts', 'pages']) {
    const move = { from_slug: 'été', to_slug: 'summer', status: 301 };
    const client = createPocketPressClient({ baseUrl, async fetch(input) {
      const path = new URL(input).pathname;
      if (path === `/api/v1/redirects/${collection}/%C3%A9t%C3%A9`) return Response.json({ data: move });
      if (path.endsWith('/missing')) return Response.json({ error: { code: 'redirect_not_found', message: 'Missing' } }, { status: 404 });
      if (path.endsWith('/invalid')) return Response.json({ data: {} });
      return Response.json({ error: { code: 'api_disabled', message: 'Disabled' } }, { status: 404 });
    } });
    assert.deepEqual(await client.redirects.resolve(collection, 'été'), move);
    assert.equal(await client.redirects.resolve(collection, 'missing'), null);
    await assert.rejects(client.redirects.resolve(collection, 'disabled'), { code: 'api_disabled' });
    await assert.rejects(client.redirects.resolve(collection, 'invalid'), { code: 'invalid_response' });
  }
});

test('reads a published form and submits typed field values without credentials', async () => {
  const slug = 'demo-form';
  const definition = {
    name: 'Demo', slug, submit_label: 'Send', success_message: 'Thank you',
    fields: [
      { key: 'email', label: 'Email', type: 'email', required: true },
      { key: 'count', label: 'Seats', type: 'number', required: false },
      { key: 'updates', label: 'Updates', type: 'checkbox', required: false },
    ],
  };
  const values = { email: 'writer@example.com', count: 0, updates: false };
  const signal = new AbortController().signal;
  const client = createPocketPressClient({ baseUrl: `${baseUrl}/cms/`, async fetch(input, init) {
    assert.equal(init.credentials, 'omit');
    assert.equal(init.signal, signal);
    if (init.method !== 'POST') {
      assert.equal(input, `${baseUrl}/cms/api/v1/forms/demo-form`);
      return Response.json({ data: definition });
    }
    assert.equal(input, `${baseUrl}/cms/api/v1/forms/demo-form/submissions`);
    assert.equal(new Headers(init.headers).get('content-type'), 'application/json');
    assert.deepEqual(JSON.parse(init.body), { values });
    return Response.json({ data: { submitted: true } }, { status: 201 });
  } });
  assert.deepEqual(await client.forms.get(slug, { signal }), definition);
  assert.deepEqual(await client.forms.submit(slug, values, { signal }), { submitted: true });
  await assert.rejects(client.forms.get('..'), TypeError);
});

test('retains field errors on rejected form submissions and rejects invalid success payloads', async () => {
  const client = createPocketPressClient({ baseUrl, async fetch(input) {
    if (new URL(input).pathname.includes('/invalid/')) return Response.json({ data: {} });
    return Response.json({ error: { code: 'validation_failed', message: 'Validation failed.', details: { 'values.email': 'Required.' } } }, { status: 400 });
  } });
  await assert.rejects(client.forms.submit('contact', {}), { status: 400, code: 'validation_failed', details: { 'values.email': 'Required.' } });
  await assert.rejects(client.forms.submit('invalid', {}), { code: 'invalid_response' });
});

test('preserves advanced form layout, steps, constraints and public CAPTCHA metadata', async () => {
  const definition = {
    name: 'Booking', slug: 'booking', submit_label: 'Book', success_message: 'Received',
    steps: [
      { id: 'travel', title: 'Travel', description: 'When do you arrive?' },
      { id: 'contact', title: 'Contact' },
    ],
    fields: [
      { key: 'arrival', type: 'date', label: 'Arrival', required: true, step_id: 'travel', width: 'half' },
      { key: 'guests', type: 'number', label: 'Guests', required: true, step_id: 'travel', width: 'half', min: 0, max: 3 },
      { key: 'room', type: 'radio', label: 'Room', required: true, step_id: 'travel', new_row: true, options: ['King', 'Twin'] },
      { key: 'phone', type: 'tel', label: 'Phone', required: false, step_id: 'contact', width: 'third' },
      { key: 'website', type: 'url', label: 'Website', required: false, step_id: 'contact', placeholder: 'https://…' },
      { key: 'note', type: 'textarea', label: 'Note', required: false, step_id: 'contact', help_text: 'Optional.', min_length: 0, max_length: 120 },
    ],
  };
  for (const provider of ['turnstile', 'hcaptcha']) {
    const published = { ...definition, captcha_provider: provider, captcha_site_key: 'public-widget-key' };
    const values = { arrival: '2027-11-09', guests: 0, room: 'Twin', phone: '+49 123', website: 'https://example.com', note: '' };
    const client = createPocketPressClient({ baseUrl, async fetch(_url, init) {
      if (init.method !== 'POST') return Response.json({ data: published });
      assert.equal(init.credentials, 'omit');
      assert.deepEqual(JSON.parse(init.body), { values, captcha_token: 'visitor-response', website: '' });
      return Response.json({ data: { submitted: true } }, { status: 201 });
    } });
    assert.deepEqual(await client.forms.get('booking'), published);
    assert.deepEqual(await client.forms.submit('booking', values, { captchaToken: 'visitor-response', website: '' }), { submitted: true });
  }
});

test('preserves CAPTCHA validation, stale form and provider unavailable errors', async () => {
  for (const [status, code, details] of [
    [400, 'validation_failed', { captcha_token: 'Complete the verification and try again.' }],
    [409, 'form_changed', null],
    [503, 'captcha_unavailable', null],
  ]) {
    const client = createPocketPressClient({ baseUrl, async fetch() {
      return Response.json({ error: { code, message: 'Form unavailable.', details } }, { status });
    } });
    await assert.rejects(client.forms.submit('contact', {}), { status, code, details });
    if (status === 503) await assert.rejects(client.forms.get('contact'), { status, code, details });
  }
});
