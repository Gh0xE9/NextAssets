package agent

import "testing"

func TestAcceptFscanFindingDropsGenericHTTPServiceHits(t *testing.T) {
	if acceptFscanFinding("neo4j 弱口令", "neo4j", "192.168.0.107:80", 80, "HTTP 200", "http") {
		t.Fatal("neo4j on generic http :80 must be dropped")
	}
	if acceptFscanFinding("未授权访问：guest默认密码", "rabbitmq", "192.168.0.107:80", 80, "", "http") {
		t.Fatal("rabbitmq guest default on generic http :80 must be dropped")
	}
	if !acceptFscanFinding("SSH 爆破", "ssh", "172.21.0.7:22", 22, "weak credentials", "ssh openssh") {
		t.Fatal("ssh finding with ssh fingerprint must be kept")
	}
	if !acceptFscanFinding("未授权访问：guest默认密码", "rabbitmq", "10.0.0.8:15672", 15672, "RabbitMQ Management", "rabbitmq") {
		t.Fatal("corroborated rabbitmq finding must be kept")
	}
}

func TestPOCFlagEnablesBundledChecks(t *testing.T) {
	cfg, err := buildFscanConfig(&Task{Threads: 10, Brute: false, POC: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DisablePOCScan {
		t.Fatal("POC=true must enable the bundled fscan POC path")
	}
	cfg, err = buildFscanConfig(&Task{Threads: 10, Brute: false, POC: false})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DisablePOCScan {
		t.Fatal("default must keep bundled POC disabled")
	}
	cfg, err = buildFscanConfig(&Task{Threads: 10, POC: false, FscanOpts: map[string]any{"enable_poc": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DisablePOCScan {
		t.Fatal("enable_poc in fscan_opts must still turn bundled POC on")
	}
}
