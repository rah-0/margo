-- Params: animal
-- Returns: animal_length Animal test_field
-- ResultMode: many
-- ResultType: AnimalLength
SELECT CHAR_LENGTH(`Animal`) AS animal_length, `Animal`, `test_field`
FROM `alpha`
WHERE `Animal` <> ?
ORDER BY `Animal` DESC
