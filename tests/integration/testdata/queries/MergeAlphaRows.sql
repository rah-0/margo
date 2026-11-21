-- ResultMode: exec
-- MapAs: alpha
-- Rows: Uuid Animal BigNumber test_field
INSERT INTO `alpha` (`Uuid`, `Animal`, `BigNumber`, `test_field`)
VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''))
ON DUPLICATE KEY UPDATE `Animal` = VALUES(`Animal`), `BigNumber` = COALESCE(VALUES(`BigNumber`), `BigNumber`), `test_field` = VALUES(`test_field`)
