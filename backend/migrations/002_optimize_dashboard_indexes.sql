CREATE INDEX IF NOT EXISTS idx_assets_id ON assets(id);

CREATE INDEX IF NOT EXISTS idx_ip_country_code ON assets(ip, country_code, id);

CREATE INDEX IF NOT EXISTS idx_domain ON assets(domain, id);

CREATE INDEX IF NOT EXISTS idx_country_ip_status ON assets(country_code, ip, status, id);

CREATE INDEX IF NOT EXISTS idx_status_create_time ON assets(status, create_time, id);

CREATE INDEX IF NOT EXISTS idx_province_time ON assets(province, create_time, id);

CREATE INDEX IF NOT EXISTS idx_create_time_date ON assets(create_time, id);
CREATE INDEX IF NOT EXISTS idx_create_time_month ON assets(create_time, id);
CREATE INDEX IF NOT EXISTS idx_create_time_year ON assets(create_time, id);

CREATE INDEX IF NOT EXISTS idx_context_ports ON assets((CAST(JSON_EXTRACT(context, '$.ports[0]') AS CHAR(50))));
CREATE INDEX IF NOT EXISTS idx_context_protocol ON assets((CAST(JSON_EXTRACT(context, '$.protocol[0]') AS CHAR(50))));
CREATE INDEX IF NOT EXISTS idx_context_component ON assets((CAST(JSON_EXTRACT(context, '$.component[0]') AS CHAR(50))));

CREATE INDEX IF NOT EXISTS idx_ip_domain_status ON assets(ip, domain, status, id);
CREATE INDEX IF NOT EXISTS idx_country_province ON assets(country_code, province, id);

CREATE INDEX IF NOT EXISTS idx_stats_cover ON assets(status, country_code, province, create_time, id);

ANALYZE TABLE assets;

CREATE OR REPLACE VIEW v_asset_stats AS
SELECT 
    COUNT(*) as total_assets,
    COUNT(DISTINCT ip) as unique_ips,
    COUNT(DISTINCT domain) as unique_domains,
    COUNT(DISTINCT country_code) as countries,
    COUNT(CASE WHEN status = 1 THEN 1 END) as active_assets,
    COUNT(CASE WHEN status != 1 THEN 1 END) as inactive_assets
FROM assets;

