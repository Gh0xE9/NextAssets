// Command nextassets-mcp is a stdio helper that proxies the official
// Streamable HTTP MCP endpoint at NEXTASSETS_URL (default path /mcp).
//
// Required environment:
//
//	NEXTASSETS_URL         Platform base URL, for example http://127.0.0.1:18080
//	NEXTASSETS_MCP_TOKEN   Personal access token issued in Settings
package main

import (
	"os"

	"github.com/Gh0xE9/NextAssets/backend/mcp"
)

func main() {
	os.Exit(mcp.RunStdio())
}
