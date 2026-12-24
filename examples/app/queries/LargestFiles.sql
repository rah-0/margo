-- Returns: id name
-- ResultMode: many
-- ResultType: Files
SELECT id, name
FROM files
ORDER BY size DESC
LIMIT 10
