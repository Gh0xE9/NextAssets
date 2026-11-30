package db

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitDB() *gorm.DB {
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
	if err != nil {
		log.Fatalf("failed to get the database pool: %v", err)
	}

	// 自动迁移表结构
	err = db.AutoMigrate(&model.Assets{}, &model.Tags{}, &model.AssetsTags{})
	if err != nil {
		log.Printf("warning: auto-migration failed: %v", err)
	}

	// // 修复IP字段的inet_aton问题
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `ip` varchar(45) NOT NULL").Error
	// if err != nil {
	// 	log.Printf("警告: 修复IP字段失败: %v", err)
	// }

	// // 修复地理位置字段类型
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `country` varchar(255)").Error
	// if err != nil {
	// 	log.Printf("警告: 修复country字段失败: %v", err)
	// }
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `country_icon` varchar(50)").Error
	// if err != nil {
	// 	log.Printf("警告: 修复country_icon字段失败: %v", err)
	// }
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `province` varchar(255)").Error
	// if err != nil {
	// 	log.Printf("警告: 修复province字段失败: %v", err)
	// }
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `country_en` varchar(255)").Error
	// if err != nil {
	// 	log.Printf("警告: 修复country_en字段失败: %v", err)
	// }
	// err = db.Exec("ALTER TABLE `assets` MODIFY COLUMN `country_code` varchar(10)").Error
	// if err != nil {
	// 	log.Printf("警告: 修复country_code字段失败: %v", err)
	// }

	DB = db
	return db
}
