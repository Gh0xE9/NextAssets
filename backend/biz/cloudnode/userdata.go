package cloudnode

import (
	"fmt"
	"os"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
)

func ShellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'"'"'`) + "'"
}

func BuildUserData(natsURL, nodeID, nodeToken, scannerImage string) string {
	natsToken := os.Getenv("NEXTASSETS_NATS_TOKEN")
	if node.PerNodeNATS() {
		natsToken = ""
	}
	var env strings.Builder
	fmt.Fprintf(&env, "NEXTASSETS_NATS_URL=%s\n", natsURL)
	fmt.Fprintf(&env, "NEXTASSETS_NODE_ID=%s\n", nodeID)
	fmt.Fprintf(&env, "NEXTASSETS_NODE_TOKEN=%s\n", nodeToken)
	if natsToken != "" {
		fmt.Fprintf(&env, "NEXTASSETS_NATS_TOKEN=%s\n", natsToken)
	}
	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail
apt-get update -y
apt-get install -y docker.io
systemctl enable --now docker
install -d -m 700 /etc/nextassets
umask 077
printf %%b %s > /etc/nextassets/scanner.env
docker rm -f nextassets-scanner 2>/dev/null || true
docker run -d --name nextassets-scanner --restart always --network host \
  --env-file /etc/nextassets/scanner.env \
  %s agent
`, ShellQuote(env.String()), ShellQuote(scannerImage))
}
