-- Params: uuid
-- Returns: animal_length Animal test_field
-- ResultMode: one
-- ResultType: AnimalLength
SELECT CHAR_LENGTH(`Animal`) AS animal_length, `Animal`, `test_field`
FROM `alpha`
WHERE `Uuid` = ?
