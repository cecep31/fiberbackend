# Database Migrations

Managed via [goose](https://github.com/pressly/goose). Env vars configured in `.env`.

## Running Migrations

`GOOSE_TABLE=custom.goose_migrations` stores version history in the `custom` schema. Create that schema once before the first run:

```bash
psql "$DATABASE_URL" -f scripts/bootstrap-goose-schema.sql
goose up
```

On Windows (PowerShell):

```powershell
.\scripts\migrate-up.ps1
```

```bash
# Apply all pending migrations
goose up

# Rollback one migration
goose down

# Check current status
goose status

# Create a new migration
goose create nama_migration sql
```

## Migration Order

| # | File | Description |
|---|------|-------------|
| 001 | `001_init_schema.sql` | Core tables: users, posts, tags, posts_to_tags, profiles, sessions, post_comments, files |
| 002 | `002_add_post_views_and_user_follows.sql` | post_views table, user_follows table, view/follow count triggers |
| 003 | `003_add_post_likes.sql` | post_likes table, like_count trigger |
| 004 | `004_add_bookmark_folders_and_post_bookmarks.sql` | bookmark_folders, post_bookmarks, bookmark_count trigger |
| 005 | `005_add_chat_conversations_and_messages.sql` | chat_conversations, chat_messages |

| 009 | `009_use_uuidv7_default.sql` | Switch UUID primary key defaults to `uuidv7()` |
| 010 | `010_drop_uuid_ossp.sql` | Drop unused `uuid-ossp` extension |
| 011 | `011_recompute_user_follow_counts.sql` | One-time backfill: recompute `followers_count`/`following_count` from `user_follows` (repair double-counted values) |
| 20261029120000 | `20261029120000_fix_follow_counts_on_soft_delete.sql` | Follow-count trigger also fires `AFTER UPDATE OF deleted_at` (soft unfollow decrements, restore increments; INSERT/DELETE only count live rows), then recomputes both counts from live `user_follows` rows |

## Notes

- All `CREATE TABLE` and `ADD COLUMN` statements use `IF NOT EXISTS` / `IF NOT EXISTS` for idempotency
- Foreign key constraints with `ON DELETE CASCADE` ensure data integrity
- Database triggers automatically maintain count fields (view_count, like_count, bookmark_count, followers_count, following_count)
- Soft deletes are supported via `deleted_at` timestamps
- UUID primary keys use `uuidv7()` by default (PostgreSQL 18+)
- `account_deletion_tokens` (20261109120000): one-time tokens emailed by `POST /api/auth/account/delete-request`; `POST /api/auth/account/delete-confirm` spends one and soft-deletes the user. Only the SHA-256 hash is stored (unique index), tokens live 30 minutes, and `MarkUsed` is a conditional `UPDATE ... WHERE used_at IS NULL` so a link cannot be used twice. Rows cascade with their user
- `post_comments.status` (20261203090000): `visible` (default) / `hidden` / `spam`, enforced by `post_comments_status_check`, plus `moderated_at` and `moderated_by` (`ON DELETE SET NULL`, so the audit trail survives the moderator's account). Public comment listings must filter `status = 'visible'`; the partial index `idx_post_comments_post_status_created` (`post_id, status, created_at DESC WHERE deleted_at IS NULL`) backs that query
- `comment_reports` (20261203120000): a user's report of a comment, modelled on `post_reports` (same `reason` values and `details` limit). `status` is `pending` / `reviewed` / `dismissed`; one report per (`comment_id`, `reporter_id`) via `uq_comment_reports_comment_reporter`. Reports cascade with their comment; `reporter_id` and `reviewed_by` are set to NULL when that user is deleted
- `corporate_actions` (20261201090000): the type check also allows `right_issue`
