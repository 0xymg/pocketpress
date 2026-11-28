# Import a Ghost or WordPress blog

Open **Posts → Import Ghost or WordPress** and choose an export file.

- For Ghost, use the content and settings JSON. If the export arrives as a ZIP, extract the JSON first.
- For WordPress, use a WXR XML file from **Tools → Export** or `wp export`.

PocketPress reads UTF-8 files up to 16 MiB and 2,000 posts. Review the content,
choose the posts to import, and correct any conflicting slugs in the post
preview. **Select ready posts** selects up to 100 posts per batch.
**Create drafts** saves the selection and gives you links to open the drafts
in the editor. Large selections can be imported over several batches.

A batch saves atomically. If another post takes a slug after review or a
write fails, the entire batch remains uncommitted. New drafts belong to the
signed-in user. PocketPress reuses existing taxonomy by normalized slug and
creates missing categories and tags as part of the same transaction.

WordPress imports titles, excerpts, post bodies, categories and tags.
Ghost imports titles, custom excerpts, post bodies and public tags. Ghost
HTML, common Lexical nodes and common legacy Mobiledoc sections are supported.
Ghost feature images become inline image references. WordPress pages,
attachments, custom post types and trashed items are skipped. Ghost pages and
internal tags are skipped. Source publication states, dates, authors,
comments, settings, and plugin data do not modify PocketPress's records.
Review custom cards, shortcodes, embeds and advanced formatting in the editor.

Image links still point to the source. Enter the original site URL during
review if the export contains relative links and does not specify a usable
base. Keep the source images available, or replace their links with assets
uploaded in PocketPress. Individual post bodies are limited to 2 MiB.

Both import routes require a session for an owner or editor.

| Route | Input and result |
| --- | --- |
| `POST /api/admin/v1/posts/import/export/preview?format=ghost` | Raw Ghost JSON file. Use `format=wordpress` for WXR XML. Optional `source_url`. Returns sanitized bodies, metadata and slug checks. |
| `POST /api/admin/v1/posts/import/export` | JSON `{posts: [...]}` with title, slug, excerpt, category/tag names, Lexical JSON and HTML per post. Returns links' underlying IDs, titles and slugs. |

Run the Go tests with `go test -race ./...` and the admin tests with
`npm test --prefix admin`. `make build` packages the import screen into the
binary. `make test-e2e` runs the WordPress selection and draft flow in Chromium.

The export formats are documented in the official guides.
[Ghost content exports](https://ghost.org/help/exports/) ·
[WordPress WXR exports](https://developer.wordpress.org/cli/commands/export/)
