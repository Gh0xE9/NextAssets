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

func BuildUserData(natsURL, nodeID, nodeToken, scannerImage, imageURL string) string {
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
	load := ""
	if imageURL != "" {
		load = fmt.Sprintf("curl -fsSL --retry 5 --retry-delay 5 -o /tmp/nextassets-scanner.tar.gz %s\ndocker load -i /tmp/nextassets-scanner.tar.gz\nrm -f /tmp/nextassets-scanner.tar.gz\n", ShellQuote(imageURL))
	}
	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get -o DPkg::Lock::Timeout=600 update -y
apt-get -o DPkg::Lock::Timeout=600 install -y docker.io curl
systemctl enable --now docker
%sinstall -d -m 700 /etc/nextassets
umask 077
printf %%b %s > /etc/nextassets/scanner.env
docker rm -f nextassets-scanner 2>/dev/null || true
docker run -d --name nextassets-scanner --restart always --network host \
  --env-file /etc/nextassets/scanner.env \
  %s agent
`, load, ShellQuote(env.String()), ShellQuote(scannerImage))
}
