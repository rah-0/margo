-- ResultMode: exec
-- MapAs: users
-- Rows: id name email
INSERT INTO users (id, name, email)
VALUES (?, ?, ?)
ON DUPLICATE KEY UPDATE name = VALUES(name), email = VALUES(email)
