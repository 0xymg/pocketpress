# Connecting your frontend to PocketPress

PocketPress exposes all published content via a stable `/api/v1` REST API. This guide shows how to fetch and display PocketPress posts from your frontend.

## Fetching posts

The [`@pocketpress/sdk`](../sdk/README.md) package wraps the public API and
provides TypeScript types for posts, taxonomy and pagination. Build the npm
tarball from a PocketPress checkout, then install it in your frontend.

```bash
# In the PocketPress checkout
npm ci --prefix sdk
npm pack ./sdk --pack-destination ./sdk

# In your frontend
npm install /path/to/pocketpress/sdk/pocketpress-sdk-0.1.0.tgz
```

### Searching posts

```typescript
import { createPocketPressClient } from "@pocketpress/sdk";

const client = createPocketPressClient({ baseUrl: "https://cms.example.com" });
const { data: posts, meta } = await client.posts.list({
  search: "release notes",
  category: "product",
  page: 1,
  perPage: 10,
});
```

Request `GET /api/v1/posts?search=release%20notes` to search published titles,
excerpts and plain-text bodies. Each query word matches a word prefix, so
`releas not` can match “Release notes”. Search ignores letter case and common
Latin accents. Words may match across different fields.

Search works with pagination, ordering, and category, tag, featured and
author filters. It also works on category and tag post lists. The response
uses the usual `data` and `meta` fields. Nonblank queries use
`Cache-Control: no-store`. Queries with no searchable words or beyond 256
characters or 16 words return an empty list.

### Next.js (App Router)

```typescript
// app/blog/page.tsx
import { createPocketPressClient } from "@pocketpress/sdk";

const client = createPocketPressClient({
  baseUrl: process.env.NEXT_PUBLIC_CMS_URL || "http://localhost:8090",
  fetch: (url, init) => fetch(url, {
    ...init,
    next: { revalidate: 60 }, // Revalidate every 60 seconds
  }),
});

export default async function Blog() {
  const { data: posts } = await client.posts.list();
  return (
    <ul>
      {posts.map((post) => (
        <li key={post.id}>
          <a href={`/blog/${post.slug}`}>{post.title}</a>
        </li>
      ))}
    </ul>
  );
}
```

### Astro

```astro
---
// src/pages/blog/index.astro
import { createPocketPressClient } from "@pocketpress/sdk";

const client = createPocketPressClient({
  baseUrl: import.meta.env.PUBLIC_CMS_URL || "http://localhost:8090",
});
const { data: posts } = await client.posts.list();
---

<ul>
  {posts.map((post) => (
    <li>
      <a href={`/blog/${post.slug}`}>{post.title}</a>
    </li>
  ))}
</ul>
```

### SvelteKit

```typescript
// src/routes/blog/+page.server.ts
import { createPocketPressClient } from "@pocketpress/sdk";
import type { PageServerLoad } from "./$types";

export const load: PageServerLoad = async ({ fetch }) => {
  const client = createPocketPressClient({ baseUrl: "http://localhost:8090", fetch });
  const { data: posts } = await client.posts.list();
  return { posts };
};
```

## Published forms

Build a form under **Forms** in the admin and publish it. Share its hosted URL
or embed it in your frontend, using the CMS origin and the published form slug.

```html
<a href="https://cms.example.com/f/contact">Contact us</a>
<iframe src="https://cms.example.com/f/contact" title="Contact us"
  width="100%" height="620" loading="lazy"></iframe>
```

For cross-origin embedding, configure the frontend origin in the instance’s
CORS origins or as the site URL. Choose a frame height to fit the form.
To match your own design, render the published fields instead. The SDK reads
and submits forms without a session or API key.

```typescript
const contact = await client.forms.get('contact');
// Example form with an email field and an optional checkbox.
const values = { email: 'reader@example.com', updates: false };
const receipt = await client.forms.submit(contact.slug, values);
if (receipt.submitted) console.log(contact.success_message);
```

The equivalent browser requests use a JSON object keyed by field key.

```javascript
const formURL = 'https://cms.example.com/api/v1/forms/contact';
const definition = await fetch(formURL, { credentials: 'omit' });
if (!definition.ok) throw new Error('Form unavailable');
const { data: form } = await definition.json();
const response = await fetch(formURL + '/submissions', {
  method: 'POST', credentials: 'omit',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ values: { email: 'reader@example.com', updates: false } }),
});
if (response.ok) console.log(form.success_message);
```

| Field type | Submission value |
| --- | --- |
| `text`, `textarea`, `email` | String |
| `number` | JSON number |
| `select` | One string from the published `options` |
| `checkbox` | Boolean. A required checkbox must be `true` |

Use the stable `key` for inputs and the human-readable `label` for display.
Send only keys defined on the published form. A submission that passes
validation returns HTTP 201 and `{"data":{"submitted":true}}`. For field errors,
read `PocketPressError.details` or the REST error’s `details` object, which
uses keys such as `values.email`. For HTTP 429, wait for the interval in
the `Retry-After` header before resubmitting. Browser calls from a separate
frontend require its origin in the CORS allowlist.

Saving a draft keeps the currently published definition live until it is
republished. Unpublishing closes public submissions. Owners and editors can
read submissions in the admin, including the field definitions used when
each response was submitted. To remove a single response, an editor or owner
can call `DELETE /api/admin/v1/forms/{id}/submissions/{submissionID}` with
their admin session. The response must belong to the specified form.

### Embed a form in post or page content

Place a shortcode on its own paragraph in the editor or in imported Markdown.
Use the form’s published slug.

```text
[form slug="demo-talebi"]
```

PocketPress turns the shortcode into a lazy-loaded iframe in public post and
page `content_html`, including list and token-preview responses. The form title
supplies the iframe’s accessible name. Unpublishing or deleting the form hides
the embed. The editor keeps the shortcode so republishing restores it. A code
block or inline code span displays the shortcode literally.

For a separately hosted frontend, set `PP_PUBLIC_URL` to the CMS URL, including
any base path (for example `https://cms.example.com/admin`). Without that
setting the iframe uses the local path `/f/demo-talebi`. Configure the frontend
origin for frame embedding as described above. If the frontend sanitizes
PocketPress HTML again, allow iframe sources only from the CMS’s hosted form
path.

## Media folders

Folder membership is admin metadata. Moving an image or renaming a folder
preserves the public `/api/files/{id}/{filename}` URL already used in posts
and pages. Editors and owners can browse the folder tree with
`GET /api/admin/v1/media-folders`. Top-level folders have an empty `parent_id`.

Use `GET /api/admin/v1/media?folder_id={id}` for a folder’s immediate files,
`?folder_id=` for files at the root, or omit the parameter for the entire
library. Uploads accept an optional `folder_id` multipart field. To move an
existing file, send `{"folder_id":"…"}` to `PUT /api/admin/v1/media/{id}/folder`.
An empty destination moves the file back to the root.

## CORS setup

Cross-origin requests require explicit allowlist configuration. In the PocketPress admin, go to **Settings → API & Preview** and add your frontend URL to **CORS Origins**, or set `PP_CORS_ORIGINS` at startup:

For Compose, set `PP_CORS_ORIGINS=https://example.com,https://www.example.com`
in your deployment's `.env`, then run `docker compose up -d` to apply it.

## Standalone pages

Use `/api/v1/pages` for a paginated list or `/api/v1/pages/{slug}` for a single
published page. The SDK supports both routes.

```typescript
const { data: pages } = await client.pages.list({ sort: 'title', perPage: 50 });
const about = await client.pages.get('about');
```

Page lists support search, author filtering, sorting and pagination. Unpublished
pages return `404` on the public detail endpoint. Published detail responses
support `ETag` and `If-None-Match`.

## Redirecting old slugs

After a public post or page changes slug, its former public slugs resolve
directly to the latest published slug. PocketPress starts recording changes
when the slug redirect migration is installed. Check for a redirect after
the published detail lookup returns `post_not_found` or `page_not_found`.

For example, a SvelteKit blog detail route can send the browser to the new URL.

```typescript
// src/routes/blog/[slug]/+page.server.ts
import { error, redirect } from '@sveltejs/kit';
import { createPocketPressClient, PocketPressError } from '@pocketpress/sdk';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, url, fetch }) => {
  const client = createPocketPressClient({ baseUrl: 'https://cms.example.com', fetch });
  try {
    return { post: await client.posts.get(params.slug) };
  } catch (cause) {
    if (!(cause instanceof PocketPressError) || cause.code !== 'post_not_found') throw cause;
  }

  const move = await client.redirects.resolve('posts', params.slug);
  if (move) redirect(move.status, `/blog/${encodeURIComponent(move.to_slug)}${url.search}`);
  error(404, 'Post not found');
};
```

Use `'pages'` and the site's page route for standalone pages. The equivalent
REST call is `GET /api/v1/redirects/{collection}/{old_slug}`.
It returns `{"data":{"from_slug":"first","to_slug":"latest","status":301}}` on
a match. Unknown slugs, current URLs and entries taken offline return
`404 redirect_not_found`. A newly published entry can reclaim a former slug.

## Custom fields

Open **Settings → Custom Fields** as the owner. Choose **Posts**, **Pages** or
**Posts and pages**, then give each field a stable key such as `hero_headline`.
You can expand an existing group to both content types if its field keys are
available in the other type. Each entry stores its own values. Required values
can be left blank in drafts and are checked before publication or scheduling.

| Field type | Value |
|---|---|
| Text, Text Area, Email, URL, Select, Radio Button, Button Group | String. URLs require HTTP or HTTPS |
| File and oEmbed | HTTP or HTTPS URL. File can reference an externally hosted attachment. The frontend decides how to embed oEmbed URLs |
| Number and Range | JSON number |
| True / False | `true` or `false` |
| Checkbox | Array of selected option strings |
| Image and Gallery | Media ID or array of IDs when writing. Public and preview responses return image objects with `url`, `width`, `height` and `alt` |
| WYSIWYG Editor | Write a Lexical document and its HTML as `{ json, html }`. Public and preview responses use sanitized HTML |
| Link | `{ url, title, new_tab }` |
| Post Object, Page Link and User | PocketPress entry or user ID |
| Relationship and Taxonomy | Array of entry IDs or typed term IDs such as `category:<id>` and `tag:<id>` |
| Date Picker, Date Time Picker and Time Picker | Local strings in `YYYY-MM-DD`, `YYYY-MM-DDTHH:mm` and `HH:mm` formats |
| Color Picker and Icon Picker | Hex color or icon name |
| Google Map | `{ lat, lng, address }` from coordinates entered in the editor |
| Group and Clone | Nested object. Clone copies definitions from a saved group when configured |
| Repeater and Flexible Content | Array of row objects. Flexible Content rows include an `acf_fc_layout` key |
| Password | Masked text for editing. Omitted from public and preview API output |
| Tab, Accordion and Message | Editor-only controls with no stored value |

REST and SDK responses include `custom_fields` when the entry has configured
values. The frontend chooses how to render them. Resolve relative media paths
against the CMS origin. API updates merge by key. Send `null` to clear a value
and restore its default if configured. Templates should handle missing values
in older entries. The settings editor preserves existing field keys, types and
select options to keep saved values compatible.

```typescript
const headline = about.custom_fields?.hero_headline;
const title = typeof headline === 'string' ? headline : about.title;
```

## Previewing drafts

Generate a preview token from the admin UI, or use the admin API:

```bash
curl -X POST http://localhost:8090/api/admin/v1/posts/{post_id}/preview-token \
  -H "Authorization: Bearer <session_token>" \
  -H "Content-Type: application/json"
```

For a page, use `POST /api/admin/v1/pages/{page_id}/preview-token`. The
response includes a token valid for 15 minutes and a preview URL.

```json
{
  "token": "...",
  "expires_at": "2026-08-02T12:15:00Z",
  "preview_url": "https://yoursite.com/preview?collection=posts&slug=draft-post&token=..."
}
```

Configure your frontend preview URL in **Settings → API & Preview**. Use a template like:

```
https://yoursite.com/preview?collection={collection}&slug={slug}&token={token}
```

On your preview route, fetch the draft:

```typescript
// Fetch in your server-side preview route.
const path = collection === 'pages' ? 'pages' : 'posts';
const res = await fetch(
  `https://cms.example.com/api/v1/preview/${path}/${encodeURIComponent(slug)}?token=${encodeURIComponent(token)}`,
  { cache: 'no-store' },
);
if (!res.ok) return { notFound: true };
const { data: entry } = await res.json();
```

Both preview routes send `Cache-Control: no-store` and remain available with
valid tokens while the public content API is disabled.

## Webhook-triggered rebuilds

### Filtering webhooks

Use **Settings → Webhooks → Post filters** to select the categories or tags
that should trigger a rebuild. An empty group matches any post. Within each
nonempty group, any selected term matches. If both groups have selections,
the post needs a match in both groups.

A `post.updated` event matches either the complete previous selection on the
post or its current selection. For example, removing the `Changelog`
category from a live post still triggers a webhook subscribed to updates for
that category, so the receiver can remove the post from its listing. An
update queues at most one delivery per webhook. Publication, removal from
publication (including archive), and deletion use the post's associations
at that event. **Send test** always queues a delivery for the selected
webhook. Already queued deliveries follow the normal retry policy.

The owner-only admin API accepts `category_ids` and `tag_ids` in `POST
/api/admin/v1/webhooks` and `PATCH /api/admin/v1/webhooks/{id}`. Use arrays of
term IDs from the admin categories or tags endpoint. Send `[]` to clear a
filter group. Omitted fields in PATCH retain their saved lists. IDs survive
term renames. Deleted terms remain selected until removed from the filter
and match no posts. Term management and post events follow their existing
independent lifecycle.

### Receiving deliveries

Subscribe to `page.published`, `page.updated`, `page.unpublished` and
`page.deleted` to revalidate standalone routes. A page event contains `data.page`
with `id`, `slug`, `status` and `published_at`. When a page is renamed,
`page.updated` includes `data.page.previous_slug` so you can revalidate both
routes. Post category and tag filters apply only to `post.*` subscriptions.

Verify the signature in your deploy handler before using the delivery:

```typescript
// Node.js example
import crypto from "crypto";

export async function handleWebhook(req: any) {
  const signature = req.headers["x-pocketpress-signature"];
  const timestamp = req.headers["x-pocketpress-timestamp"];
  const secret = process.env.POCKETPRESS_WEBHOOK_SECRET;

  const body = req.rawBody; // Raw request body (string)
  const computed = crypto
    .createHmac("sha256", secret)
    .update(timestamp + "." + body)
    .digest("hex");

  if (
    !crypto.timingSafeEqual(
      Buffer.from(signature),
      Buffer.from("sha256=" + computed)
    )
  ) {
    throw new Error("Invalid signature");
  }

  // Signature verified; trigger your rebuild
  console.log("Rebuilding site...");
}
```

Configure the webhook URL and secret in the admin UI (**Settings → Webhooks**). PocketPress retries failed deliveries automatically.

## Response shape

Every post includes these fields. See `api/openapi.yaml` for full details:

```json
{
  "id": "post_id",
  "title": "Post title",
  "slug": "post-slug",
  "excerpt": "Short summary",
  "content_html": "<p>Sanitized HTML</p>",
  "cover_image": {
    "url": "/api/files/{id}/image.jpg",
    "width": null,
    "height": null,
    "alt": "Alt text"
  },
  "author": {
    "id": "user_id",
    "name": "Author name"
  },
  "categories": [
    {
      "id": "cat_id",
      "name": "Category",
      "slug": "category"
    }
  ],
  "tags": [
    {
      "id": "tag_id",
      "name": "Tag",
      "slug": "tag"
    }
  ],
  "featured": false,
  "seo": {
    "title": "Custom SEO title",
    "description": "Meta description",
    "canonical_url": "https://example.com/path",
    "og_image_url": "/api/files/{id}/image.jpg"
  },
  "published_at": "2026-08-02T12:00:00Z",
  "updated_at": "2026-08-02T12:00:00Z"
}
```

File URLs (`cover_image.url`, `seo.og_image_url`) are relative paths. Resolve them against the PocketPress instance URL (e.g., `PP_PUBLIC_URL`).
Posts use a separately selected OG image when set and fall back to the cover image otherwise.

### Search metadata

Use the entry title and excerpt when `seo.title` and `seo.description` are empty.
Use the product URL for the canonical link when `seo.canonical_url` is empty.
**Exclude from search indexing** in the editor removes a published entry from
the sitemap and sets `seo.noindex` to `true` in the API. When the flag is true,
render `<meta name="robots" content="noindex">` in the product page's head or
return an `X-Robots-Tag: noindex` header. The entry remains accessible at its
published URL. Keep the URL crawlable so search engines can read the directive.
[Google Search Central](https://developers.google.com/search/docs/crawling-indexing/block-indexing)

## Image variants

Add `width`, `height` or `format` to a PocketPress file URL to create a
variant on demand. For example, build two display sizes for a cover image.

```typescript
function coverVariantUrls(coverImageUrl: string, cmsUrl: string) {
  return [480, 960].map((width) => {
    const url = new URL(coverImageUrl, cmsUrl);
    url.searchParams.set("width", String(width));
    url.searchParams.set("format", "webp");
    return url.toString();
  });
}
```

For an HTML `srcset` with width descriptors, use sizes at or below the source
width. Smaller originals are served at their natural size and unusually tall
images may also be limited by the height bound. The post API's `width` and
`height` describe the original stored image before EXIF orientation is applied.

| Parameter | Behavior |
| --- | --- |
| `width` | Maximum output width, from 1 to 2048 pixels |
| `height` | Maximum output height, from 1 to 2048 pixels |
| `format` | `jpeg` (or `jpg`), `png` or lossless `webp`. Defaults to the source format |

The image fits inside the bounds without cropping or enlarging. An omitted
dimension defaults to a maximum of 2048 pixels. Variants from JPEG sources
apply EXIF orientation. JPEG output uses a white background where the
source is transparent. PNG and WebP output retain transparency.

Static JPEG, PNG and WebP sources can be transformed up to 16 million pixels
and 20 MiB per source file. Use the original URL for GIF and animated images.
Removing all transformation parameters serves the uploaded file as-is.
Variants work with local and S3-compatible storage and are held in a bounded
in-memory cache. Responses are cacheable for 24 hours and support `HEAD` and
`If-None-Match`. If a CDN fronts PocketPress, include `width`, `height` and
`format` in its cache key. A `503 image_transform_busy` response includes
`Retry-After: 1`.

## Feeds and sitemap

Set **Post URL template** in Settings → API & Preview to your public frontend route,
for example `https://product.example.com/blog/{slug}`. The template accepts an
absolute HTTP(S) URL with `{slug}` in its path or query. Credentials, fragments
and other placeholders are rejected. It is stored independently of the preview
URL template, which continues to use `{token}` for authorized draft previews.

Set **Page URL template** to include published pages in the sitemap, for
example `https://product.example.com/{slug}`. Both templates must share an origin
when configured together. The owner can set them through the admin API:

```http
PATCH /api/admin/v1/settings
Content-Type: application/json

{"post_url_template":"https://product.example.com/blog/{slug}","page_url_template":"https://product.example.com/{slug}"}
```

An omitted field preserves the current template. `null` or an empty string
clears it. Existing installations keep their content and settings when migration
`0003_discovery` adds this optional field; no default frontend route is assumed.

Public endpoints:

- `GET /api/v1/feed.xml` — RSS 2.0 summary feed.
- `GET /api/v1/atom.xml` — Atom summary feed.
- `GET /api/v1/sitemap.xml` — published post and page URLs for configured templates, with `lastmod` values.

Feeds default to the latest 20 published posts in descending publication order.
`?limit=50` changes the count (maximum 100; invalid or non-positive values use
20). Summaries are plain text, author emails are omitted, and entry identifiers
remain stable when post slugs change. A valid canonical URL takes priority over
the generated URL; invalid legacy canonical values fall back to the template.

The sitemap ignores feed limits and pagination. It merges duplicate URLs using
their latest modification time and excludes canonical URLs outside the template's
origin. It returns JSON `422 sitemap_too_large` if there are more than 50,000
published entries or the resulting document exceeds 50 MiB.

All three endpoints use the same publication visibility rules as the content
API and are disabled by `public_api_enabled=false` (`404 api_disabled`). The feeds
require a post template, and the sitemap requires at least one template. Missing
configuration returns JSON `409 post_url_template_required`. Success responses use
XML with a 60-second cache, a strong ETag and conditional `304` support; weak
ETags, ETag lists, `*` and `HEAD` requests are supported too.

### Feed discovery

Add these links to your product website's HTML head (using your actual CMS URL):

```html
<link rel="alternate" type="application/rss+xml" title="Product updates" href="https://cms.example.com/api/v1/feed.xml">
<link rel="alternate" type="application/atom+xml" title="Product updates" href="https://cms.example.com/api/v1/atom.xml">
```

### Hosting the sitemap on the product domain

When the CMS is on a different origin, proxy the sitemap through the product
website. For example, in a Next.js App Router project:

```typescript
// app/sitemap.xml/route.ts
export async function GET() {
  const upstream = await fetch(
    `${process.env.POCKETPRESS_URL}/api/v1/sitemap.xml`,
    { next: { revalidate: 60 } },
  );
  return new Response(upstream.body, {
    status: upstream.status,
    headers: {
      "Content-Type": upstream.headers.get("Content-Type") ?? "application/xml",
      "Cache-Control": upstream.headers.get("Cache-Control") ?? "no-store",
    },
  });
}
```

Reference `https://product.example.com/sitemap.xml` in the product site's
`robots.txt` and submit that frontend URL to search engines. PocketPress
continues to supply the content API; the product frontend renders the pages.

Format references: [RSS 2.0](https://www.rssboard.org/rss-specification),
[Atom (RFC 4287)](https://www.rfc-editor.org/rfc/rfc4287), and the
[Sitemap protocol](https://www.sitemaps.org/protocol.html).
