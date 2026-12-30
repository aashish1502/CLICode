-- Where the user was in each buffer, so a problem reopens at the same place.
-- LOCAL, like solutions and drafts, but only a convenience: a position that no
-- longer fits the text is brought back inside it.
CREATE TABLE positions (
    problem_id INTEGER NOT NULL,
    language   TEXT    NOT NULL,
    line       INTEGER NOT NULL, -- counted from 0, as are the others
    col        INTEGER NOT NULL,
    scroll     INTEGER NOT NULL, -- the first line on screen
    PRIMARY KEY (problem_id, language)
) STRICT;
