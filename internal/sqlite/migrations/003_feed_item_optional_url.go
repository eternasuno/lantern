package migrations

import (
	"context"
	"database/sql"
)

const feedItemOptionalURLSchema = `
CREATE TABLE feed_item_next (
  id TEXT PRIMARY KEY,
  feed_id TEXT NOT NULL REFERENCES feed(id) ON DELETE CASCADE,
  guid TEXT,
  url TEXT,
  title TEXT NOT NULL,
  description TEXT,
  content TEXT,
  extracted_content TEXT,
  published_at INTEGER,
  read INTEGER NOT NULL DEFAULT 0,
  UNIQUE (feed_id, guid)
) STRICT;

INSERT INTO feed_item_next (id, feed_id, guid, url, title, description, content, extracted_content, published_at, read)
SELECT id, feed_id, guid, url, title, description, content, extracted_content, published_at, read FROM feed_item;

DROP TABLE feed_item;
ALTER TABLE feed_item_next RENAME TO feed_item;

CREATE INDEX feed_item_read_id ON feed_item (read, id);
CREATE INDEX feed_item_feed_read_id ON feed_item (feed_id, read, id);
CREATE INDEX feed_item_feed_ref ON feed_item (feed_id, id, url, guid);
`

func feedItemOptionalURLUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, feedItemOptionalURLSchema)

	return err
}
