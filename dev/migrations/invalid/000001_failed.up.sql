BEGIN;
CREATE TABLE partial_write (id integer);
SELECT 1 / 0;
COMMIT;
