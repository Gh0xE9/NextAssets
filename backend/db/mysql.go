package data

import (
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/config"
	"log"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitMySQL() (*gorm.DB, error) {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable TimeZone=Asia/Shanghai",
		config.Cfg.Mysql.Host,
		config.Cfg.Mysql.Port,
		config.Cfg.Mysql.Username,
		config.Cfg.Mysql.Password,
		config.Cfg.Mysql.Database,
	)

	
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		
		DisableForeignKeyConstraintWhenMigrating: true,
		
		Logger: logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			logger.Config{
				SlowThreshold:             200 * time.Millisecond, 
				LogLevel:                  logger.Warn,            
				IgnoreRecordNotFoundError: true,
				Colorful:                  true,
			},
		),
	})

	if err != nil {
		return nil, fmt.Errorf("failed to connect to PostgreSQL: %v", err)
	}

	
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get the database handle: %v", err)
	}

	
	sqlDB.SetMaxIdleConns(10)                  
	sqlDB.SetMaxOpenConns(50)                  
	sqlDB.SetConnMaxLifetime(time.Hour)        
	sqlDB.SetConnMaxIdleTime(30 * time.Minute) 

	
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("database connection test failed: %v", err)
	}

	log.Println("connected to PostgreSQL")
	DB = db
	return db, nil
}
