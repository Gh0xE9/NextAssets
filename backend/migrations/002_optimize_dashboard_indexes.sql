-- 数据大屏查询优化索引
-- 执行时间：约5-10分钟（取决于数据量）

-- 1. 为概览查询优化索引
-- 总资产数查询优化
CREATE INDEX IF NOT EXISTS idx_assets_id ON assets(id);

-- 唯一IP查询优化
CREATE INDEX IF NOT EXISTS idx_ip_country_code ON assets(ip, country_code, id);

-- 唯一域名查询优化  
CREATE INDEX IF NOT EXISTS idx_domain ON assets(domain, id);

-- 国家统计优化
CREATE INDEX IF NOT EXISTS idx_country_ip_status ON assets(country_code, ip, status, id);

-- 状态查询优化
CREATE INDEX IF NOT EXISTS idx_status_create_time ON assets(status, create_time, id);

-- 2. 为地理分布查询优化索引
-- 省份查询优化
CREATE INDEX IF NOT EXISTS idx_province_time ON assets(province, create_time, id);

-- 3. 为趋势查询优化索引
-- 日期查询优化
CREATE INDEX IF NOT EXISTS idx_create_time_date ON assets(create_time, id);
CREATE INDEX IF NOT EXISTS idx_create_time_month ON assets(create_time, id);
CREATE INDEX IF NOT EXISTS idx_create_time_year ON assets(create_time, id);

-- 4. 为安全查询优化索引
-- JSON查询优化（MySQL 5.7+）
CREATE INDEX IF NOT EXISTS idx_context_ports ON assets((CAST(JSON_EXTRACT(context, '$.ports[0]') AS CHAR(50))));
CREATE INDEX IF NOT EXISTS idx_context_protocol ON assets((CAST(JSON_EXTRACT(context, '$.protocol[0]') AS CHAR(50))));
CREATE INDEX IF NOT EXISTS idx_context_component ON assets((CAST(JSON_EXTRACT(context, '$.component[0]') AS CHAR(50))));

-- 5. 复合索引优化
-- 常用查询组合
CREATE INDEX IF NOT EXISTS idx_ip_domain_status ON assets(ip, domain, status, id);
CREATE INDEX IF NOT EXISTS idx_country_province ON assets(country_code, province, id);

-- 6. 覆盖索引优化
-- 为统计查询创建覆盖索引
CREATE INDEX IF NOT EXISTS idx_stats_cover ON assets(status, country_code, province, create_time, id);

-- 7. 分区表优化（可选，适用于超大表）
-- 如果表数据量超过1000万条，考虑按时间分区
-- ALTER TABLE assets PARTITION BY RANGE (YEAR(create_time)) (
--     PARTITION p2020 VALUES LESS THAN (2021),
--     PARTITION p2021 VALUES LESS THAN (2022),
--     PARTITION p2022 VALUES LESS THAN (2023),
--     PARTITION p2023 VALUES LESS THAN (2024),
--     PARTITION p2024 VALUES LESS THAN (2025),
--     PARTITION p_future VALUES LESS THAN MAXVALUE
-- );

-- 8. 统计信息更新
-- 更新表统计信息，帮助优化器选择最佳执行计划
ANALYZE TABLE assets;

-- 9. 查询缓存优化
-- 设置查询缓存（如果MySQL版本支持）
-- SET GLOBAL query_cache_size = 268435456; -- 256MB
-- SET GLOBAL query_cache_type = 1;

-- 10. 慢查询日志配置
-- 启用慢查询日志，监控查询性能
-- SET GLOBAL slow_query_log = 1;
-- SET GLOBAL long_query_time = 0.2; -- 200ms
-- SET GLOBAL log_queries_not_using_indexes = 1;

-- 11. 连接池优化
-- 优化数据库连接池配置
-- SET GLOBAL max_connections = 200;
-- SET GLOBAL innodb_buffer_pool_size = 1073741824; -- 1GB

-- 12. 查询优化器提示
-- 为特定查询添加优化器提示
-- SELECT /*+ INDEX(assets idx_status_create_time) */ COUNT(*) FROM assets WHERE status = 1;

-- 13. 性能监控视图
-- 创建性能监控视图
CREATE OR REPLACE VIEW v_asset_stats AS
SELECT 
    COUNT(*) as total_assets,
    COUNT(DISTINCT ip) as unique_ips,
    COUNT(DISTINCT domain) as unique_domains,
    COUNT(DISTINCT country_code) as countries,
    COUNT(CASE WHEN status = 1 THEN 1 END) as active_assets,
    COUNT(CASE WHEN status != 1 THEN 1 END) as inactive_assets
FROM assets;

-- 14. 索引使用情况监控
-- 查看索引使用情况
-- SELECT 
--     TABLE_NAME,
--     INDEX_NAME,
--     CARDINALITY,
--     SUB_PART,
--     PACKED,
--     NULLABLE,
--     INDEX_TYPE
-- FROM information_schema.STATISTICS 
-- WHERE TABLE_SCHEMA = DATABASE() 
-- AND TABLE_NAME = 'assets'
-- ORDER BY INDEX_NAME;

-- 15. 查询性能分析
-- 分析慢查询
-- SELECT 
--     sql_text,
--     exec_count,
--     avg_timer_wait/1000000000 as avg_time_sec,
--     max_timer_wait/1000000000 as max_time_sec
-- FROM performance_schema.events_statements_summary_by_digest
-- WHERE SCHEMA_NAME = DATABASE()
-- ORDER BY avg_timer_wait DESC
-- LIMIT 10; 