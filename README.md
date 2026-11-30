<p align="center">
  <img src="admin/src/lib/assets/pocketpress-rounded.svg" alt="PocketPress logo" width="80" height="80">
</p>

<h1 align="center">PocketPress</h1>

<p align="center"><strong>Open-source headless CMS for humans and AI agents</strong></p>

<p align="center">
  Write, review, and publish product blogs, release notes, and pages in one editorial workflow.<br>
  Self-host PocketPress and connect it to Next.js, Astro, SvelteKit, or any frontend that speaks HTTP.
</p>

<p align="center">
  <a href="#install-pocketpress">Install</a> ·
  <a href="https://github.com/312-Technologies/pocketpress/releases">Releases</a> ·
  <a href="#explore-the-workspace">Screenshots</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="LICENSE">MIT License</a>
</p>

![PocketPress dashboard showing recently edited posts, drafts, and publishing status](docs/screenshots/pocketpress-dashboard.png)

## From first draft to live on your site

- **Give your team a place to write.** Create posts and pages in a rich-text editor, share draft previews, and schedule updates. Use revision history and editorial review as your team grows.
- **Bring an existing blog.** Import Markdown, Ghost, or WordPress content. Set canonical URLs, search metadata, and social images. Publish RSS and Atom feeds alongside your sitemap.
- **Keep control of your frontend.** Fetch posts and pages through the REST API or TypeScript SDK. Use webhooks to trigger site builds and custom fields to model content for your site.
- **Connect your tools.** Build forms for your website. AI agents can prepare drafts through the Agent API or MCP and submit them for editorial review. Publishing and scheduling require explicit permission.

![PocketPress editor with an article draft and publishing controls](docs/screenshots/pocketpress-editor.png)

## Install PocketPress

On a fresh Debian or Ubuntu server, point your domain at the server and open ports 80 and 443. Replace `cms.example.com` with your domain and run the installer.

```sh
curl -fsSLo pocketpress-install.sh https://github.com/312-Technologies/pocketpress/releases/download/v0.1.0-beta.6/install.sh && sudo sh pocketpress-install.sh cms.example.com
```

Open the HTTPS setup link printed by the installer. SQLite and local uploads are ready to use. The setup wizard also supports PostgreSQL, MySQL, and configured S3-compatible storage.

[Public beta release](https://github.com/312-Technologies/pocketpress/releases/tag/v0.1.0-beta.6) · [Docker and production setup](https://github.com/312-Technologies/pocketpress/blob/v0.1.0-beta.6/README.md#quick-start)

## Explore the workspace

| Publishing calendar | Media library |
| --- | --- |
| [![Calendar with scheduled posts](docs/screenshots/pocketpress-calendar.png)](docs/screenshots/pocketpress-calendar.png) | [![Media library with folders and image thumbnails](docs/screenshots/pocketpress-media.png)](docs/screenshots/pocketpress-media.png) |
| **Form builder** | **AI agent settings** |
| [![Form builder with a two-step feedback form](docs/screenshots/pocketpress-forms.png)](docs/screenshots/pocketpress-forms.png) | [![Agent credentials and their assigned permissions](docs/screenshots/pocketpress-agents.png)](docs/screenshots/pocketpress-agents.png) |

## Documentation

- [Frontend integration for Next.js, Astro, and SvelteKit](https://github.com/312-Technologies/pocketpress/blob/v0.1.0-beta.6/docs/integration.md)
- [Content API reference](https://github.com/312-Technologies/pocketpress/blob/v0.1.0-beta.6/api/openapi.yaml) and [JavaScript/TypeScript SDK](https://github.com/312-Technologies/pocketpress/tree/v0.1.0-beta.6/sdk)
- [Agent API and MCP](https://github.com/312-Technologies/pocketpress/blob/v0.1.0-beta.6/docs/agent-api.md)

PocketPress is maintained by [312 Technologies](https://github.com/312-Technologies) and released under the [MIT License](LICENSE). Bug reports and feature ideas are welcome in [GitHub Issues](https://github.com/312-Technologies/pocketpress/issues).

<details>
<summary>Technical reference for this branch</summary>

### Docker

```bash
docker compose up
```

Creates a PocketPress instance at http://localhost:8090. Data persists in a named volume.

Or use `docker run`:

```bash
docker run -p 8090:8090 -v pocketpress_data:/app/data pocketpress/pocketpress
```

### Single binary

Build:

```bash
make build
./pocketpress serve
```

Open http://localhost:8090 in your browser. The setup wizard will guide you through initialization.

## Configuration

All configuration is via environment variables (prefix `PP_`). CLI flags take precedence.

| Variable | Default | Description |
|---|---|---|
| `PP_ENV` | `development` | Runtime environment: `development` or `production` |
| `PP_HTTP_ADDR` | `0.0.0.0:8090` | TCP address to listen on |
| `PP_DATA_DIR` | `./pp_data` | Directory for SQLite database and local file uploads |
| `PP_PUBLIC_URL` | (empty) | Externally-reachable base URL (optional; used for preview URL template) |
| `PP_LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn`, `error` |
| `PP_APP_SECRET` | (empty) | Secret for signing preview tokens (auto-generated in development) |
| `PP_ENCRYPTION_KEY` | (empty) | Secret for encrypting webhook signing secrets at rest (auto-generated in development) |
| `PP_MAX_UPLOAD_MB` | `10` | Maximum size per file upload, in megabytes |
| `PP_STORAGE_DRIVER` | `local` | Storage backend: `local` or `s3` |
| `PP_S3_ENDPOINT` | (empty) | S3-compatible endpoint URL (required if driver is `s3`) |
| `PP_S3_REGION` | (empty) | S3 region (optional) |
| `PP_S3_BUCKET` | (empty) | S3 bucket name (required if driver is `s3`) |
| `PP_S3_ACCESS_KEY` | (empty) | S3 access key (required if driver is `s3`) |
| `PP_S3_SECRET_KEY` | (empty) | S3 secret key (required if driver is `s3`) |
| `PP_S3_FORCE_PATH_STYLE` | `false` | Use path-style S3 addressing (required for MinIO) |
| `PP_CORS_ORIGINS` | (empty) | CORS allowlist (comma-separated) |
| `PP_TRUSTED_PROXIES` | (empty) | Reverse proxy IPs to trust for X-Forwarded-For (comma-separated) |
| `PP_BACKUP_AUTO` | `true` | Run automatic backups while `serve` is running |
| `PP_BACKUP_INTERVAL` | `24h` | Minimum age of the newest backup before creating another (Go duration) |
| `PP_BACKUP_KEEP` | `7` | How many newest backup archives to retain under `<PP_DATA_DIR>/backups` |

**Production requirement:** When `PP_ENV=production`, both `PP_APP_SECRET` and `PP_ENCRYPTION_KEY` must be set to at least 32 characters, or the server refuses to start.

## CLI

```bash
pocketpress serve              # Start the HTTP server
pocketpress version            # Print version and exit
pocketpress migrate up         # Apply pending migrations
pocketpress migrate down       # Rollback the latest migration
pocketpress backup create      # Create a backup (database + local files)
pocketpress backup list        # List available backups
pocketpress backup restore     # Restore from a backup file
pocketpress backup prune       # Delete older backups (keeps newest N)
pocketpress user create        # Create or update a user (interactive)
pocketpress user reset-password # Reset a user's password (interactive)
```

## Content API

The public content API is at `/api/v1`. See `api/openapi.yaml` for the complete specification.

**Base example:**

```bash
curl https://cms.example.com/api/v1/posts
curl 'https://cms.example.com/api/v1/posts?q=pocketpress'
curl https://cms.example.com/api/v1/feed.rss
curl https://cms.example.com/api/v1/feed.atom
curl https://cms.example.com/api/v1/sitemap.xml
```

Full-text search (`q`) matches title, excerpt, and body plain text (SQLite FTS5). Results are ranked by relevance when `q` is set.

Media URLs (`/api/files/{id}/{filename}`) accept optional image transforms: `?w=&h=&fit=contain|cover|fill&fm=jpeg|png&q=82`. Variants are cached under `<PP_DATA_DIR>/transforms/`.

**Response structure:**

```json
{
  "data": [
    {
      "id": "post_id",
      "title": "Introducing PocketPress",
      "slug": "introducing-pocketpress",
      "excerpt": "A tiny blog backend for your product.",
      "content_html": "<p>...</p>",
      "cover_image": {
        "url": "/api/files/...",
        "width": null,
        "height": null,
        "alt": "..."
      },
      "author": {
        "id": "user_id",
        "name": "Author Name"
      },
      "categories": [],
      "tags": [],
      "featured": false,
      "seo": {
        "title": null,
        "description": null,
        "canonical_url": null,
        "og_image_url": null
      },
      "published_at": "2026-08-02T12:00:00Z",
      "updated_at": "2026-08-02T12:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total_items": 100,
    "total_pages": 5
  }
}
```

**Get a single post by slug:**

```bash
curl https://cms.example.com/api/v1/posts/introducing-pocketpress
```

Responses include an `ETag` header. Subsequent requests with `If-None-Match` return `304 Not Modified` if unchanged. List endpoints cache for 60 seconds; detail endpoints must revalidate.

**Learn more:** See `docs/integration.md` for frontend integration examples (Next.js, Astro, SvelteKit) and the full OpenAPI spec in `api/openapi.yaml`.

## JavaScript / TypeScript SDK

The `@pocketpress/sdk` package wraps the public `/api/v1` API with typed helpers (posts, categories, tags, feeds/sitemap, preview, ETags) plus Node webhook signature verification. See `sdk/README.md`.

```ts
import { PocketPress } from "@pocketpress/sdk";

const pp = new PocketPress({ baseUrl: "https://cms.example.com" });
const { data: posts } = await pp.posts.list({ page: 1 });
```

Pass `apiKey: "ppkey_…"` when the instance has Public API disabled (see **Settings → API keys**).

## API keys (private content API)

Owner-only **Settings → API keys** issues Bearer keys (`ppkey_…`) for private access when Public API is off. Scopes: `content:read`, `preview:read`. Raw keys are shown once and stored as SHA-256 hashes. See `docs/integration.md`.

## Import from Markdown

Authenticated editors can import `.md` / `.markdown` files from the admin Posts page, or via:

```bash
curl -X POST https://cms.example.com/api/admin/v1/posts/import/markdown \
  -H 'Content-Type: application/json' \
  -b 'pp_session=...' \
  -d '{"documents":[{"filename":"hello.md","markdown":"---\ntitle: Hello\ntags: [Go]\n---\n\n## Section\n\nBody.\n"}]}'
```

Optional YAML frontmatter (common aliases accepted):

| Post field | Keys (first match wins) |
|---|---|
| title | `title` |
| slug | `slug`, `permalink`, `url`, `path` (last path segment) |
| excerpt | `excerpt`, `summary`, `custom_excerpt`, `description` |
| status | `status` (`draft`/`published`, also `publish`/`public`/`live`/`unpublished`), or `draft: true\|false`, or `published: true\|false` |
| published_at | `published_at`, `date`, `publish_date`, or a timestamp `published` (implies published) |
| featured | `featured`, `feature` |
| tags | `tags`, `tag` |
| categories | `categories`, `category` |
| seo_title | `seo_title`, `meta_title`, `og_title` |
| seo_description | `seo_description`, `meta_description`, `og_description` (falls back to `description`) |
| canonical_url | `canonical_url`, `canonical` |

Categories/tags are matched by slugified name and created when missing. `cover_image` / `og_image` media ids are not inferred from URL frontmatter. Bodies convert to Lexical `content_json` + sanitized HTML. Multipart uploads use the `files` field (max 50 docs, 2 MiB each).

## Import from Ghost / WordPress

Authenticated editors can import a full site export from the admin Posts page, or via:

```bash
# Ghost content export (.json)
curl -X POST https://cms.example.com/api/admin/v1/posts/import/ghost \
  -b 'pp_session=...' \
  -F 'file=@ghost-export.json'

# WordPress WXR export (.xml)
curl -X POST https://cms.example.com/api/admin/v1/posts/import/wordpress \
  -b 'pp_session=...' \
  -F 'file=@wordpress.xml'
```

Behavior:

- Ghost: JSON export (`db[].data` or bare `posts`/`tags`/`posts_tags`). Only `type=post` rows; pages skipped. Prefer Ghost `lexical` when valid; otherwise HTML → Lexical. Tags via `posts_tags`. Status `published` publishes (and honors `published_at`); `scheduled`/`sent` import as drafts.
- WordPress: WXR XML. Only `wp:post_type=post`; pages/attachments/trash skipped. `content:encoded` → Lexical; categories/tags from `category` domains; `publish` honors `wp:post_date_gmt`.
- Feature/cover images are not downloaded. Max 20 MiB / 200 posts per request. Response shape matches Markdown import (`imported` / `failed`), keyed by `source_key` (slug).

## Webhooks

PocketPress can send webhooks when posts are published, updated, unpublished, or deleted.

**Signature verification:**

Every webhook request includes an `X-PocketPress-Signature` header computed as:

```
HMAC-SHA256(secret, timestamp + "." + raw_body)
```

Extract the timestamp from `X-PocketPress-Timestamp`, concatenate it with a dot and the raw request body, then verify the signature using your webhook secret. See `docs/integration.md` for a code example.

**Events:**

- `post.published` — A post transitioned to published
- `post.updated` — A published post was edited
- `post.unpublished` — A post was reverted to draft
- `post.deleted` — A post was permanently deleted

**Filters (v0.2):**

Each webhook may optionally filter by `category_ids` and/or `tag_ids`. Empty lists match every post. Within a list, any matching id is enough (OR). If both lists are non-empty, the post must match both dimensions (AND). Configure filters in **Settings → Webhooks** or via the admin API `filters` field. Test deliveries ignore filters.

**Retry schedule:**

Failed deliveries retry on this schedule:

1. Immediate
2. 1 minute
3. 5 minutes
4. 30 minutes
5. 2 hours

After five failed attempts, the delivery is marked failed. Manual retry is available in the admin UI.

## Backups

```bash
pocketpress backup create
```

Creates a `.zip` archive containing:

- The SQLite database (consistent live copy via `VACUUM INTO`)
- All local uploaded files
- A manifest with PocketPress version, timestamp, and storage driver

While `pocketpress serve` is running, automatic backups run by default (`PP_BACKUP_AUTO=true`): a new archive is written under `<PP_DATA_DIR>/backups` when the newest one is older than `PP_BACKUP_INTERVAL` (default `24h`), then older archives are pruned down to `PP_BACKUP_KEEP` (default `7`). Set `PP_BACKUP_AUTO=false` to disable. Manual `backup create` / `list` / `restore` / `prune` always work regardless.

**Important:** Stop the server before restoring a backup:

```bash
pocketpress backup restore ~/backups/pocketpress-backup-20261128-120000.zip
# or, when the data directory already has a database:
pocketpress backup restore --force ~/backups/pocketpress-backup-20261128-120000.zip
```

S3-hosted files are not copied into backups, but the manifest records that they are external.

## Development

**Requirements:**

- Go 1.26 or later
- Node.js 22 or later (for the admin SPA build)

**Commands:**

```bash
make dev       # Run backend and admin dev servers together
make test      # Run Go, admin, and SDK tests
make lint      # Check gofmt, go vet, admin lint, and SDK type-check
make build     # Build the admin SPA and compile the binary
make clean     # Remove build artifacts
```

**End-to-end tests:**

```bash
cd e2e
npm ci
npx playwright install chromium
npm test
```

## License

MIT. See LICENSE for details.

</details>
