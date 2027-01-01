-- Lets a new version of the app replace the problems that come with it. Until
-- now they were only read into an empty catalog.

-- Which built-in problems this database has: one row, or none.
CREATE TABLE built_in (
    fingerprint TEXT NOT NULL
) STRICT;

-- 0 means built in. There has been no server yet, so every problem is.
UPDATE problems SET fetched_at = 0;

-- Made-up submissions that came with problem 110.
DELETE FROM submissions
WHERE problem_id = 110 AND id IN ('sub-001', 'sub-002', 'sub-003');
