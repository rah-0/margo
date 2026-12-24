-- Params: id
-- Returns: id name email
-- ResultMode: one
-- MapAs: users
SELECT id, name, email
FROM users
WHERE id = ?
