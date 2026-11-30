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

	
	err = db.AutoMigrate(&model.Assets{}, &model.Tags{}, &model.AssetsTags{})
	if err != nil {
		log.Printf("warning: auto-migration failed: %v", err)
	}

	
	
	
	
	

	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	
	

	DB = db
	return db
}
