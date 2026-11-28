# PocketPress SDK

`@pocketpress/sdk` is an ES module with TypeScript declarations for reading
published posts, standalone pages, taxonomy and forms from a PocketPress instance. It uses `fetch` in
modern browsers and Node.js 20+ and has no runtime dependencies.

## Install from a checkout

```bash
# From the PocketPress repository root
npm ci --prefix sdk
npm pack ./sdk --pack-destination ./sdk

# From your frontend project
npm install /path/to/pocketpress/sdk/pocketpress-sdk-0.1.0.tgz
```

## Read your blog

```typescript
import { createPocketPressClient, PocketPressError } from '@pocketpress/sdk';

const client = createPocketPressClient({ baseUrl: 'https://cms.example.com' });

const { data: posts, meta } = await client.posts.list({
  search: 'release notes',
  category: 'product',
  page: 1,
  perPage: 10,
});

try {
  const post = await client.posts.get('november-release');
  console.log(post.title, post.content_html);
} catch (error) {
  if (error instanceof PocketPressError && error.code === 'post_not_found') {
    console.log('This post is unavailable.');
  } else {
    throw error;
  }
}

const { data: pages } = await client.pages.list({ perPage: 10, sort: 'title' });
const about = await client.pages.get('about');
const heading = about.custom_fields?.hero_headline;
console.log(typeof heading === 'string' ? heading : about.title);
```

Use the instance URL as `baseUrl`, including the path prefix if it is served
under one. `https://example.com/cms` becomes `https://example.com/cms/api/v1`.
Pass a custom `fetch` in the client options to use your framework's caching
or request context. For cross-origin browser requests, add the frontend
origin to **Settings → API & Preview → CORS Origins** in PocketPress.

| Method | Result |
| --- | --- |
| `forms.get(slug, request?)` | `PublishedForm` |
| `forms.submit(slug, values, request?)` | `{ submitted: true }` |
| `posts.list(filters?, request?)` | `{ data: Post[], meta: Pagination }` |
| `posts.get(slug, request?)` | `Post` |
| `pages.list(filters?, request?)` | `{ data: Page[], meta: Pagination }` |
| `pages.get(slug, request?)` | `Page` |
| `redirects.resolve("posts" \| "pages", oldSlug, request?)` | `SlugRedirect \| null` |
| `categories.list(request?)` | `Category[]` |
| `categories.get(slug, request?)` | `Category` |
| `categories.posts(slug, filters?, request?)` | Post list for that category |
| `tags.list(request?)` | `Tag[]` |
| `tags.get(slug, request?)` | `Tag` |
| `tags.posts(slug, filters?, request?)` | Post list for that tag |

Post lists accept `search`, `category` and `tag` slugs, `featured` (`true` or
`false`), `author` (ID), `page`, `perPage` (maximum 100) and `sort`. Sort by
`published_at`, `-published_at`, `title` or `-title`. On scoped lists, the
category or tag in the path sets that filter. Responses use API field names
such as `content_html`, `published_at` and `meta.total_pages`. Media paths
such as `cover_image.url` are relative to the PocketPress origin.

Page lists accept `search`, `author`, `page`, `perPage` and `sort`. Both `Post`
and `Page` may expose `custom_fields` as a map of field keys to strings,
numbers, booleans or media objects with the same shape as `cover_image`.

All methods accept a final `{ signal }` argument for cancellation. API errors
expose `status`, `code` and `details` through `PocketPressError`. Unrecognized
HTTP errors use `http_error`, invalid response envelopes use
`invalid_response`, and Fetch network and abort errors propagate directly.

## Render and submit a form

`forms.get` returns the published fields in display order. When `steps` is
present, render the steps in order and group fields by `step_id`. Keep answers
from earlier steps and send them all on the final submission. A missing
`width` means full width. A field with `new_row: true` starts its own row.
Field definitions also carry the placeholder, help text and configured length
or number limits.

Pass a JSON number for a number field, a boolean for a checkbox and one option
string for either a radio or select field. A date uses `YYYY-MM-DD`. Telephone
numbers, email addresses and absolute HTTP(S) URLs are strings.

For a protected form, render the widget specified by `captcha_provider` using
`captcha_site_key`. Set the Turnstile widget action to `form_submit`. Pass
the single-use token from the widget callback as `captchaToken`.

```typescript
import type { FormValues } from '@pocketpress/sdk';

const form = await client.forms.get('contact');
async function sendAnswers(answers: FormValues, captchaToken?: string) {
  await client.forms.submit(form.slug, answers, { captchaToken });
  return form.success_message;
}
```

Field errors from the server use `values.<key>` in `PocketPressError.details`.
For a `captcha_token` error, ask the widget for a fresh response before
retrying. A `409 form_changed` calls for reloading the form definition.

Run the package tests from the PocketPress root with `npm test --prefix sdk`.
