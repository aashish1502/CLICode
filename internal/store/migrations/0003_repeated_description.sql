-- The built-in copy of problem 110 had its description pasted in dozens of
-- times. The file is fixed, but it is only read into an empty catalog, so an
-- existing one has to be fixed here. Any other text is left alone.
UPDATE problems
SET description = substr(description, 1, instr(description, char(10) || ' Given a binary tree') - 1)
WHERE id = 110
  AND instr(description, char(10) || ' Given a binary tree') > 0;
