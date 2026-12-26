-- A first or last name needs at least one letter. Same rule as person.ValidName.
CREATE OR REPLACE FUNCTION is_valid_name(name text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT
RETURN name COLLATE "C" ~ '^[A-Za-z\u00C0-\u00D6\u00D8-\u00F6\u00F8-\u017F ''.-]{1,50}$'
   AND name COLLATE "C" ~ '[A-Za-z\u00C0-\u00D6\u00D8-\u00F6\u00F8-\u017F]';

-- Replacing the function does not check rows already stored. Adding the
-- constraints again does.
ALTER TABLE people
    DROP CONSTRAINT people_first_name_valid,
    DROP CONSTRAINT people_last_name_valid,
    ADD CONSTRAINT people_first_name_valid CHECK (is_valid_name(first_name)),
    ADD CONSTRAINT people_last_name_valid CHECK (is_valid_name(last_name));
