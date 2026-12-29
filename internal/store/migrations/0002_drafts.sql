-- 0002_drafts.sql -- work in progress, stored automatically.
--
-- These are LOCAL tables like solutions: no content refresh writes to them, and
-- they have no foreign key to problems, so losing a problem upstream cannot take
-- the user's work with it.
--
-- drafts is separate from solutions on purpose. A solution is something the user
-- chose to save. A draft is whatever was in the editor, and must never replace
-- one or be mistaken for one when solutions are synced.

-- One row per launch, deleted by a normal exit. A row whose process is gone
-- therefore belongs to a run that ended unexpectedly.
CREATE TABLE runs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    pid        INTEGER NOT NULL,
    started_at INTEGER NOT NULL
) STRICT;

CREATE TABLE drafts (
    problem_id INTEGER NOT NULL,
    language   TEXT    NOT NULL,
    code       TEXT    NOT NULL,
    updated_at INTEGER NOT NULL,
    run_id     INTEGER NOT NULL, -- the run that wrote it
    PRIMARY KEY (problem_id, language)
) STRICT;

-- Test cases the user has changed. The originals stay in test_cases.
CREATE TABLE draft_tests (
    problem_id      INTEGER NOT NULL,
    ord             INTEGER NOT NULL,
    input           TEXT    NOT NULL,
    expected_output TEXT    NOT NULL,
    updated_at      INTEGER NOT NULL,
    run_id          INTEGER NOT NULL,
    PRIMARY KEY (problem_id, ord)
) STRICT;
