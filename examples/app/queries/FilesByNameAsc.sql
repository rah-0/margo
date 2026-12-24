-- Returns: id name size added_at
-- ResultMode: many
-- ResultType: Files
SELECT id, name, size, added_at
FROM files
ORDER BY name ASC
