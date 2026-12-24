-- Params: id_playlist
-- Returns: id name size checked
-- ResultMode: many
-- ResultType: CheckedFile
SELECT f.id, f.name, f.size, pf.id_file IS NOT NULL AS checked
FROM files AS f
LEFT JOIN playlist_files AS pf ON pf.id_file = f.id AND pf.id_playlist = ?
ORDER BY f.name DESC
