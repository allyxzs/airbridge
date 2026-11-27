-- AirBridge v3 migration 002: v3 additions. Runs once (recorded in schema_migrations)
-- inside a transaction; ALTER statements are safe because the runner guarantees
-- single application and rollback on failure.
ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN created_at TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN secret TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN pubkey TEXT NOT NULL DEFAULT '';
ALTER TABLE blobs ADD COLUMN protected INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_items ADD COLUMN visibility TEXT NOT NULL DEFAULT 'community';
ALTER TABLE library_items ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';
ALTER TABLE library_items ADD COLUMN status TEXT NOT NULL DEFAULT 'published';

CREATE TABLE IF NOT EXISTS favorites (user_id TEXT NOT NULL, item_id TEXT NOT NULL REFERENCES library_items(id), created_at TEXT NOT NULL, PRIMARY KEY (user_id, item_id));
CREATE TABLE IF NOT EXISTS sync_history (id INTEGER PRIMARY KEY AUTOINCREMENT, op_id TEXT NOT NULL, sha256 TEXT NOT NULL DEFAULT '', state TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS peer_catalog (peer_id TEXT NOT NULL, sha256 TEXT NOT NULL, size INTEGER NOT NULL, seen_at TEXT NOT NULL, PRIMARY KEY (peer_id, sha256));
CREATE TABLE IF NOT EXISTS announcements (id TEXT PRIMARY KEY, title TEXT NOT NULL, body TEXT NOT NULL, priority INTEGER NOT NULL DEFAULT 0, category TEXT NOT NULL DEFAULT 'general', created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS messages (id TEXT PRIMARY KEY, channel TEXT NOT NULL, author TEXT NOT NULL, body TEXT NOT NULL, hidden INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_messages_channel ON messages(channel, created_at);
CREATE TABLE IF NOT EXISTS service_directory (id TEXT PRIMARY KEY, name TEXT NOT NULL, address TEXT NOT NULL DEFAULT '', category TEXT NOT NULL DEFAULT '', node_id TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'available', details TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS service_queues (id TEXT PRIMARY KEY, name TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS queue_tickets (id TEXT PRIMARY KEY, queue_id TEXT NOT NULL REFERENCES service_queues(id), number INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'waiting', issued_to TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, called_at TEXT, done_at TEXT);
CREATE TABLE IF NOT EXISTS bandwidth_events (id INTEGER PRIMARY KEY AUTOINCREMENT, direction TEXT NOT NULL, user_id TEXT NOT NULL DEFAULT '', node_id TEXT NOT NULL DEFAULT '', bytes INTEGER NOT NULL, created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_tickets_queue ON queue_tickets(queue_id, status);
CREATE INDEX IF NOT EXISTS idx_bandwidth_time ON bandwidth_events(created_at);
CREATE INDEX IF NOT EXISTS idx_audit_time ON audit_events(created_at);
