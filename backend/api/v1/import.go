package v1

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ImportHandler turns third-party scan results into asset-center rows and can
// dispatch a follow-up scan over the parsed targets.
type ImportHandler struct {
	db  *gorm.DB
	pub *node.Publisher
}

func NewImportHandler(db *gorm.DB, pub *node.Publisher) *ImportHandler {
	return &ImportHandler{db: db, pub: pub}
}

func (h *ImportHandler) RegisterRoutes(r gin.IRouter) {
	r.POST("/import", h.Import)
}

const maxImportAssets = 20000

type importReq struct {
	Text      string   `json:"text"`
	Format    string   `json:"format"`
	ProjectID *uint    `json:"project_id"`
	Scan      bool     `json:"scan"`
	TaskName  string   `json:"task_name"`
	Ports     string   `json:"ports"`
	Engines   []string `json:"engines"`
}

type parsedHost struct {
	IP     string
	Domain string
	Port   int
}

var (
	reIPv4Port   = regexp.MustCompile(`\b((?:\d{1,3}\.){3}\d{1,3}):(\d{1,5})\b`)
	reIPv4       = regexp.MustCompile(`\b((?:\d{1,3}\.){3}\d{1,3})\b`)
	reURL        = regexp.MustCompile(`(?i)\bhttps?://[^\s,;"'<>)]+`)
	reDomainPort = regexp.MustCompile(`(?i)\b((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,}):(\d{1,5})\b`)
	reDomain     = regexp.MustCompile(`(?i)\b((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,})\b`)
)

// detectFormat guesses the paste format.
func detectFormat(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "<nmaprun") || strings.Contains(trimmed, "<nmaprun") {
		return "nmap"
	}
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") && strings.Contains(line, "\"template-id\"") {
			return "nuclei"
		}
	}
	if strings.Contains(trimmed, "[+]") || strings.Contains(trimmed, "[*]") {
		return "fscan"
	}
	return "lines"
}

func validIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil
}

func validDomain(s string) bool {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if len(s) < 4 || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	return reDomain.MatchString(s)
}

func addHost(out *[]parsedHost, seen map[string]bool, ip, domain string, port int) {
	if len(*out) >= maxImportAssets {
		return
	}
	ip = strings.TrimSpace(ip)
	domain = strings.ToLower(strings.TrimSpace(domain))
	if port < 0 || port > 65535 {
		port = 0
	}
	if ip != "" && !validIPv4(ip) {
		ip = ""
	}
	if domain != "" && !validDomain(domain) {
		domain = ""
	}
	if ip == "" && domain == "" {
		return
	}
	if ip == "" && domain != "" {
		// A domain-only row keeps the domain; the resolver runs during the scan.
	}
	key := fmt.Sprintf("%s|%s|%d", ip, domain, port)
	if seen[key] {
		return
	}
	seen[key] = true
	*out = append(*out, parsedHost{IP: ip, Domain: domain, Port: port})
}

func parseLines(text string) []parsedHost {
	var out []parsedHost
	seen := map[string]bool{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, m := range reURL.FindAllString(line, -1) {
			if u, err := url.Parse(m); err == nil && u.Hostname() != "" {
				port := 0
				if p := u.Port(); p != "" {
					port, _ = strconv.Atoi(p)
				} else if strings.EqualFold(u.Scheme, "https") {
					port = 443
				} else {
					port = 80
				}
				host := u.Hostname()
				if net.ParseIP(host) != nil {
					addHost(&out, seen, host, "", port)
				} else {
					addHost(&out, seen, "", host, port)
				}
			}
		}
		for _, m := range reIPv4Port.FindAllStringSubmatch(line, -1) {
			addHost(&out, seen, m[1], "", atoiSafe(m[2]))
		}
		for _, m := range reDomainPort.FindAllStringSubmatch(line, -1) {
			addHost(&out, seen, "", m[1], atoiSafe(m[2]))
		}
		for _, m := range reIPv4.FindAllStringSubmatch(line, -1) {
			// Skip IPs already captured with a port.
			if strings.Contains(line, m[1]+":") {
				continue
			}
			addHost(&out, seen, m[1], "", 0)
		}
		// Bare domains, but only short lines so prose URLs do not explode.
		if len(line) <= 200 && !strings.Contains(line, "://") {
			for _, m := range reDomain.FindAllStringSubmatch(line, -1) {
				cand := strings.ToLower(m[1])
				if strings.HasSuffix(cand, ".png") || strings.HasSuffix(cand, ".js") || strings.HasSuffix(cand, ".css") || strings.HasSuffix(cand, ".json") {
					continue
				}
				addHost(&out, seen, "", cand, 0)
			}
		}
	}
	return out
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

type nucleiLine struct {
	TemplateID string `json:"template-id"`
	MatchedAt  string `json:"matched-at"`
	Host       string `json:"host"`
}

func parseNuclei(text string) []parsedHost {
	var out []parsedHost
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var nl nucleiLine
		if json.Unmarshal([]byte(line), &nl) != nil {
			continue
		}
		target := nl.MatchedAt
		if target == "" {
			target = nl.Host
		}
		if target == "" {
			continue
		}
		u, err := url.Parse(target)
		if err != nil || u.Hostname() == "" {
			continue
		}
		port := 0
		if p := u.Port(); p != "" {
			port = atoiSafe(p)
		} else if strings.EqualFold(u.Scheme, "https") {
			port = 443
		} else {
			port = 80
		}
		host := u.Hostname()
		if net.ParseIP(host) != nil {
			addHost(&out, seen, host, "", port)
		} else {
			addHost(&out, seen, "", host, port)
		}
	}
	return out
}

type nmapAddress struct {
	Addr   string `xml:"addr,attr"`
	AddrTy string `xml:"addrtype,attr"`
}
type nmapPortState struct {
	State string `xml:"state,attr"`
}
type nmapPort struct {
	Protocol string        `xml:"protocol,attr"`
	PortID   string        `xml:"portid,attr"`
	State    nmapPortState `xml:"state"`
}
type nmapPorts struct {
	Ports []nmapPort `xml:"port"`
}
type nmapHost struct {
	Addresses []nmapAddress `xml:"address"`
	Ports     nmapPorts     `xml:"ports"`
}
type nmapRun struct {
	Hosts []nmapHost `xml:"host"`
}

func parseNmap(text string) []parsedHost {
	var doc nmapRun
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		return nil
	}
	var out []parsedHost
	seen := map[string]bool{}
	for _, h := range doc.Hosts {
		ip := ""
		for _, a := range h.Addresses {
			if a.AddrTy == "ipv4" && validIPv4(a.Addr) {
				ip = a.Addr
				break
			}
			if ip == "" && validIPv4(a.Addr) {
				ip = a.Addr
			}
		}
		if ip == "" {
			continue
		}
		for _, p := range h.Ports.Ports {
			if !strings.EqualFold(p.State.State, "open") {
				continue
			}
			addHost(&out, seen, ip, "", atoiSafe(p.PortID))
		}
	}
	return out
}

// parseImport turns pasted results into hosts. It returns parse warnings.
func parseImport(text, format string) ([]parsedHost, string, []string) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" || f == "auto" {
		f = detectFormat(text)
	}
	var out []parsedHost
	var warns []string
	switch f {
	case "nuclei":
		out = parseNuclei(text)
	case "nmap":
		out = parseNmap(text)
		if len(out) == 0 {
			warns = append(warns, "no open ports found in the nmap XML; parsed as plain lines instead")
			out = parseLines(text)
		}
	case "fscan", "lines":
		out = parseLines(text)
	default:
		return nil, f, []string{"unknown format " + format}
	}
	if len(out) >= maxImportAssets {
		warns = append(warns, fmt.Sprintf("the import was truncated to the first %d rows", maxImportAssets))
	}
	return out, f, warns
}

func (h *ImportHandler) Import(c *gin.Context) {
	var req importReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Paste the scan result text to import"})
		return
	}
	items, format, warns := parseImport(req.Text, req.Format)
	if len(items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No IP / domain found in the text", "warnings": warns})
		return
	}
	if req.ProjectID != nil && !auth.CanAccessProject(c, *req.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	name := strings.TrimSpace(req.TaskName)
	if name == "" {
		name = "结果导入 " + time.Now().Format("2006-01-02 15:04")
	}
	rows := make([]node.ImportAsset, 0, len(items))
	for _, it := range items {
		rows = append(rows, node.ImportAsset{IP: it.IP, Domain: it.Domain, Port: it.Port, Source: format})
	}
	taskID, created, dup, skipped, err := node.RecordImportedAssets(h.db, name, req.ProjectID, format, rows)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Import failed"})
		return
	}
	resp := gin.H{"task_id": taskID, "parsed": len(items), "created": created, "duplicate": dup, "domain_only_skipped": skipped, "format": format, "warnings": warns}
	if skipped > 0 {
		resp["warnings"] = append(warns, fmt.Sprintf("%d domain-only rows were skipped: the asset center stores IP-backed assets; use the rescan to resolve them", skipped))
	}

	if req.Scan {
		uniq := map[string]bool{}
		var tgts []string
		for _, it := range items {
			t := ""
			if it.IP != "" && it.Port > 0 {
				t = net.JoinHostPort(it.IP, strconv.Itoa(it.Port))
			} else if it.Domain != "" && it.Port > 0 {
				t = net.JoinHostPort(it.Domain, strconv.Itoa(it.Port))
			} else if it.Domain != "" {
				t = it.Domain
			} else {
				t = it.IP
			}
			if t != "" && !uniq[t] {
				uniq[t] = true
				tgts = append(tgts, t)
			}
		}
		engineJoined, engineList, err := scanengine.Normalize("", req.Engines)
		if err != nil {
			resp["scan_error"] = err.Error()
			c.JSON(http.StatusOK, resp)
			return
		}
		tr := node.TaskRequest{
			Name:      name + " 扫描",
			Targets:   tgts,
			Ports:     req.Ports,
			ProjectID: req.ProjectID,
			Engine:    engineJoined,
			Engines:   engineList,
		}
		if h.pub == nil {
			resp["scan_error"] = "scan dispatcher unavailable"
			c.JSON(http.StatusOK, resp)
			return
		}
		scanTask, err := h.pub.CreateTask(&tr)
		if err != nil {
			resp["scan_error"] = err.Error()
		} else {
			resp["scan_task_id"] = scanTask.ID
			resp["scan_status"] = scanTask.Status
		}
	}
	c.JSON(http.StatusOK, resp)
}
