-- The built-in problems are samples, and no longer name or link to another site.
-- Their files are only read into an empty catalog, so an existing one has to be
-- changed here.
UPDATE problems
SET platform = 'Sample', url = ''
WHERE id IN (1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 110)
  AND lower(platform) = 'leetcode';
