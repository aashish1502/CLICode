-- Problems can come from a server. It lists all of them, and the full text of
-- one is downloaded when it is opened.

-- Where the last check for changes ended: one row, or none before the first.
CREATE TABLE sync (
    epoch  TEXT    NOT NULL,
    cursor INTEGER NOT NULL
) STRICT;

-- What the server last said about a problem. No epoch means it never has, so
-- the problem is a built-in one.
ALTER TABLE problems ADD COLUMN epoch     TEXT    NOT NULL DEFAULT '';
ALTER TABLE problems ADD COLUMN version   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE problems ADD COLUMN withdrawn INTEGER NOT NULL DEFAULT 0;

-- Which text is stored here. It is up to date when it matches the above.
ALTER TABLE problems ADD COLUMN has_content     INTEGER NOT NULL DEFAULT 1;
ALTER TABLE problems ADD COLUMN content_epoch   TEXT    NOT NULL DEFAULT '';
ALTER TABLE problems ADD COLUMN content_version INTEGER NOT NULL DEFAULT 0;
