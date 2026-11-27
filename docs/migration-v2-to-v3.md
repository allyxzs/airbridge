# Migrating AirBridge v2.0.0 to v3.0.0

## What happens to existing data

Nothing is deleted. The v3 migration runner applies versioned SQL inside transactions and records them in `schema_migrations`. The v2 schema is recreated if missing (001) and v3 columns/tables are added (002) with `ALTER TABLE ... ADD COLUMN` defaults, so a v2 database upgrades in place:

- users gain a `disabled` flag; sessions gain `created_at`
- nodes gain `pubkey` (peer Ed25519 key) and `secret` is no longer used for new registrations
- blobs gain `protected` (essential-content flag)
- library_items gain `visibility` (public/community/private), `owner_id`, `status`
- new tables: `messages`, `favorites`, `sync_history`, `peer_catalog`, `announcements`, `service_directory`, `service_queues`, `queue_tickets`, `bandwidth_events`

## Steps

1. Back up the data directory first: `scripts/backup.sh <data-dir> <out-dir>`.
2. Deploy the v3 binary/container pointing at the same `AIRBRIDGE_DATA_DIR`.
3. Start the node; migrations apply automatically and are logged with their version.
4. Verify `/readyz` returns `ready` and the dashboard loads history correctly.

Rollback: stop the node, restore the backup made in step 1. v2 binaries ignore the v3-only columns.

## After upgrading

- Register each peer's **public key** (from `GET /healthz` on that node) — v3 hello exchanges verify signatures and reject peers whose key does not match the registered one.
- Re-add peer connections on both sides; v2 shared-secret tokens are not used by the v3 peer protocol.
