package vulnlink

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
)

func TestAcceptDropsServiceHitsOnGenericHTTP(t *testing.T) {
	cases := []Finding{
		{Name: "未授权访问：guest默认密码", Service: "rabbitmq", Target: "192.168.0.107:80", Port: 80, Evidence: "", Fingerprint: "http"},
		{Name: "neo4j 弱口令", Service: "neo4j", Target: "192.168.0.107:80", Port: 80, Evidence: "Weak credentials found on 192.168.0.107:80: username neo4j, password 1****6", Fingerprint: "http"},
		{Name: "未授权访问", Service: "rabbitmq", Target: "192.168.0.107:80", Port: 80, Evidence: "HTTP 200", Fingerprint: ""},
		{Name: "elasticsearch weak credentials", Service: "elasticsearch", Target: "172.21.0.7:80", Port: 80, Evidence: "status 200", Fingerprint: "nginx"},
	}
	for _, c := range cases {
		if Accept(c) {
			t.Fatalf("should reject %#v", c)
		}
	}
}

func TestAcceptKeepsCorroboratedHits(t *testing.T) {
	cases := []Finding{
		{Name: "SSH 爆破", Service: "ssh", Target: "172.21.0.7:22", Port: 22, Evidence: "Weak credentials found on 172.21.0.7:22: username root, password ****", Fingerprint: "ssh openssh"},
		{Name: "neo4j 弱口令", Service: "neo4j", Target: "10.0.0.8:7474", Port: 7474, Evidence: "body includes neo4j bolt", Fingerprint: "neo4j"},
		{Name: "未授权访问：guest默认密码", Service: "rabbitmq", Target: "10.0.0.8:15672", Port: 15672, Evidence: "RabbitMQ Management overview", Fingerprint: "rabbitmq"},
		{Name: "path disclosure", Service: "http", Target: "172.21.0.7:80", Port: 80, Evidence: "Target 172.21.0.7:80 (http) matched vulnerability: path disclosure", Fingerprint: "http"},
	}
	for _, c := range cases {
		if !Accept(c) {
			t.Fatalf("should accept %#v", c)
		}
	}
}

func TestAcceptVulnUsesAssetContext(t *testing.T) {
	v := model.Vuln{Name: "neo4j 弱口令", Description: "Weak credentials found on 192.168.0.107:80: username neo4j, password ****"}
	if AcceptVuln(v, `{"port":80,"service":"http","banner":"nginx"}`) {
		t.Fatal("http fingerprint must not corroborate a neo4j weak-cred hit")
	}
	v2 := model.Vuln{Name: "SSH 爆破", Description: "Weak credentials found on 172.21.0.7:22: username root, password ****"}
	if !AcceptVuln(v2, `{"port":22,"service":"ssh","banner":"OpenSSH"}`) {
		t.Fatal("ssh fingerprint should corroborate an SSH finding")
	}
}
