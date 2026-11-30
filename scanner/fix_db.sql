ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45);
ALTER TABLE assets ALTER COLUMN ip SET NOT NULL;

ALTER TABLE assets ALTER COLUMN country TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_icon TYPE varchar(50);
ALTER TABLE assets ALTER COLUMN province TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_en TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_code TYPE varchar(10);

SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position;

SELECT COUNT(*) as total_records FROM assets;
SELECT ip, domain, country, country_code FROM assets LIMIT 5;
