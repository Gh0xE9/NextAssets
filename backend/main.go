package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/api/v1"
	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/config"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/Gh0xE9/NextAssets/backend/middleware"

	"github.com/gin-gonic/gin"
)

//go:embed dict
var frontendFS embed.FS

// serveFrontendIndex 返回嵌入的前端首页
func serveFrontendIndex(c *gin.Context, fsys *embed.FS) {
	content, err := fsys.ReadFile("dict/index.html")
	if err != nil {
		c.JSON(500, gin.H{"error": "Cannot read the frontend files"})
		return
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Data(200, "text/html; charset=utf-8", content)
}

func printBanner() {
	banner := `
__   _ _______ _     _ _______ _______ _______ _______ _______ _______ _______
| \  | |______  \___/     |    |_____| |______ |______ |______    |    |______
|  \_| |______ _/   \_    |    |     | ______| ______| |______    |    ______|
`
	fmt.Print("\033[31m")
	fmt.Print(banner)
	fmt.Print("\033[0m\n")
	fmt.Println("\033[33mNEXTASSETS START TIME: \033[0m", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("\033[33mGH0XE9  SECURITY TEAM: \033[0m", time.Now().Format("2006-01-02 15:04:05"))
}

func main() {
	// 子命令:生成 NATS 节点级认证所需的账户 nkey(写入 .env 的 NATS_CALLOUT_SEED / NATS_CALLOUT_ISSUER)
	if len(os.Args) > 1 && os.Args[1] == "gen-nats-key" {
		seed, pub, err := node.GenerateCalloutKey()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("NATS_CALLOUT_SEED=%s\nNATS_CALLOUT_ISSUER=%s\n", seed, pub)
		return
	}
	printBanner()

	config.Init()
	if err := data.PingRedis(); err != nil {
		panic("Redis connection failed: " + err.Error())
	}
	db, err := data.InitMySQL()
	if err != nil {
		panic("Database connection failed: " + err.Error())
	}

	// 检查数据库连接
	if err := data.CheckDatabaseConnection(db); err != nil {
		panic("Database connection check failed: " + err.Error())
	}

	// 初始化数据库表结构
	if err := data.InitDatabase(db); err != nil {
		panic("Database initialization failed: " + err.Error())
	}

	// 分布式扫描：节点/任务表迁移（biz/node 模型，避免 db 包导入环）
	if err := node.EnsureNodeTables(db); err != nil {
		panic("Scanner node table initialization failed: " + err.Error())
	}

	// NATS 连接（后台重试，失败不 panic）
	data.InitNATS()

	// 启动 NATS 结果/心跳消费者与节点离线 sweeper
	node.StartConsumers(db)
	node.StartNATSAuthCallout(db)
	node.StartTaskScheduler(db)

	// 旧版本明文存储的节点 token 迁移为哈希
	node.MigrateNodeTokens(db)

	// 管理员账号与会话签名密钥
	authSvc, err := auth.Init(db)
	if err != nil {
		panic("Auth module initialization failed: " + err.Error())
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger())
	_ = r.SetTrustedProxies(trustedProxies())

	// 登录相关公开接口
	authHandler := v1.NewAuthHandler(authSvc)
	authHandler.RegisterPublic(r.Group("/api/v1/auth"))

	// 其余 /api/** 全部需要登录
	apiAuth := middleware.Auth(authSvc, "/api/v1/auth/login", "/api/v1/auth/logout")

	api := r.Group("/api/v1", apiAuth, middleware.Audit())
	authHandler.RegisterPrivate(api.Group("/auth"))

	// 资产接口
	assetGroup := api.Group("/assets")
	assetHandler := InitAssetHandler(db)
	assetHandler.RegisterRoutes(assetGroup)

	// 数据大屏接口
	dashboardGroup := api.Group("/dashboard")
	dashboardHandler := InitDashboardHandler(db)
	dashboardHandler.RegisterRoutes(dashboardGroup)

	// 分布式扫描节点接口
	nodesGroup := api.Group("/nodes")
	nodesHandler := v1.NewNodesHandler(db)
	nodesHandler.RegisterRoutes(nodesGroup)

	// 项目接口
	projectsGroup := api.Group("/projects")
	projectsHandler := v1.NewProjectHandler(db)
	projectsHandler.RegisterRoutes(projectsGroup)

	// 扫描任务接口
	tasksGroup := api.Group("/scan-tasks")
	publisher := node.NewPublisher(db, data.JS())
	tasksHandler := v1.NewTasksHandler(db, publisher)
	tasksHandler.RegisterRoutes(tasksGroup)

	// 定时复扫 / 资产变化 / 通知
	v1.NewMonitorHandler(db, publisher).RegisterRoutes(api)

	// 报告导出(xlsx / PDF)
	v1.NewReportHandler(db).RegisterRoutes(api)

	// 任务/项目维度扫描结果接口(资产去重、来源任务聚合)
	resultHandler := v1.NewResultHandler(db)
	resultHandler.RegisterRoutes(api)

	// AI 助手(真实 LLM 代理,配置存 system_settings)
	aiGroup := api.Group("/ai")
	aiHandler := v1.NewAIHandler(db)
	aiHandler.RegisterRoutes(aiGroup)

	// 云主机管理接口
	cloudGroup := api.Group("/cloud")
	cloudHandler := v1.NewCloudHandler(db)
	cloudHandler.RegisterRoutes(cloudGroup)

	// 系统配置接口（全部配置入库，前端可视化管理）
	settingsGroup := api.Group("/settings")
	settingsHandler := v1.NewSettingsHandler(db)
	settingsHandler.RegisterRoutes(settingsGroup)

	// 兼容层：/api/* 遗留接口（dashboard 别名 + 未实现模块空数据兜底）
	compat := v1.NewCompatHandler(db, InitDashboardHandler(db), InitAssetHandler(db))
	compat.RegisterRoutes(r.Group("/api", apiAuth, middleware.Audit()))

	port := config.Get().Server.Port

	// 静态资源 - 提供嵌入的前端文件
	// 为assets目录创建子文件系统
	assetsFS, err := fs.Sub(frontendFS, "dict/assets")
	if err != nil {
		panic("Cannot load the assets files: " + err.Error())
	}

	imgFS, err := fs.Sub(frontendFS, "dict/img")
	if err != nil {
		panic("Cannot load the assets files: " + err.Error())
	}

	// 为flags目录创建子文件系统
	flagsFS, err := fs.Sub(frontendFS, "dict/flags")
	if err != nil {
		panic("Cannot load the flags files: " + err.Error())
	}

	r.StaticFS("/img", http.FS(imgFS))
	r.StaticFS("/flags", http.FS(flagsFS))

	// /assets 使用自控处理器:http.FileServer 会把目录请求重定向到 /assets/ 并
	// 返回目录列表,导致前端路由 /assets 不匹配而白屏。这里:
	//   - /assets(或 /assets/)→ 返回前端 index.html
	//   - /assets/<file>      → 返回嵌入的静态文件,不存在则回落到 index.html
	assetFileServer := http.FileServer(http.FS(assetsFS))
	r.GET("/assets", func(c *gin.Context) { serveFrontendIndex(c, &frontendFS) })
	r.GET("/assets/*filepath", func(c *gin.Context) {
		p := c.Param("filepath")
		if p == "" || p == "/" {
			serveFrontendIndex(c, &frontendFS)
			return
		}
		if f, err := assetsFS.Open(strings.TrimPrefix(p, "/")); err == nil {
			_ = f.Close()
			http.StripPrefix("/assets", assetFileServer).ServeHTTP(c.Writer, c.Request)
			return
		}
		serveFrontendIndex(c, &frontendFS)
	})

	// 处理根路径，返回前端首页
	r.GET("/", func(c *gin.Context) {
		content, err := frontendFS.ReadFile("dict/index.html")
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot read the frontend files"})
			return
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Data(200, "text/html; charset=utf-8", content)
	})

	// 处理其他前端路由，都返回index.html（用于SPA应用）
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path

		// 如果是API请求，返回404
		if strings.HasPrefix(path, "/api") {
			c.JSON(404, gin.H{"error": "API endpoint not found"})
			return
		}

		// 其他所有路径都返回前端页面（支持前端路由）
		content, err := frontendFS.ReadFile("dict/index.html")
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot read the frontend files"})
			return
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Data(200, "text/html; charset=utf-8", content)
	})

	host := config.Get().Server.Host
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	log.Printf("Server listening on http://%s (change with NEXTASSETS_SERVER_HOST / NEXTASSETS_SERVER_PORT)", addr)
	if host == "0.0.0.0" || host == "::" || host == "" {
		log.Printf("Notice: the platform listens on all interfaces; make sure the firewall only allows trusted sources")
	}
	if err := r.Run(addr); err != nil {
		log.Fatalf("server failed to start: %v", err)
	}
}

// requestLogger 只记录 API 请求与错误,静态资源与成功的页面请求不刷屏
func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		p := c.Request.URL.Path
		status := c.Writer.Status()
		if strings.HasPrefix(p, "/api") || status >= 500 {
			log.Printf("[http] %d %s %s %s %s", status, c.Request.Method, p, time.Since(start).Round(time.Millisecond), c.ClientIP())
		}
	}
}

// trustedProxies 来自 NEXTASSETS_TRUSTED_PROXIES(逗号分隔);默认不信任任何代理头
func trustedProxies() []string {
	v := strings.TrimSpace(os.Getenv("NEXTASSETS_TRUSTED_PROXIES"))
	if v == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
