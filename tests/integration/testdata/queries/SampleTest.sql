-- Generation-only fixture: a CTE with a placeholder, joins, and aggregates.
-- Params: name
-- Returns: total_big_number reached_row_limit exceeded_number_limit
-- ResultMode: one
WITH selected_beta AS (
    SELECT b.`uuid`, b.`name`
    FROM `beta` b
             JOIN `alpha` a ON a.`Animal` = b.`name`
    WHERE b.`name` = ?
    ORDER BY a.`BigNumber` DESC
    LIMIT 1
)
SELECT
    COALESCE(SUM(a.`BigNumber`), 0) AS total_big_number,
    (COUNT(a.`Uuid`) >= 10) AS reached_row_limit,
    (COALESCE(SUM(a.`BigNumber`), 0) >= 1000) AS exceeded_number_limit
FROM selected_beta sb
         LEFT JOIN `alpha` a ON a.`Animal` = sb.`name`
GROUP BY sb.`uuid`
