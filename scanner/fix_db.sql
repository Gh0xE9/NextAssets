-- 修复IP字段的inet_aton函数问题和地理位置字段类型问题
-- 请在PostgreSQL中执行以下命令：

-- 1. 修复IP字段类型
ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45);
ALTER TABLE assets ALTER COLUMN ip SET NOT NULL;

-- 2. 修复地理位置字段类型
ALTER TABLE assets ALTER COLUMN country TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_icon TYPE varchar(50);
ALTER TABLE assets ALTER COLUMN province TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_en TYPE varchar(255);
ALTER TABLE assets ALTER COLUMN country_code TYPE varchar(10);

-- 3. 检查表结构
SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position;

-- 4. 验证修复结果
SELECT COUNT(*) as total_records FROM assets;
SELECT ip, domain, country, country_code FROM assets LIMIT 5;
