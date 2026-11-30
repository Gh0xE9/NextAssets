package main

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	fmt.Println("Repairing the database...")

	conf := config.LoadConfig("config.yaml")

	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable TimeZone=Asia/Shanghai",
		conf.Mysql.Host,
		conf.Mysql.Port,
		conf.Mysql.Username,
		conf.Mysql.Password,
		conf.Mysql.Database)

	gormConfig := &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	}

	db, err := gorm.Open(postgres.Open(dsn), gormConfig)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}

	// 1. 自动迁移表结构
	fmt.Println("1. Running auto-migration...")
	err = db.AutoMigrate(&model.Assets{})
	if err != nil {
		log.Printf("warning: auto-migration failed: %v", err)
	} else {
		fmt.Println("OK auto-migration done")
	}

	// 2. 修复IP字段的inet_aton问题
	fmt.Println("2. Repairing the IP column...")
	err = db.Exec("ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45)").Error
	if err != nil {
		log.Printf("warning: failed to repair the IP column: %v", err)
	} else {
		fmt.Println("OK IP column repaired")
	}
	err = db.Exec("ALTER TABLE assets ALTER COLUMN ip SET NOT NULL").Error
	if err != nil {
		log.Printf("warning: failed to repair the IP NOT NULL constraint: %v", err)
	}

	// 3. 修复地理位置字段类型
	fmt.Println("3. Repairing the geolocation columns...")
	geoFields := map[string]string{
		"country":      "varchar(255)",
		"country_icon": "varchar(50)",
		"province":     "varchar(255)",
		"country_en":   "varchar(255)",
		"country_code": "varchar(10)",
	}

	for field, fieldType := range geoFields {
		err = db.Exec(fmt.Sprintf("ALTER TABLE assets ALTER COLUMN %s TYPE %s", field, fieldType)).Error
		if err != nil {
			log.Printf("warning: failed to repair column %s: %v", field, err)
		} else {
			fmt.Printf("OK column %s repaired\n", field)
		}
	}

	// 4. 检查表结构
	fmt.Println("4. Checking the table structure...")
	var result []map[string]interface{}
	err = db.Raw("SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position").Scan(&result).Error
	if err != nil {
		log.Printf("warning: failed to check the table structure: %v", err)
	} else {
		fmt.Println("OK table structure checked")
		for _, row := range result {
			if field, ok := row["column_name"].(string); ok && field == "ip" {
				if typ, ok := row["data_type"].(string); ok {
					fmt.Printf("  IP column type: %s\n", typ)
				}
			}
		}
	}

	// 5. 验证修复结果
	fmt.Println("5. Verifying the repair...")
	var count int64
	err = db.Model(&model.Assets{}).Count(&count).Error
	if err != nil {
		log.Printf("warning: failed to count records: %v", err)
	} else {
		fmt.Printf("OK %d records in the database\n", count)
	}

	fmt.Println("Database repair complete.")
}
