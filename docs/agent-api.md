# Agent API and MCP

The Agent API lets an integration find content, prepare post and page drafts,
set metadata, attach media and share a preview for editorial review. An owner
issues a credential in **Settings → Agents**. PocketPress shows the bearer token
once. Save it in the client's secret store. Revoke the credential in the same
screen to stop subsequent requests. The editor's **Agent activity** shows who
created, edited, published or scheduled an entry through the Agent API.

| Permission | Default | Actions |
|---|---|---|
| `content:read` | Yes | Read posts, pages, custom field definitions and taxonomy, including unpublished entries |
| `draft:write` | Yes | Create and edit drafts |
| `media:read` | Yes | List images and resolve media IDs |
| `preview:read` | Yes | Create 15-minute preview links |
| `media:write` | Optional | Upload images |
| `content:publish` | Optional | Publish or schedule content. Together with `draft:write`, edit entries outside draft status |

## REST

Send `Authorization: Bearer <token>` with every request to `/api/agent/v1`.
An invalid, expired or revoked credential returns `401`. An action without its
required scope returns `403` with `insufficient_scope`. Agent API responses use
`Cache-Control: no-store`.

| Method | Path after `/api/agent/v1` | Purpose |
|---|---|---|
| `GET` | `/capabilities` | Credential name and effective scopes |
| `GET` | `/content?kind=page&status=draft&search=about` | Search and paginate by `page` and `per_page`. Use `kind=post` for posts |
| `GET` | `/content/{id}` | Read an entry |
| `GET` | `/custom-field-groups?kind=page` | Discover page-specific and shared definitions |
| `GET` | `/categories` or `/tags` | Look up taxonomy IDs for a post |
| `GET` | `/media` | List media and IDs |
| `POST` | `/media` | Upload an image as multipart `file` |
| `POST` | `/content` | Create a draft |
| `PATCH` | `/content/{id}` | Update body, metadata or custom fields |
| `POST` | `/content/{id}/preview` | Create a temporary preview |
| `POST` | `/content/{id}/publish` | Publish immediately |
| `POST` | `/content/{id}/schedule` | Publish later using `{ "scheduled_for": "2027-06-01T09:00:00Z" }` with a future timestamp |
| `GET` | `/content/{id}/working-draft` | Read the saved working copy of a published post or page |
| `PATCH` | `/content/{id}/working-draft` | Create a working copy or edit the saved copy with `draft:write` |
| `POST` | `/content/{id}/working-draft/preview` | Mint a preview of the working copy with `preview:read` |
| `POST` | `/content/{id}/working-draft/publish` or `/schedule` under the same working-draft path | Publish or schedule the saved changes with `content:publish` |
| `POST` | `/content/{id}/review/submit` | Submit the saved draft or working copy for human review with `draft:write` |
| `GET` | `/content/{id}/review` | Read the current submission and feedback with `content:read` |

```bash
curl https://cms.example.com/api/agent/v1/content \
  -H "Authorization: Bearer $PP_AGENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"kind":"page","title":"About","content_html":"<p>Review this team introduction.</p>","seo_title":"About the team"}'
```

Single-entry content responses use the `post` envelope for both kinds. Pages
carry `post.kind: "page"`. `cover_image` and `og_image` take existing media IDs.
Set these fields independently. On posts, an empty `og_image` causes public
responses and previews to use the cover image for social sharing. Set
`seo_noindex` to exclude a published entry from the sitemap and expose the
noindex setting to frontends. Custom values
go in `custom_fields` under their configured keys. The preview response provides
`preview_url` when a frontend template is configured, and always includes `preview_api_path`, which can be
resolved against the CMS origin. Only share preview links with reviewers who
should see the entry. See [frontend integration](integration.md) for page
rendering, preview URLs and custom field types.

For an already published entry, send edits to `/working-draft`. The live
entry keeps its current title, slug and content until the saved changes are
published. Send `If-None-Match: *` when creating the working copy. When
editing an existing copy, send its version in `If-Match` to avoid replacing
someone else's edits. A failed precondition returns `412`. Read the latest
copy before retrying. Saving further edits clears its scheduled release.

Submit the saved copy to `/review/submit`. A reviewer can request changes
or approve and publish from **Review queue** in the dashboard. After making
corrections, submit the updated draft again.

## MCP client setup

Install the PocketPress binary on the machine running your MCP client. Add a
local server entry using the client's stdio configuration. Use the full path
to the binary if `pocketpress` is outside the client's `PATH`.

```json
{
  "mcpServers": {
    "pocketpress": {
      "command": "pocketpress",
      "args": ["mcp"],
      "env": {
        "PP_AGENT_URL": "https://cms.example.com",
        "PP_AGENT_TOKEN": "<agent bearer token>"
      }
    }
  }
}
```

The local subprocess uses [MCP stdio](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports#stdio)
and connects to the CMS over HTTPS. HTTP is supported on loopback for local
testing. The tool list reflects the credential's scopes. A typical editorial
flow calls `list_content`, `list_custom_fields` and `list_media`, then
`create_draft`, `update_content` and `preview_content`. `upload_media` takes
a filename and base64 image up to 10 MiB, subject to the instance upload limit.
`publish_content` and `schedule_content` appear with `content:publish`.

For updates to a live entry, use `get_working_draft`, `save_working_draft`
and `preview_working_draft`. Use `submit_for_review` to hand the draft to an
editor and `get_review` to check for feedback. A credential with
`content:publish` can also call `publish_working_draft` or
`schedule_working_draft`.
