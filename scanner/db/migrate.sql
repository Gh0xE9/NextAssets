ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45);
ALTER TABLE assets ALTER COLUMN ip SET NOT NULL;

SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position;
