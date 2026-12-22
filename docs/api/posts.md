# Posts Module - `/api/posts`

Post CRUD, image uploads, feeds, comments, views, and likes. Sub-resources use `:id` as the post UUID.

## Data Type: `PostResponse`

| Field | Type | Description |
|-------|------|-------------|
| `id` | string (UUID) | |
| `title` | string | null | |
| `photo_url` | string | null | |
| `body` | string | null | Feed lists truncate this to about 250 runes + `" ..."` |
| `slug` | string | null | |
| `view_count` | number | |
| `like_count` | number | |
| `bookmark_count` | number | |
| `published` | boolean | null | |
| `published_at` | string | null | |
| `user` | `UserBrief` | null | Author (see below) |
| `tags` | `TagResponse[]` | `{ id, name }` |
| `created_at` | string | null | |
| `updated_at` | string | null | |
| `deleted_at` | string | null | Soft delete timestamp |

### `TagResponse`

`{ "id": number, "name": string }`

### `UserBrief` (nested author on posts, comments, and likes)

| Field | Type |
|-------|------|
| `id` | string (UUID) |
| `username` | string | null |
| `image` | string | null |

---

## CRUD & Listing

| Method | Path | Auth |
|--------|------|------|
| POST | `` | Bearer |
| GET | `` | No |
| GET | `/random` | No |
| GET | `/trending` | No |
| GET | `/me` | Bearer |
| GET | `/me/:id` | Bearer |
| PUT | `/me/:id` | Bearer |
| DELETE | `/me/:id` | Bearer |
| GET | `/me/analytics` | Bearer |
| GET | `/me/analytics/likes-by-month` | Bearer |
| GET | `/feed/for-you` | Bearer |
| POST | `/image` | Bearer |
| GET | `/sitemap` | No |
| GET | `/username/:username` | No |
| GET | `/u/:username/:slug` | No |
| GET | `/tag/:tag` | No |
| GET | `/:id` | Bearer + **super admin** |
| PUT | `/:id` | Bearer + **super admin** |
| DELETE | `/:id` | Bearer + **super admin** |

### POST `/api/posts`

**Body (`CreatePostRequest`)**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `title` | string | Yes | min 7 |
| `slug` | string | Yes | min 7 |
| `body` | string | Yes | min 10 |
| `photo_url` | string | No | |
| `published` | boolean | No | default false |
| `tags` | string[] | No | Tag names; each is trimmed, blank names are dropped and duplicates removed (first occurrence wins, case-sensitive) |

**Success - 201** - `data`: `{ "id": "uuid" }`.

### GET `/api/posts`

**Query**

| Param | Description |
|-------|-------------|
| `search` | Search text |
| `sort_by` | `id`, `title`, `created_at`, `updated_at`, `view_count`, `like_count`, `bookmark_count` |
| `sort_order` | `asc` / `desc` (default `desc`) |
| `start_date`, `end_date` | Created-at bounds (inclusive): `YYYY-MM-DD` (UTC midnight; month/day may be unpadded), RFC 3339 (separator `T`, `t` or a space), or zone-less `YYYY-MM-DDTHH:MM:SS` / `YYYY-MM-DD HH:MM:SS` (UTC) |
| `created_by` | Author UUID (trimmed) |
| `published` | `true` / `false` |
| `tags` | Comma-separated list |
| `limit`, `offset` | Pagination (default limit 10) |

**Success - 200** - `data`: `PostResponse[]`, `meta`: pagination.

**Errors**

| Status | Message |
|--------|---------|
| 400 | `Invalid start_date format, expected YYYY-MM-DD or an RFC 3339 timestamp` (same for `end_date`) |
| 400 | `Invalid created_by value, expected UUID` |

### GET `/api/posts/random`

**Query:** `limit` (default 9, max 20).

### GET `/api/posts/trending`

**Query:** `limit` (default 10, max 100).

Ranked by `like_count * 2 + bookmark_count * 2 + view_count` (a missing counter counts as 0), newest first on ties.

### GET `/api/posts/username/:username` and `/api/posts/tag/:tag`

Paginated published posts for a user or tag name.

**Query:** `limit`, `offset` (default limit 10, max 100).

`/tag/:tag` also accepts `sort_by` (alias `orderBy`; same columns as `GET /api/posts`, default `created_at`) and `sort_order` (alias `orderDirection`; `asc` / `desc`, default `desc`). Unknown values fall back to the defaults instead of erroring.

### GET `/api/posts/me` and `/feed/for-you`

**Query:** `limit`, `offset`. **Auth required.**

`/me` also accepts `search`, `published` and `hidden` (`true` = only posts hidden by a moderator, `false` = without them; anything else includes both).

### GET / PUT / DELETE `/api/posts/me/:id`

Read, update, or delete a post owned by the logged-in user. **Auth required.**

**PUT success - 200** - `data`: full `PostResponse`.

**Common errors**

| HTTP | Condition |
|------|-----------|
| 400 | Invalid post ID |
| 403 | Not the author |
| 404 | Post not found |

### GET `/api/posts/me/analytics`

Aggregated chart data for posts owned by the logged-in user. **Auth required.**

**Query (optional)**

| Param | Default | Description |
|-------|---------|-------------|
| `start_date` | 30 days ago | Format `YYYY-MM-DD` |
| `end_date` | Today | Format `YYYY-MM-DD` |

**Success - 200** - `data`:

```json
{
  "summary": {
    "total_posts": 12,
    "published_posts": 10,
    "total_views": 1500,
    "total_likes": 230
  },
  "view_trend": [
    { "date": "2026-04-24", "views": 10, "cumulative_views": 100 }
  ],
  "top_posts": [
    {
      "id": "uuid",
      "title": "Post title",
      "slug": "post-title",
      "view_count": 500,
      "like_count": 80
    }
  ]
}
```

- `view_trend`: daily series for line/area charts (one point per day in the range, including days with zero views).
- `top_posts`: up to 5 posts with the highest `view_count` (bar chart / ranking).

### GET `/api/posts/me/analytics/likes-by-month`

Likes **received** by posts owned by the logged-in user, aggregated monthly. **Auth required.**

**Query (optional)**

| Param | Default | Description |
|-------|---------|-------------|
| `months` | 12 | 1-24; last N calendar months, including the current month |

**Success - 200** - `data`:

```json
{
  "months": 12,
  "series": [
    { "month": "2025-06", "likes": 0 },
    { "month": "2025-07", "likes": 14 },
    { "month": "2026-05", "likes": 23 }
  ],
  "total": 230
}
```

- `series`: one point per month (`YYYY-MM`), zero-filled for months without likes.
- `total`: total likes within the `months` range.

### POST `/api/posts/image`

**Content-Type:** `multipart/form-data`

| Field | Required | Limit |
|-------|----------|-------|
| `image` | Yes (file) | Max **1 MiB** / 1,048,576 bytes |

**Success - 200** - `data`: `null` (upload succeeds with a success message only).

**Error:** 400 when the file is empty, exceeds 1 MiB, or storage is unavailable.

### GET `/api/posts/sitemap`

**Success - 200** - `data`: `SitemapPost[]`:

```json
{ "username": "...", "slug": "...", "created_at": "...", "updated_at": "..." }
```

### GET `/api/posts/u/:username/:slug`

Full detail for one post (body is not truncated).

### GET `/api/posts/:id`

Full detail for one post. **Super admin auth required.**

### PUT `/api/posts/:id`

Update a post by ID. **Super admin auth required.**

**Body (`UpdatePostRequest`)** - all fields are optional; `published` is a boolean pointer. `tags` omitted keeps the current tags; when present it replaces them (`[]` clears), after the same trim / drop-blank / de-duplicate normalization as create. The owner route `PUT /api/posts/me/:id` behaves the same.

**Common errors**

| HTTP | Condition |
|------|-----------|
| 404 | Post not found |

### DELETE `/api/posts/:id`

Delete a post by ID. **Super admin auth required.**

**Success - 200** - `data`: `null`.

---

## Comments - `/api/posts/:id/comments`

| Method | Path | Auth |
|--------|------|------|
| GET | `/:id/comments` | No |
| POST | `/:id/comments` | Bearer |
| PUT | `/:id/comments/:comment_id` | Bearer |
| DELETE | `/:id/comments/:comment_id` | Bearer |
| PATCH | `/:id/comments/:comment_id/status` | Bearer (post owner or super admin) |
| POST | `/:id/comments/:comment_id/reports` | Bearer (10 / hour) |
| GET | `/:id/comments/:comment_id/reports` | Bearer (post owner or super admin) |
| PATCH | `/:id/comments/:comment_id/reports` | Bearer (post owner or super admin) |
| GET | `/me/comments` | Bearer |
| GET | `/me/comments/counts` | Bearer |

### `CommentResponse`

| Field | Type |
|-------|------|
| `id` | string (UUID) |
| `post_id` | string |
| `parent_comment_id` | string | null | Read-only in responses; not accepted on create |
| `text` | string |
| `user` | `UserBrief` | null |
| `created_at` | string | null |
| `updated_at` | string | null |

### POST / PUT body

POST and PUT accept the same body:

| Field | Required | Validation |
|-------|----------|------------|
| `text` | Yes | 1-1000 characters |

**Success - 201 (POST) / 200 (PUT)** - `data`: `CommentResponse`.

### PUT / DELETE `/api/posts/:id/comments/:comment_id`

Both `:id` and `:comment_id` must be UUIDs (400 `Invalid post ID` / `Invalid comment ID`). The comment must belong to post `:id`; otherwise 404 `Comment not found` (checked before ownership). Editing is owner-only (403); deleting is for the author, the post's owner or a super admin.

### Comment moderation

A comment is `visible`, `hidden` or `spam`; public listings return only `visible` comments.

- **PATCH `.../status`** - body `{ "status": "visible" | "hidden" | "spam" }`. `data`: `ManagedComment`. Hiding, marking as spam or deleting also settles the comment's pending reports as `reviewed`.
- **POST `.../reports`** - body as in [Report request](#report-request). Always **201** `"Report submitted"`, also for a repeat report. **400** for your own comment, **404** for a comment that is not visible.
- **GET `.../reports`** - `data`: `{ id, comment_id, reason, details, status, created_at, reviewed_at }[]`. The reporter is never disclosed.
- **PATCH `.../reports`** - body `{ "status": "reviewed" | "dismissed" }` settles every pending report. `data`: `{ comment_id, status, resolved }`. **409** when none is pending.

### GET `/api/posts/me/comments`

Comments on the caller's posts, in every status, newest first.

**Query:** `post_id` (UUID), `status` (`all`, `visible`, `hidden`, `spam`, `reported`), `search` (max 200 characters), `limit` (default 20), `offset`. Invalid values return **422**.

**Success - 200** - `data`: `ManagedComment[]`, `meta`: pagination. `ManagedComment` is `CommentResponse` plus `status`, `moderated_at`, `post` (`id`, `title`, `slug`) and `reports` (`{ "pending": number, "reasons": string[] }`).

### GET `/api/posts/me/comments/counts`

Takes the same `post_id` and `search`. `data`: `{ all, visible, hidden, spam, reported }`; `reported` overlaps the statuses.

---

## Views - `/api/posts/:id/view*`

| Method | Path | Auth |
|--------|------|------|
| POST | `/:id/view` | Optional (60 / minute) |
| GET | `/:id/views` | Bearer |
| GET | `/:id/view-stats` | No |
| GET | `/:id/viewed` | Bearer |

### POST `/api/posts/:id/view`

Record a view, logged in or anonymous; a missing or invalid token counts as anonymous. A user counts once per post, an anonymous visitor (IP + User-Agent) once per post per 24 hours. Repeat views and automated clients (crawlers, CLI tools, no User-Agent) get 200 but are not stored. `:id` must be a UUID (400 `Invalid post ID`); a missing or hidden post returns 404.

### GET `/api/posts/:id/view-stats`

`:id` must be a UUID (400 `Invalid post ID`); a missing or hidden post returns 404.

**Success - 200** - `data`:

```json
{
  "post_id": "uuid",
  "total_views": 0,
  "unique_views": 0,
  "anonymous_views": 0,
  "authenticated_views": 0
}
```

### GET `/api/posts/:id/viewed`

`:id` must be a UUID (400 `Invalid post ID`); a missing or hidden post returns 404.

**Success - 200** - `data`: `{ "has_viewed": true }`.

### GET `/api/posts/:id/views`

`:id` must be a UUID (400 `Invalid post ID`). Only the post's author or a super admin may list views (403 otherwise).

List views (internal model: `id`, `post_id`, `user_id`, `ip_address`, `user_agent`, timestamps) + pagination `meta`.

---

## Likes - `/api/posts/:id/like*`

| Method | Path | Auth |
|--------|------|------|
| POST | `/:id/like` | Bearer |
| DELETE | `/:id/like` | Bearer |
| GET | `/:id/likes` | No |
| GET | `/:id/like-stats` | No |
| GET | `/:id/liked` | Bearer |

### POST / DELETE like

**Error 400** when already liked / not yet liked.

### GET `/api/posts/:id/likes`

**Success - 200** - `data`:

```json
{
  "likes": [ /* PostLikeResponse */ ],
  "total": 0,
  "limit": 10,
  "offset": 0
}
```

`PostLikeResponse`: `id`, `post_id`, `user_id`, `user`, `created_at`.

### GET `/api/posts/:id/like-stats`

`data`: `{ "post_id", "total_likes" }`.

### GET `/api/posts/:id/liked`

`data`: `{ "has_liked", "post_id", "user_id" }`.

## Moderation

Post reporting and admin moderation. Reports are user-facing; moderation actions require a super admin.

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| POST | `/api/posts/:id/reports` | User | Report a post (rate limited: 10 / hour / user) |
| GET | `/api/posts/:id/reports` | Admin | List reports for a post |
| POST | `/api/posts/:id/moderation` | Admin | Hide / unhide / dismiss a report |
| GET | `/api/posts/:id/moderation` | Admin | Moderation action history for a post |
| GET | `/api/posts/reports` | Admin | Reported posts (grouped, with counts) |
| GET | `/api/posts/reports/stats` | Admin | Moderation queue totals |

### Report request

`reason` (required): `spam` | `harassment` | `hate` | `nsfw` | `misinformation` | `other`. `details` optional (≤1000 chars).

### Moderation request

`action` (required): `hide` | `unhide` | `dismiss`. `note` optional (≤1000 chars). Hiding sets `hidden_at` on the post; hidden posts are excluded from public listings.

### Reported post (`GET /api/posts/reports` item)

`post_id`, `post_title`, `post_slug`, `author_username`, `hidden_at`, `report_count`, `top_reason`, `last_reported_at`.

### Report stats (`GET /api/posts/reports/stats`)

`pending`, `resolved`, `dismissed` (distinct posts), `hidden_posts`, `avg_response_hours` (mean over actions in the last 30 days; `null` without any).

### Moderation action

`id`, `post_id`, `action`, `note`, `created_at`, `admin` (`UserBrief`).
