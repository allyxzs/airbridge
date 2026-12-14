-- AirBridge v10 migration 003: blob ownership, setup guard, indexes.
-- Existing rows keep working: owner_id defaults to '' (legacy/unowned),
-- sessions are upgraded to hashed tokens lazily by the auth service.
ALTER TABLE blobs ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS setup_guard (id INTEGER PRIMARY KEY CHECK(id=1));
INSERT OR IGNORE INTO setup_guard(id) SELECT 1 WHERE EXISTS (SELECT 1 FROM users);

-- Repair any duplicate ticket numbers from the pre-v10 race before indexing.
UPDATE queue_tickets SET number = (
  SELECT COUNT(*) FROM queue_tickets t2
  WHERE t2.queue_id = queue_tickets.queue_id
    AND (t2.created_at < queue_tickets.created_at
         OR (t2.created_at = queue_tickets.created_at AND t2.rowid <= queue_tickets.rowid))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_tickets_number ON queue_tickets(queue_id, number);
CREATE INDEX IF NOT EXISTS idx_library_blob ON library_items(blob_sha256);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sync_history_op ON sync_history(op_id);
CREATE INDEX IF NOT EXISTS idx_peer_catalog_sha ON peer_catalog(sha256);
CREATE INDEX IF NOT EXISTS idx_favorites_item ON favorites(item_id);
