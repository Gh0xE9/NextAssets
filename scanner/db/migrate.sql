-- 修复IP字段的inet_aton函数问题，支持IPv6地址
-- 删除现有的inet_aton函数约束
ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45);
ALTER TABLE assets ALTER COLUMN ip SET NOT NULL;

-- 重新创建索引（如果需要）
-- DROP INDEX IF EXISTS idx_assets_ip;
-- CREATE INDEX idx_assets_ip ON assets(ip);

-- 确保表结构正确
SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position;
