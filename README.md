<img src="admin/src/lib/assets/pocketpress-rounded.svg" alt="" width="64" height="64">

# PocketPress

**You built the product. Don't build the blog backend too.**

PocketPress is a tiny, self-hosted blog backend for product developers. It gives an existing product website a clean writing dashboard and a stable content API. PocketPress is not a website builder and not a generic CMS.

## Features

- Single executable or Docker image (no framework, no external services required)
- First-run setup wizard
- Owner and editor sessions
- Posts and standalone pages with the Lexical rich-text editor, plus categories and tags for posts
- Typed custom fields for posts and pages, managed in the dashboard
- Draft, scheduled, published, and archived states with a scheduling calendar
- Author profiles, localized posts, reusable content templates, and per-post metadata
- Separate working drafts for changes to published posts and pages
- Editorial review with feedback, resubmission and approval
- Pre-publication checks for image descriptions, required custom fields and SEO metadata
- Nested media folders with stable image URLs, local or S3-compatible storage
- Form builder with hosted forms, website embeds and a submissions inbox
- On-demand image resizing and JPEG, PNG and WebP conversion
- SEO metadata (title, description, canonical URL, Open Graph image)
- Public REST API at `/api/v1` with pagination, filtering, caching, and ETags
- Slug history for permanent redirects on the frontend
- Full-text post search across title, excerpt and body in the admin and public API
- RSS/Atom summary feeds and an XML sitemap with configurable frontend post and page URLs
- Markdown, Ghost JSON and WordPress XML imports with preview and draft creation
- Preview tokens for sharing drafts and scoped API keys for private content
- Signed post and page webhooks for rebuilding your frontend
- Scoped Agent API and a local MCP server for draft creation, media and editorial preview
- Automatic SQLite backups with retention and manual archives for the database and local files
- OpenAPI specification

## Quick start

### Install on a server

Point a domain at a fresh Debian or Ubuntu server and open ports 80 and 443.
Run this on the server with your domain:

```bash
curl -fsSLo pocketpress-install.sh https://github.com/0xymg/pocketpress/releases/download/v0.1.0-beta.6/install.sh && sudo sh pocketpress-install.sh cms.example.com
```

The installer starts PocketPress as a system service and configures HTTPS.
Open the setup link printed by the installer, enter the setup code, and
follow the wizard to choose the database, choose media storage, and create
the first owner. SQLite and local storage work out of the box.

### Docker for local evaluation

```bash
PP_ENV=development docker compose up --build
```

Open http://127.0.0.1:8090 and complete the setup wizard. Compose binds the
HTTP port to the host loopback address and stores the database and local
uploads in a named volume. Set `PP_HOST_PORT` if port 8090 is in use.

### Docker in production

Copy `.env.example` to `.env` in the project directory and keep it private.
Set `PP_PUBLIC_URL` to your HTTPS admin URL. Run `openssl rand -hex 32` twice
and put one result in `PP_APP_SECRET` and the other in `PP_ENCRYPTION_KEY`.
Keep both values across redeploys and with your recovery credentials. The
application secret signs preview tokens, and the encryption key is required
to read stored webhook secrets.

```bash
docker compose up -d --build --wait
curl --fail http://127.0.0.1:8090/healthz
```

Terminate TLS at a reverse proxy on the same host. For example, put the
following in the host's Caddyfile, point your DNS record at the host, and
allow traffic to Caddy on ports 80 and 443. Keep the PocketPress HTTP port
behind the proxy. Use Docker Engine 28 or newer for loopback port isolation.

```caddyfile
cms.example.com {
    reverse_proxy 127.0.0.1:8090
}
```

Set `PP_SETUP_TOKEN` to a separate random value to protect the setup wizard
until you have created the owner account.
Complete setup and sign in at the HTTPS address. `PP_PUBLIC_URL` is the CMS
address, while the setup wizard's **Site URL** is the public website that
consumes your content. Set `PP_TRUSTED_PROXIES` to the specific proxy peer
addresses as seen by PocketPress, which may be the Docker bridge gateway for
a host proxy. Leave it empty if you have not verified the upstream address.
The edge proxy must set `X-Forwarded-For` from the real client connection.

See [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/)
and [Caddy reverse proxy headers](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#defaults).

### Single binary

Download the Linux archive for your architecture and its `SHA256SUMS` file
from [GitHub Releases](https://github.com/0xymg/pocketpress/releases).
Verify the archive before extracting it. To build from source:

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
| `PP_HOST_PORT` | `8090` | Host port for the Compose loopback binding |
| `PP_BACKUP_AUTO` | `true` | Automatic SQLite backups |
| `PP_BACKUP_INTERVAL` | `24h` | Interval between automatic backups |
| `PP_BACKUP_KEEP` | `7` | Number of recent archives to retain |
| `PP_DATA_DIR` | `./pp_data` | Directory for SQLite database and local file uploads |
| `PP_POSTGRES_URL` | (empty) | PostgreSQL connection URL for the PostgreSQL setup option |
| `PP_MYSQL_DSN` | (empty) | MySQL connection string for the MySQL setup option |
| `PP_SETUP_TOKEN` | (empty) | Protects first-run setup and enables entering a remote database connection in the wizard. Requires `PP_ENCRYPTION_KEY` and at least 32 characters |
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

First-run setup has three steps. Choose a database, choose media storage,
then enter the site details and create the owner account. Continuing from
the database step tests the connection from PocketPress before creating any
tables on an external database.

SQLite works by default. Before starting a fresh installation, set
`PP_POSTGRES_URL` for PostgreSQL 16 or newer, or `PP_MYSQL_DSN` for MySQL 8.4. Use an empty
database dedicated to PocketPress. The database user must be allowed to
create its schema and triggers. For a remote database, configure a verified
TLS connection with the provider. Example connection formats:

```dotenv
PP_POSTGRES_URL=postgresql://user:password@db.example.com:5432/pocketpress?sslmode=verify-full
PP_MYSQL_DSN=user:password@tcp(db.example.com:3306)/pocketpress?tls=true
```

With `PP_SETUP_TOKEN` and `PP_ENCRYPTION_KEY` set in the deployment platform,
the installer can enter the remote database connection string and setup
token from the browser. Setup encrypts
connections entered through the wizard before saving them in the data directory.
Connections configured through the server environment stay there.
Existing SQLite installations
continue to use their database file. To back up or restore a network database,
use its database backup tools and keep a separate backup of the data directory.

Configure the required `PP_S3_*` variables to enable S3-compatible media
storage in step two. Local media uses the data directory.

**Production requirement:** When `PP_ENV=production`, both `PP_APP_SECRET` and `PP_ENCRYPTION_KEY` must be set to at least 32 characters, or the server refuses to start.

## Invitation email

Owners can invite teammates from **Settings → Users**. The panel offers a
single-use link to share directly. To also send invitations by email, set
`PP_PUBLIC_URL` to the HTTPS URL of your admin panel and configure your SMTP
relay in the server environment or the Compose `.env` file.

| Variable | Value |
| --- | --- |
| `PP_SMTP_ADDR` | SMTP host and port, such as `smtp.example.com:587` |
| `PP_SMTP_FROM` | Verified sender address such as `invite@example.com` |
| `PP_SMTP_USERNAME`, `PP_SMTP_PASSWORD` | Credentials for relays using SMTP AUTH PLAIN. Set both together |
| `PP_SMTP_TLS` | Optional. Defaults to `implicit` on port 465 and `starttls` on other ports |

Restart PocketPress after changing these settings. SMTP submission requires a
verified TLS connection. If the relay is unavailable, use the copyable link
shown when issuing the invitation. Reissuing an invitation replaces the old link.

## Form CAPTCHA

Forms can use Cloudflare Turnstile or hCaptcha. Add both keys for each provider
you want to offer to the server environment or the Compose `.env` file.

| Provider | Public widget key | Server secret |
| --- | --- | --- |
| Cloudflare Turnstile | `PP_TURNSTILE_SITE_KEY` | `PP_TURNSTILE_SECRET_KEY` |
| hCaptcha | `PP_HCAPTCHA_SITE_KEY` | `PP_HCAPTCHA_SECRET_KEY` |

Apply the environment change with `docker compose up -d` or restart the native
server. Under **Forms**, choose the verification provider for a form and publish
it. Other forms can continue to accept submissions with CAPTCHA turned off.

Register the widget hostnames with the provider. For a hosted form, set
`PP_PUBLIC_URL` to your CMS URL. For a headless frontend, configure its origin
under **Settings → API & Preview** or in `PP_CORS_ORIGINS`. A custom Turnstile
widget must use the action `form_submit`. PocketPress sends tokens to the
provider from the server. If the keys are removed or verification is unavailable,
protected forms stop accepting responses until verification works again.

## CLI

```bash
pocketpress serve              # Start the HTTP server
pocketpress mcp                # Start the Agent API bridge over stdio
pocketpress version            # Print version and exit
pocketpress migrate up         # Apply pending migrations
pocketpress migrate down       # Rollback the latest migration
pocketpress backup create      # Create a backup (database + local files)
pocketpress backup list        # List available backups
pocketpress backup restore     # Restore from a backup file
pocketpress user create        # Create or update a user (interactive)
pocketpress user reset-password # Reset a user's password (interactive)
```

## Content API

The public content API is at `/api/v1`. See `api/openapi.yaml` for the complete specification.

Use the [JavaScript and TypeScript SDK](sdk/README.md) to read posts and pages, search,
and browse categories and tags from your frontend.

**Base example:**

```bash
curl https://cms.example.com/api/v1/posts
```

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

For responsive cover images, add `?width=800&format=webp` to the file URL.
See the [image variant guide](docs/integration.md#image-variants) for
dimensions, formats and caching.

## Markdown import

Go to **Posts → Import Markdown** and choose a UTF-8 `.md` or `.markdown` file
(maximum 1 MiB). Review the converted content and metadata, then choose
**Create draft** to open it in the normal editor. Frontmatter can supply
`title`, `slug`, `excerpt`, `categories` and `tags`.

Imports always create new drafts. Slug conflicts require correction; existing
posts are never overwritten. Missing categories/tags are created atomically with
the post after confirmation. Local image files must be uploaded separately.

See the [import guide](docs/markdown-import.md) and
[sample Markdown file](docs/examples/import-post.md).

## Ghost and WordPress import

Open **Posts → Import Ghost or WordPress** and upload a Ghost content JSON or
WordPress WXR XML export. Review the titles, slugs, content and taxonomy, choose
the posts to bring over, and create drafts. Each confirmation imports up to
100 posts in one transaction. You can correct conflicting slugs or leave those
posts out of the selection. Source image links are retained.

See the [blog export import guide](docs/blog-export-import.md).

## Feeds and sitemap

In **Settings → API & Preview**, set **Post URL template** to your website's actual
post address, for example `https://yourproduct.com/blog/{slug}`. Set **Page URL
template** to include pages in the sitemap, for example
`https://yourproduct.com/{slug}`. If both templates are set, they must share an
origin. The feeds require the post template, and the sitemap requires at least
one template. The public API must be enabled.

| Endpoint | Output |
|---|---|
| `/api/v1/feed.xml` | RSS 2.0, latest 20 posts |
| `/api/v1/atom.xml` | Atom, latest 20 posts |
| `/api/v1/sitemap.xml` | Published post and page URLs for configured templates, with last modification dates |

Feeds accept `?limit=50` (maximum 100) and contain summaries and author names.
Drafts, scheduled, archived, undated and future-dated posts are excluded.
All three support `HEAD`, ETags and `If-None-Match`, with a 60-second cache.

The sitemap deduplicates canonical URLs and excludes canonicals outside the
configured origin. It supports up to 50,000 published entries and 50 MiB.
Exceeding either limit returns `422`.
Serve it through your frontend's `/sitemap.xml` when PocketPress is on a
separate domain. See [the integration guide](docs/integration.md#feeds-and-sitemap).

## Webhooks

PocketPress can send webhooks when posts or pages are published, updated,
unpublished, or deleted.

In **Settings → Webhooks**, select categories or tags to send a webhook only
for relevant posts. Each group accepts any of its selected terms. When both
groups have selections, the post needs a match in each. [Webhook integration](docs/integration.md#filtering-webhooks)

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
- `page.published`, `page.updated`, `page.unpublished`, `page.deleted` — The matching event for a standalone page, with the entry under `data.page`

**Retry schedule:**

Failed deliveries retry on this schedule:

1. Immediate
2. 1 minute
3. 5 minutes
4. 30 minutes
5. 2 hours

After five failed attempts, the delivery is marked failed. Manual retry is available in the admin UI.

Use the final receiver URL: redirects are not followed, and a `3xx` response
counts as a failed attempt. URLs containing credentials are rejected. In
production, URLs are revalidated before delivery, HTTPS is required, and
private-network destinations are blocked at connection time. Production
webhook delivery connects directly and does not use environment proxy settings.

## Custom fields and agents

### Editing a published entry

Open a published post or page, make your changes and save a working draft.
Visitors continue to see the published version while you edit. Preview the
saved draft or submit it for review. Open **Review queue** in the dashboard to
read a submission, request changes or approve it for publication. You can
also publish a saved working draft from the editor or schedule the update.

The editor checks image descriptions, SEO metadata and required custom fields
before publication. When you publish a slug change, your frontend can look up
the old slug and return a permanent redirect. See the [frontend integration guide](docs/integration.md).

### Configuring fields and agent access

Open **Settings → Custom fields** as the owner to define reusable field groups
for posts or pages. Editors manage values alongside the entry, and your frontend
reads them through the public API or SDK. See the [custom fields integration](docs/integration.md#custom-fields).

Use **Settings → Agents** to issue a revocable credential. Default keys can
read content and media, edit drafts, and create previews. Enable **Publish and
schedule** to grant publishing, scheduling, and edits outside drafts. See the
[Agent API and MCP setup guide](docs/agent-api.md).

## Backups

Open **Settings → Backups** as an owner to create and download a ZIP backup
from the browser. The list includes automatic archives from the data volume.
Store downloaded archives in a protected location outside the CMS server.
For PostgreSQL and MySQL, use your database provider’s backup tools.

```bash
pocketpress backup create
```

Creates a `.zip` snapshot containing:

- The SQLite database
- All local uploaded files
- A manifest with PocketPress version and timestamp

**Important:** Stop the server before restoring a backup:

```bash
pocketpress backup restore ~/pocketpress-backup-20261120-120000.zip
```

S3-hosted files are not copied into backups, but the manifest records that they are external.

For Compose, create the archive inside the data volume and copy it off
the host.

```bash
docker compose exec pocketpress pocketpress backup create --out=/app/data/pocketpress-backup.zip
docker compose cp pocketpress:/app/data/pocketpress-backup.zip ./pocketpress-backup.zip
```

On the restore target, configure the original keys and stop PocketPress.
The following example restores to an empty data volume. If the volume
already contains a database, `backup restore` requires explicit `--force`
and moves the old data aside.

```bash
docker compose stop pocketpress
docker compose run --rm --no-deps -T --entrypoint sh pocketpress -c \
  'cat > /app/data/restore.zip && pocketpress backup restore /app/data/restore.zip' \
  < ./pocketpress-backup.zip
docker compose up -d --wait
```

## Development

**Requirements:**

- Go 1.26 or later
- Node.js 22 or later (for the admin SPA build)

**Commands:**

```bash
make dev       # Run backend and admin dev servers together
make test      # Run Go and admin tests
make lint      # Check gofmt, go vet, and admin lint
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

The E2E suite also requires the `sqlite3` CLI for revision checks. Once its
dependencies and Chromium are installed, run it from the repository root with
`make test-e2e`. CI runs this suite against a fresh instance on every push and
pull request, retaining Playwright traces on failure.

The production smoke test uses a fresh Compose project and volume to verify
startup, TLS login, persistence and backup/restore.
Run it with `python3 e2e/production-smoke.py --compose`.

## License

MIT. See LICENSE for details.
