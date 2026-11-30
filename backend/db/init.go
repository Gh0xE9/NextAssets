package data

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"log"

	"gorm.io/gorm"
)

// InitDatabase 初始化数据库，创建所有表结构和索引
func InitDatabase(db *gorm.DB) error {
	// 检查是否需要初始化
	if !needInitDatabase(db) {
		log.Println("database already initialized; skipping")
		return upgradeSchema(db)
	}

	log.Println("new database detected; initializing...")

	// 自动迁移所有模型
	models := []interface{}{
		&model.Asset{},
		&model.SSLCert{},
		&model.SSLCertAssets{},
		&model.Vuln{},
		&model.VulnAssets{},
	}

	for _, m := range models {
		if err := db.AutoMigrate(m); err != nil {
			return fmt.Errorf("failed to migrate model %T: %v", m, err)
		}
		log.Printf("table %T migrated", m)
	}

	// 创建tags表
	tagsTable := `CREATE TABLE IF NOT EXISTS tags (
		id BIGSERIAL PRIMARY KEY,
		name VARCHAR(100) NULL DEFAULT NULL,
		count BIGINT NULL DEFAULT 0,
		create_time TIMESTAMP NULL DEFAULT NULL,
		update_time TIMESTAMP NULL DEFAULT NULL
	);`
	if err := db.Exec(tagsTable).Error; err != nil {
		return fmt.Errorf("failed to create the tags table: %v", err)
	}

	// tags表name唯一索引
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_name ON tags (name)").Error; err != nil {
		return fmt.Errorf("failed to create the tags unique index: %v", err)
	}

	// 创建assets_tags表并加外键
	assetsTagsTable := `CREATE TABLE IF NOT EXISTS assets_tags (
		id SERIAL PRIMARY KEY,
		assets_id BIGINT NULL DEFAULT NULL,
		tags_id BIGINT NULL DEFAULT NULL,
		count BIGINT NULL DEFAULT NULL,
		CONSTRAINT fk_assets_tags_assets FOREIGN KEY (assets_id) REFERENCES assets(id) ON DELETE CASCADE ON UPDATE CASCADE,
		CONSTRAINT fk_assets_tags_tags FOREIGN KEY (tags_id) REFERENCES tags(id) ON DELETE CASCADE ON UPDATE CASCADE
	);`
	if err := db.Exec(assetsTagsTable).Error; err != nil {
		return fmt.Errorf("failed to create the assets_tags table: %v", err)
	}

	// assets_tags表普通索引
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_assets_tags_assets_id ON assets_tags (assets_id)").Error; err != nil {
		return fmt.Errorf("failed to create the assets_tags index: %v", err)
	}
	if err := db.Exec("CREATE INDEX IF NOT EXISTS idx_assets_tags_tags_id ON assets_tags (tags_id)").Error; err != nil {
		return fmt.Errorf("failed to create the assets_tags index: %v", err)
	}

	// 创建自定义索引（如果不存在）
	if err := createCustomIndexes(db); err != nil {
		return fmt.Errorf("failed to create custom indexes: %v", err)
	}

	log.Println("database initialized")
	return nil
}

// needInitDatabase 检查是否需要初始化数据库
func needInitDatabase(db *gorm.DB) bool {
	// 检查assets表是否存在
	var count int64
	err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = CURRENT_SCHEMA() AND table_name = 'assets'").Scan(&count).Error

	if err != nil {
		log.Printf("error checking database tables: %v", err)
		// 如果查询失败，假设需要初始化
		return true
	}

	// 如果assets表不存在，说明数据库是新的，需要初始化
	if count == 0 {
		return true
	}

	// 检查assets表是否有数据（可选，用于判断是否为新数据库）
	var assetCount int64
	err = db.Model(&model.Asset{}).Count(&assetCount).Error
	if err != nil {
		log.Printf("error checking the assets table: %v", err)
		// 如果查询失败，假设表已存在，不需要初始化
		return false
	}

	// 如果assets表存在但没有数据，可以选择是否初始化
	// 这里我们假设表存在就不需要初始化，即使没有数据
	return false
}

// createCustomIndexes 创建自定义索引
func createCustomIndexes(db *gorm.DB) error {
	// 首先检查并创建ip_int生成列
	var columnExists int64
	err := db.Raw("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = CURRENT_SCHEMA() AND table_name = 'assets' AND column_name = 'ip_int'").Scan(&columnExists).Error
	if err != nil {
		log.Printf("error checking the ip_int column: %v", err)
	} else if columnExists == 0 {
		// 创建ip_int生成列（PostgreSQL 12+，等价于MySQL的INET_ATON）
		alterSQL := "ALTER TABLE assets ADD COLUMN ip_int BIGINT GENERATED ALWAYS AS ((ip::inet - '0.0.0.0'::inet)) STORED"
		if err := db.Exec(alterSQL).Error; err != nil {
			log.Printf("failed to create the ip_int generated column: %v", err)
		} else {
			log.Println("created the ip_int generated column")
		}
	}

	// 定义需要创建的索引
	indexes := []struct {
		name string
		sql  string
	}{
		{
			name: "idx_country_time",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_time ON assets (country, create_time DESC)",
		},
		{
			name: "idx_province_time",
			sql:  "CREATE INDEX IF NOT EXISTS idx_province_time ON assets (province, create_time DESC)",
		},
		{
			name: "idx_status_create_time",
			sql:  "CREATE INDEX IF NOT EXISTS idx_status_create_time ON assets (status, create_time DESC)",
		},
		{
			name: "idx_country_code_ip",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_code_ip ON assets (country_code, ip)",
		},
		{
			name: "idx_domain_ip",
			sql:  "CREATE INDEX IF NOT EXISTS idx_domain_ip ON assets (domain, ip)",
		},
		{
			name: "idx_create_time_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_create_time_status ON assets (create_time, status)",
		},
		{
			name: "idx_assets_create_time",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_create_time ON assets (create_time DESC)",
		},
		{
			name: "idx_assets_domain",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_domain ON assets (domain)",
		},
		{
			name: "idx_assets_ip",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_ip ON assets (ip)",
		},
		{
			name: "idx_assets_hash",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_hash ON assets (hash)",
		},
		{
			name: "idx_assets_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_status ON assets (status)",
		},
		{
			name: "idx_assets_update_time",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_update_time ON assets (update_time)",
		},
		{
			name: "idx_assets_country_code",
			sql:  "CREATE INDEX IF NOT EXISTS idx_assets_country_code ON assets (country_code)",
		},
		{
			name: "idx_ip_int",
			sql:  "CREATE INDEX IF NOT EXISTS idx_ip_int ON assets (ip_int)",
		},
		// PostgreSQL不支持前缀索引（MySQL的 domain(10)），改用普通索引
		{
			name: "idx_domain_prefix",
			sql:  "CREATE INDEX IF NOT EXISTS idx_domain_prefix ON assets (domain)",
		},
		{
			name: "idx_country_province",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_province ON assets (country, province)",
		},
		{
			name: "idx_hash_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_hash_status ON assets (hash, status)",
		},
		{
			name: "idx_ip_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_ip_status ON assets (ip, status)",
		},
		{
			name: "idx_create_time_id",
			sql:  "CREATE INDEX IF NOT EXISTS idx_create_time_id ON assets (create_time DESC, id DESC)",
		},
		// 新增统计查询优化索引
		{
			name: "idx_ip_country_code",
			sql:  "CREATE INDEX IF NOT EXISTS idx_ip_country_code ON assets (ip, country_code)",
		},
		{
			name: "idx_ip_domain",
			sql:  "CREATE INDEX IF NOT EXISTS idx_ip_domain ON assets (ip, domain)",
		},
		{
			name: "idx_status_ip",
			sql:  "CREATE INDEX IF NOT EXISTS idx_status_ip ON assets (status, ip)",
		},
		{
			name: "idx_country_ip_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_ip_status ON assets (country, ip, status)",
		},
		// 新增高级优化索引
		{
			name: "idx_ip_country_province",
			sql:  "CREATE INDEX IF NOT EXISTS idx_ip_country_province ON assets (ip, country, province)",
		},
		{
			name: "idx_country_code_country",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_code_country ON assets (country_code, country)",
		},
		{
			name: "idx_domain_country_code",
			sql:  "CREATE INDEX IF NOT EXISTS idx_domain_country_code ON assets (domain, country_code)",
		},
		{
			name: "idx_create_time_status_ip",
			sql:  "CREATE INDEX IF NOT EXISTS idx_create_time_status_ip ON assets (create_time, status, ip)",
		},
		{
			name: "idx_country_icon_country",
			sql:  "CREATE INDEX IF NOT EXISTS idx_country_icon_country ON assets (country_icon, country)",
		},
		// 覆盖索引优化
		{
			name: "idx_cover_ip_country",
			sql:  "CREATE INDEX IF NOT EXISTS idx_cover_ip_country ON assets (ip, country, country_code, country_icon)",
		},
		{
			name: "idx_cover_ip_province",
			sql:  "CREATE INDEX IF NOT EXISTS idx_cover_ip_province ON assets (ip, province, country)",
		},
		{
			name: "idx_cover_create_time_status",
			sql:  "CREATE INDEX IF NOT EXISTS idx_cover_create_time_status ON assets (create_time, status, id)",
		},
	}

	for _, idx := range indexes {
		// IF NOT EXISTS 已在SQL中处理，直接创建
		if err := db.Exec(idx.sql).Error; err != nil {
			log.Printf("failed to create index %s: %v", idx.name, err)
		} else {
			log.Printf("created index: %s", idx.name)
		}
	}

	log.Println("indexes created")
	return nil
}

// CheckDatabaseConnection 检查数据库连接
func CheckDatabaseConnection(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get the database handle: %v", err)
	}

	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("database connection test failed: %v", err)
	}

	log.Println("database connection OK")
	return nil
}

// upgradeSchema 已有数据库的增量升级:只补充新增列,不改动已有数据
func upgradeSchema(db *gorm.DB) error {
	m := db.Migrator()
	if !m.HasColumn(&model.Asset{}, "Note") {
		if err := m.AddColumn(&model.Asset{}, "Note"); err != nil {
			return fmt.Errorf("failed to add the note column to assets: %v", err)
		}
		log.Println("added the note column to assets")
	}
	return nil
}
