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

	"github.com/Gh0xE9/NextAssets/backend/agent"
	"github.com/Gh0xE9/NextAssets/backend/api/v1"
	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/autoscale"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/envgen"
	"github.com/Gh0xE9/NextAssets/backend/biz/fingerprint"
	"github.com/Gh0xE9/NextAssets/backend/biz/intel"
	"github.com/Gh0xE9/NextAssets/backend/biz/mcptoken"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/nuclei"
	"github.com/Gh0xE9/NextAssets/backend/biz/passive"
	"github.com/Gh0xE9/NextAssets/backend/biz/scantpl"
	"github.com/Gh0xE9/NextAssets/backend/biz/schedule"
	"github.com/Gh0xE9/NextAssets/backend/biz/vulnlink"
	"github.com/Gh0xE9/NextAssets/backend/biz/watch"
	"github.com/Gh0xE9/NextAssets/backend/config"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	"github.com/Gh0xE9/NextAssets/backend/middleware"

	"github.com/gin-gonic/gin"
)

//go:embed dict
var frontendFS embed.FS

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

	if len(os.Args) > 1 && os.Args[1] == "mcp-stdio" {
		os.Exit(naMCP.RunStdio())
	}
	if len(os.Args) > 1 && os.Args[1] == "gen-nats-key" {
		seed, pub, err := node.GenerateCalloutKey()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("NATS_CALLOUT_SEED=%s\nNATS_CALLOUT_ISSUER=%s\n", seed, pub)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "gen-env" {
		dest := ".env"
		example := ".env.example"
		if len(os.Args) > 2 && os.Args[2] != "" {
			dest = os.Args[2]
		}
		if len(os.Args) > 3 && os.Args[3] != "" {
			example = os.Args[3]
		}
		res, err := envgen.Generate(dest, example)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(res.Message)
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

	if err := data.CheckDatabaseConnection(db); err != nil {
		panic("Database connection check failed: " + err.Error())
	}

	if err := data.InitDatabase(db); err != nil {
		panic("Database initialization failed: " + err.Error())
	}

	if err := node.EnsureNodeTables(db); err != nil {
		panic("Scanner node table initialization failed: " + err.Error())
	}
	if err := passive.EnsureTables(db); err != nil {
		panic("Passive mapping table initialization failed: " + err.Error())
	}
	if err := cloudaccount.Ensure(db); err != nil {
		panic("Cloud account table initialization failed: " + err.Error())
	}
	if err := autoscale.Ensure(db); err != nil {
		panic("Auto-scaling table initialization failed: " + err.Error())
	}
	if err := scantpl.Ensure(db); err != nil {
		panic("Scan template table initialization failed: " + err.Error())
	}
	if err := schedule.Ensure(db); err != nil {
		panic("Schedule table initialization failed: " + err.Error())
	}
	if err := watch.Ensure(db); err != nil {
		panic("Watch table initialization failed: " + err.Error())
	}
	if err := vulnlink.Ensure(db); err != nil {
		panic("Vulnerability-asset backfill failed: " + err.Error())
	}
	if err := intel.Ensure(db); err != nil {
		panic("Enterprise intel table initialization failed: " + err.Error())
	}
	if err := fingerprint.Ensure(db); err != nil {
		panic("Fingerprint rule table initialization failed: " + err.Error())
	}
	if err := nuclei.Ensure(db); err != nil {
		panic("Nuclei template table initialization failed: " + err.Error())
	}

	data.InitNATS()

	node.StartConsumers(db)
	node.StartNATSAuthCallout(db)
	node.StartTaskScheduler(db)

	node.MigrateNodeTokens(db)

	authSvc, err := auth.Init(db)
	if err != nil {
		panic("Auth module initialization failed: " + err.Error())
	}
	tokenSvc, err := mcptoken.Init(db)
	if err != nil {
		panic("MCP token table initialization failed: " + err.Error())
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger())
	_ = r.SetTrustedProxies(trustedProxies())

	authHandler := v1.NewAuthHandler(authSvc)
	authHandler.RegisterPublic(r.Group("/api/v1/auth"))

	apiAuth := middleware.Auth(authSvc, "/api/v1/auth/login", "/api/v1/auth/logout")

	api := r.Group("/api/v1", apiAuth, middleware.Authorize(), middleware.Audit())
	authHandler.RegisterPrivate(api.Group("/auth"))

	assetGroup := api.Group("/assets")
	assetHandler := InitAssetHandler(db)
	assetHandler.RegisterRoutes(assetGroup)

	dashboardGroup := api.Group("/dashboard")
	dashboardHandler := InitDashboardHandler(db)
	dashboardHandler.RegisterRoutes(dashboardGroup)

	nodesGroup := api.Group("/nodes")
	nodesHandler := v1.NewNodesHandler(db)
	nodesHandler.RegisterRoutes(nodesGroup)

	projectsGroup := api.Group("/projects")
	projectsHandler := v1.NewProjectHandler(db)
	projectsHandler.RegisterRoutes(projectsGroup)

	tasksGroup := api.Group("/scan-tasks")
	publisher := node.NewPublisher(db, data.JS())
	tasksHandler := v1.NewTasksHandler(db, publisher)
	tasksHandler.RegisterRoutes(tasksGroup)

	v1.NewMonitorHandler(db, publisher).RegisterRoutes(api)
	v1.NewTemplatesHandler(db).RegisterRoutes(api.Group("/templates"))
	v1.NewSchedulesHandler(db, publisher).RegisterRoutes(api.Group("/schedules"))
	v1.NewDiffHandler(db).RegisterRoutes(api)
	v1.NewWatchHandler(db).RegisterRoutes(api)
	v1.NewUsersHandler(authSvc).RegisterRoutes(api.Group("/users"))
	v1.NewMCPTokenHandler(tokenSvc).RegisterRoutes(api.Group("/mcp/tokens"))
	schedule.StartRunner(db, publisher)
	v1.StartWatchRunner(db)

	v1.NewReportHandler(db).RegisterRoutes(api)

	resultHandler := v1.NewResultHandler(db)
	resultHandler.RegisterRoutes(api)
	v1.NewVulnHandler(db).RegisterRoutes(api)

	aiGroup := api.Group("/ai")
	aiHandler := v1.NewAIHandler(db)
	aiHandler.RegisterRoutes(aiGroup)

	cloudGroup := api.Group("/cloud")
	cloudHandler := v1.NewCloudHandler(db)
	cloudHandler.RegisterRoutes(cloudGroup)

	autoscaleHandler := v1.NewAutoscaleHandler(db)
	autoscaleHandler.RegisterRoutes(api.Group("/autoscale"))

	passiveGroup := api.Group("/passive")
	v1.NewPassiveHandler(db, publisher).RegisterRoutes(passiveGroup)
	v1.NewIntelHandler(db).RegisterRoutes(api.Group("/intel"))
	v1.NewFingerprintHandler(db).RegisterRoutes(assetGroup)
	v1.NewNucleiHandler(db).RegisterRoutes(api)
	v1.NewImportHandler(db, publisher).RegisterRoutes(assetGroup)
	v1.RegisterFscanOpts(api)
	autoscaleHandler.Start()

	settingsGroup := api.Group("/settings")
	settingsHandler := v1.NewSettingsHandler(db)
	settingsHandler.RegisterRoutes(settingsGroup)

	compat := v1.NewCompatHandler(db, InitDashboardHandler(db), InitAssetHandler(db))
	compat.RegisterRoutes(r.Group("/api", apiAuth, middleware.Authorize(), middleware.Audit()))

	platformMCP := &naMCP.Platform{Auth: authSvc, Tokens: tokenSvc, API: r}
	if err := agent.Ensure(db); err != nil {
		panic("AI assistant table initialization failed: " + err.Error())
	}
	agent.NewHandler(db, platformMCP, v1.ValidateAIBase).RegisterRoutes(api.Group("/ai/agent"))
	r.Any("/mcp", gin.WrapH(platformMCP.Handler()))
	r.Any("/mcp/*filepath", gin.WrapH(platformMCP.Handler()))

	port := config.Get().Server.Port

	assetsFS, err := fs.Sub(frontendFS, "dict/assets")
	if err != nil {
		panic("Cannot load the assets files: " + err.Error())
	}

	imgFS, err := fs.Sub(frontendFS, "dict/img")
	if err != nil {
		panic("Cannot load the assets files: " + err.Error())
	}

	flagsFS, err := fs.Sub(frontendFS, "dict/flags")
	if err != nil {
		panic("Cannot load the flags files: " + err.Error())
	}

	r.StaticFS("/img", http.FS(imgFS))
	r.StaticFS("/flags", http.FS(flagsFS))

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

	r.GET("/", func(c *gin.Context) {
		content, err := frontendFS.ReadFile("dict/index.html")
		if err != nil {
			c.JSON(500, gin.H{"error": "Cannot read the frontend files"})
			return
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Data(200, "text/html; charset=utf-8", content)
	})

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path

		if strings.HasPrefix(path, "/api") {
			c.JSON(404, gin.H{"error": "API endpoint not found"})
			return
		}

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

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		p := c.Request.URL.Path
		status := c.Writer.Status()
		if strings.HasPrefix(p, "/api") || strings.HasPrefix(p, "/mcp") || status >= 500 {
			log.Printf("[http] %d %s %s %s %s", status, c.Request.Method, p, time.Since(start).Round(time.Millisecond), c.ClientIP())
		}
	}
}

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
