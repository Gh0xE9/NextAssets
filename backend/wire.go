//go:build wireinject
// +build wireinject

package main

import (
	"github.com/google/wire"
	"gorm.io/gorm"

	v1 "github.com/Gh0xE9/NextAssets/backend/api/v1"
	"github.com/Gh0xE9/NextAssets/backend/biz/service"
	data "github.com/Gh0xE9/NextAssets/backend/db"
)

func InitAssetHandler(db *gorm.DB) *v1.AssetHandler {
	wire.Build(
		data.NewAssetRepo,
		service.NewAssetService,
		v1.NewAssetHandler,
	)
	return nil
}

func InitDashboardHandler(db *gorm.DB) *v1.DashboardHandler {
	wire.Build(
		data.NewAssetRepo,
		service.NewAssetService,
		v1.NewDashboardHandler,
	)
	return nil
}
