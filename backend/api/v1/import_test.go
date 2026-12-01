package v1

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseLines(t *testing.T) {
	text := `# comment
1.2.3.4
1.2.3.4:8080
https://example.com/path
http://5.6.7.8:9000/a
sub.example.com:8443
plain.example.org
not_a_domain
999.999.1.1:80
10.0.0.1:99999
`
	out := parseLines(text)
	byKey := map[string]parsedHost{}
	for _, h := range out {
		byKey[h.IP+"|"+h.Domain+"|"+itoa(h.Port)] = h
	}
	expect := []string{
		"1.2.3.4||0",
		"1.2.3.4||8080",
		"|example.com|443",
		"5.6.7.8||9000",
		"|sub.example.com|8443",
		"|plain.example.org|0",
	}
	for _, k := range expect {
		if _, ok := byKey[k]; !ok {
			t.Fatalf("missing %s in %v", k, out)
		}
	}
	if _, ok := byKey["999.999.1.1||80"]; ok {
		t.Fatal("invalid IP must be dropped")
	}
	if _, ok := byKey["10.0.0.1||99999"]; ok {
		t.Fatal("invalid port must be dropped")
	}
}

func itoa(n int) string {
	return strings.TrimSpace(strings.Join([]string{}, "")) + fmtInt(n)
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestParseNuclei(t *testing.T) {
	text := `{"template-id":"x","info":{"name":"X","severity":"high"},"matched-at":"http://1.2.3.4:8080/admin","host":"1.2.3.4"}
{"template-id":"y","info":{"name":"Y","severity":"low"},"matched-at":"https://sub.example.com/","host":"sub.example.com"}
not json
`
	out := parseNuclei(text)
	if len(out) != 2 {
		t.Fatalf("out=%v", out)
	}
	found8080, found443 := false, false
	for _, h := range out {
		if h.IP == "1.2.3.4" && h.Port == 8080 {
			found8080 = true
		}
		if h.Domain == "sub.example.com" && h.Port == 443 {
			found443 = true
		}
	}
	if !found8080 || !found443 {
		t.Fatalf("ports wrong: %v", out)
	}
}

func TestParseNmap(t *testing.T) {
	xmlText := `<?xml version="1.0"?>
<nmaprun>
 <host><address addr="10.1.1.1" addrtype="ipv4"/>
  <ports>
   <port protocol="tcp" portid="22"><state state="open"/></port>
   <port protocol="tcp" portid="80"><state state="open"/></port>
   <port protocol="tcp" portid="443"><state state="closed"/></port>
  </ports>
 </host>
</nmaprun>`
	out := parseNmap(xmlText)
	if len(out) != 2 {
		t.Fatalf("out=%v", out)
	}
	ports := map[int]bool{}
	for _, h := range out {
		if h.IP != "10.1.1.1" {
			t.Fatalf("ip=%q", h.IP)
		}
		ports[h.Port] = true
	}
	if !ports[22] || !ports[80] || ports[443] {
		t.Fatalf("ports=%v", ports)
	}
}

func TestDetectFormat(t *testing.T) {
	if detectFormat("<nmaprun scanner=\"nmap\">") != "nmap" {
		t.Fatal("nmap xml must be detected")
	}
	if detectFormat("{\"template-id\":\"a\"}") != "nuclei" {
		t.Fatal("nuclei jsonl must be detected")
	}
	if detectFormat("[+] Mysql 1.2.3.4:3306:root") != "fscan" {
		t.Fatal("fscan output must be detected")
	}
	if detectFormat("1.2.3.4:80") != "lines" {
		t.Fatal("plain lines must be detected")
	}
}

func TestParseImportWarnsOnTruncation(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxImportAssets+10; i++ {
		b.WriteString(fmt.Sprintf("10.%d.%d.%d\n", (i/65536)%256, (i/256)%256, i%256))
	}
	out, _, warns := parseImport(b.String(), "lines")
	if len(out) != maxImportAssets {
		t.Fatalf("out=%d", len(out))
	}
	if len(warns) == 0 {
		t.Fatal("truncation must be reported")
	}
}
