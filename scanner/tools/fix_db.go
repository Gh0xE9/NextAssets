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
	fmt.Println("开始修复数据库...")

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
		log.Fatalf("数据库连接失败: %v", err)
	}

	// 1. 自动迁移表结构
	fmt.Println("1. 执行自动迁移...")
	err = db.AutoMigrate(&model.Assets{})
	if err != nil {
		log.Printf("警告: 自动迁移失败: %v", err)
	} else {
		fmt.Println("✓ 自动迁移完成")
	}

	// 2. 修复IP字段的inet_aton问题
	fmt.Println("2. 修复IP字段...")
	err = db.Exec("ALTER TABLE assets ALTER COLUMN ip TYPE varchar(45)").Error
	if err != nil {
		log.Printf("警告: 修复IP字段失败: %v", err)
	} else {
		fmt.Println("✓ IP字段修复完成")
	}
	err = db.Exec("ALTER TABLE assets ALTER COLUMN ip SET NOT NULL").Error
	if err != nil {
		log.Printf("警告: 修复IP字段NOT NULL约束失败: %v", err)
	}

	// 3. 修复地理位置字段类型
	fmt.Println("3. 修复地理位置字段...")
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
			log.Printf("警告: 修复%s字段失败: %v", field, err)
		} else {
			fmt.Printf("✓ %s字段修复完成\n", field)
		}
	}

	// 4. 检查表结构
	fmt.Println("4. 检查表结构...")
	var result []map[string]interface{}
	err = db.Raw("SELECT column_name, data_type, character_maximum_length FROM information_schema.columns WHERE table_name = 'assets' ORDER BY ordinal_position").Scan(&result).Error
	if err != nil {
		log.Printf("警告: 检查表结构失败: %v", err)
	} else {
		fmt.Println("✓ 表结构检查完成")
		for _, row := range result {
			if field, ok := row["column_name"].(string); ok && field == "ip" {
				if typ, ok := row["data_type"].(string); ok {
					fmt.Printf("  IP字段类型: %s\n", typ)
				}
			}
		}
	}

	// 5. 验证修复结果
	fmt.Println("5. 验证修复结果...")
	var count int64
	err = db.Model(&model.Assets{}).Count(&count).Error
	if err != nil {
		log.Printf("警告: 统计记录数失败: %v", err)
	} else {
		fmt.Printf("✓ 数据库中共有 %d 条记录\n", count)
	}

	fmt.Println("数据库修复完成！")
}
