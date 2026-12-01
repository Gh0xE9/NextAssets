package vulnlink

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
)

// Finding is a vulnerability as presented to the store: a name, optional
// service, target, and corroborating evidence (banner, product, or an
// identifying response snippet). Request payloads are not required and
// should not be stored.
type Finding struct {
	Name        string
	Service     string
	Target      string
	Port        int
	Evidence    string
	Fingerprint string // service/banner/product observed on the same host:port
}

// serviceTokens are identifying strings that must appear in evidence or a
// same-port fingerprint before a service-specific weak-credential or
// unauthenticated-access finding is recorded. Generic HTTP 200 / empty
// bodies are not enough. This is a validation list, not a payload list.
var serviceTokens = map[string][]string{
	"rabbitmq":      {"rabbitmq", "amqp"},
	"neo4j":         {"neo4j"},
	"elasticsearch": {"elasticsearch", "lucene", "you know, for search"},
	"activemq":      {"activemq", "jolokia"},
	"mongodb":       {"mongodb", "mongo"},
	"redis":         {"redis"},
	"memcached":     {"memcached", "stat "},
	"kafka":         {"kafka"},
	"cassandra":     {"cassandra"},
	"zookeeper":     {"zookeeper", "zookeeper version"},
	"docker":        {"docker", "api version"},
}

// httpBoundServices are identified over HTTP management APIs. A well-known
// port alone is never sufficient; the body, banner, or fingerprint must
// mention the service.
var httpBoundServices = map[string]bool{
	"rabbitmq":      true,
	"neo4j":         true,
	"elasticsearch": true,
	"activemq":      true,
}

// protocolPorts are weak hints for non-HTTP services. They never override
// a conflicting fingerprint (for example http on :22 is still http).
var protocolPorts = map[string][]int{
	"ssh":      {22},
	"ftp":      {21},
	"rdp":      {3389},
	"smb":      {139, 445},
	"mysql":    {3306},
	"mssql":    {1433},
	"postgres": {5432},
	"redis":    {6379},
	"mongodb":  {27017},
	"vnc":      {5900, 5901},
	"telnet":   {23},
	"smtp":     {25, 465, 587},
}

// Accept reports whether a finding is corroborated enough to store.
// Service-specific weak-credential and unauthenticated-access hits are
// rejected when the only "proof" is a generic HTTP 200 or an empty body,
// or when the port's fingerprint is a different service (for example
// labelling a web port as neo4j or RabbitMQ).
func Accept(f Finding) bool {
	name := strings.TrimSpace(f.Name)
	if name == "" {
		return false
	}
	svc := normalizeService(f.Service, name, f.Target, f.Evidence)
	// Name and mapper-written descriptions are claims, not evidence.
	// Only banner / response / same-port fingerprint can corroborate.
	evidence := strings.ToLower(f.Evidence)
	fp := strings.ToLower(f.Fingerprint)

	if tokens, ok := serviceTokens[svc]; ok {
		corroborated := hasAny(fp, tokens) || hasAny(evidence, tokens)
		if httpBoundServices[svc] {
			if !corroborated {
				return false
			}
			if fpConflicts(fp, svc, tokens) {
				return false
			}
			return true
		}
		if corroborated {
			if looksLikeHTTP(fp) && !hasAny(fp, tokens) {
				return false
			}
			return true
		}
		if looksLikeHTTP(fp) {
			return false
		}
		if portMatches(svc, f.Port) && !looksLikeHTTP(evidence) {
			return true
		}
		return false
	}

	if isWeakOrUnauth(name, name+" "+f.Target) && looksLikeHTTP(fp) && httpBoundServices[svc] {
		return false
	}
	if fpConflictsHTTP(fp, svc, name) {
		return false
	}
	return true
}

func AcceptVuln(v model.Vuln, assetCtx string) bool {
	port := 0
	svc, banner, product := "", "", ""
	if assetCtx != "" {
		var ctx map[string]any
		if json.Unmarshal([]byte(assetCtx), &ctx) == nil {
			port = anyInt(ctx["port"])
			svc = anyString(ctx["service"])
			banner = anyString(ctx["banner"])
			product = anyString(ctx["product"])
		}
		if port == 0 {
			port = portFromContext(assetCtx)
		}
	}
	targets := ExtractTargets(v.Name, v.Description, v.Request, v.Response)
	if port == 0 {
		for _, t := range targets {
			if t.Port > 0 {
				port = t.Port
				break
			}
		}
	}
	fp := strings.TrimSpace(strings.Join([]string{svc, banner, product}, " "))
	claimed := normalizeService("", v.Name, firstTarget(targets), v.Description)
	return Accept(Finding{
		Name:        v.Name,
		Service:     claimed,
		Target:      firstTarget(targets),
		Port:        port,
		Evidence:    v.Response,
		Fingerprint: fp,
	})
}

func firstTarget(ts []Target) string {
	for _, t := range ts {
		if t.URL != "" {
			return t.URL
		}
		if t.Port > 0 && (t.IP != "" || t.Host != "") {
			host := t.IP
			if host == "" {
				host = t.Host
			}
			return host + ":" + strconv.Itoa(t.Port)
		}
	}
	if len(ts) > 0 {
		if ts[0].IP != "" {
			return ts[0].IP
		}
		return ts[0].Host
	}
	return ""
}

func normalizeService(explicit, name, target, evidence string) string {
	s := strings.ToLower(strings.TrimSpace(explicit))
	s = strings.TrimSpace(strings.Split(s, " ")[0])
	if s != "" && s != "unknown" && s != "http" && s != "https" && s != "ssl" {
		return aliases(s)
	}
	blob := strings.ToLower(name + " " + target + " " + evidence)
	for svc := range serviceTokens {
		if strings.Contains(blob, svc) {
			return svc
		}
	}
	for svc := range protocolPorts {
		if strings.Contains(blob, svc) {
			return svc
		}
	}
	return aliases(s)
}

func aliases(s string) string {
	switch s {
	case "postgresql", "postgres":
		return "postgres"
	case "mongo":
		return "mongodb"
	}
	return s
}

func hasServiceToken(svc, text string) bool {
	tokens, ok := serviceTokens[svc]
	if !ok {
		return svc != "" && strings.Contains(strings.ToLower(text), svc)
	}
	return hasAny(text, tokens)
}

func hasAny(text string, tokens []string) bool {
	t := strings.ToLower(text)
	for _, tok := range tokens {
		if tok != "" && strings.Contains(t, tok) {
			return true
		}
	}
	return false
}

func isWeakOrUnauth(name, evidence string) bool {
	blob := strings.ToLower(name + " " + evidence)
	keys := []string{
		"弱口令", "weak credential", "weak password", "weak credentials",
		"未授权", "unauthorized", "default password", "默认密码",
		"guest默认", "default cred",
	}
	return hasAny(blob, keys)
}

func genericHTTPSuccessOnly(evidence string) bool {
	e := strings.ToLower(evidence)
	if strings.Contains(e, "http 200") || strings.Contains(e, "status 200") || strings.Contains(e, "statuscode=200") || strings.Contains(e, "status_code=200") {
		// If the body/banner already names a service, it is not "generic".
		return true
	}
	if strings.TrimSpace(e) == "" {
		return true
	}
	return false
}

func looksLikeHTTP(text string) bool {
	t := strings.ToLower(text)
	if t == "" {
		return false
	}
	for _, tok := range []string{"http", "https", "nginx", "apache", "iis", "tomcat", "openresty", "caddy"} {
		if strings.Contains(t, tok) {
			return true
		}
	}
	return false
}

func portMatches(svc string, port int) bool {
	if port <= 0 {
		return false
	}
	for _, p := range protocolPorts[svc] {
		if p == port {
			return true
		}
	}
	return false
}

func fpConflicts(fp, svc string, tokens []string) bool {
	if fp == "" || hasAny(fp, tokens) {
		return false
	}
	// A clearly different service fingerprint (http, ssh, …) on this port.
	if looksLikeHTTP(fp) && httpBoundServices[svc] {
		return true
	}
	return false
}

func fpConflictsHTTP(fp, svc, name string) bool {
	if fp == "" || !looksLikeHTTP(fp) {
		return false
	}
	blob := strings.ToLower(name + " " + svc)
	for s := range httpBoundServices {
		if strings.Contains(blob, s) && !strings.Contains(strings.ToLower(fp), s) {
			return true
		}
	}
	return false
}

func anyString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	}
	return ""
}

func anyInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(t)
		return n
	}
	return 0
}
