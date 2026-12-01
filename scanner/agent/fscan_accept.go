package agent

import "strings"

// acceptFscanFinding decides whether a bundled fscan finding should be
// forwarded to the platform. Service-specific weak-credential and
// unauthenticated-access hits require corroborating evidence (a matching
// banner, product, fingerprint, or identifying response). Generic HTTP 200
// or an empty body is not enough. This does not add payloads or new checks.
func acceptFscanFinding(name, service, target string, port int, evidence, fingerprint string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	svc := strings.ToLower(strings.TrimSpace(service))
	if svc == "" {
		blob := strings.ToLower(name + " " + target + " " + evidence)
		for _, token := range []string{"rabbitmq", "neo4j", "elasticsearch", "activemq", "ssh", "redis", "mongodb"} {
			if strings.Contains(blob, token) {
				svc = token
				break
			}
		}
	}
	ev := strings.ToLower(evidence)
	fp := strings.ToLower(fingerprint)
	httpish := containsAny(fp, "http", "https", "nginx", "apache", "iis", "tomcat", "openresty", "caddy") ||
		containsAny(ev, "http 200", "status 200")
	weak := containsAny(ev, "弱口令", "weak credential", "weak password", "未授权", "unauthorized", "默认密码", "default password", "guest默认")

	needsBody := map[string][]string{
		"rabbitmq":      {"rabbitmq", "amqp"},
		"neo4j":         {"neo4j"},
		"elasticsearch": {"elasticsearch", "lucene"},
		"activemq":      {"activemq", "jolokia"},
	}
	if tokens, ok := needsBody[svc]; ok {
		if containsAny(ev, tokens...) || containsAny(fp, tokens...) {
			if httpish && !containsAny(fp, tokens...) && !containsAny(ev, tokens...) {
				return false
			}
			return true
		}
		return false
	}
	if weak && httpish && svc != "" && svc != "http" && svc != "https" && needsBody[svc] == nil {
		if _, special := needsBody[svc]; special {
			return false
		}
	}
	if weak && httpish && (svc == "rabbitmq" || svc == "neo4j" || svc == "elasticsearch") {
		return false
	}
	return true
}
