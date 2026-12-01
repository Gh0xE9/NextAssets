package scanner

import (
	"log"
	"regexp"
	"strings"
	"sync"

	"net/http"
)

// FPRule mirrors the fingerprint_rules payload built by the platform. JSON
// tags must stay in sync with backend/biz/fingerprint.Wire.
type FPRule struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category,omitempty"`
	Header    string `json:"header,omitempty"`
	HeaderRe  string `json:"header_re,omitempty"`
	BodyRe    string `json:"body_re,omitempty"`
	TitleRe   string `json:"title_re,omitempty"`
	IconHash  string `json:"icon_hash,omitempty"`
	VersionRe string `json:"version_re,omitempty"`
}

type compiledFP struct {
	rule     FPRule
	headerRe *regexp.Regexp
	bodyRe   *regexp.Regexp
	titleRe  *regexp.Regexp
	verRe    *regexp.Regexp
	icons    map[string]bool
}

func (c *compiledFP) match(h http.Header, body, title, icon string) (component, bool) {
	r := c.rule
	if r.Header != "" {
		v := h.Get(r.Header)
		if v == "" || c.headerRe == nil || !c.headerRe.MatchString(v) {
			return component{}, false
		}
	}
	if c.bodyRe != nil && !c.bodyRe.MatchString(body) {
		return component{}, false
	}
	if c.titleRe != nil && !c.titleRe.MatchString(title) {
		return component{}, false
	}
	if c.icons != nil {
		if icon == "" || !c.icons[strings.ToLower(icon)] {
			return component{}, false
		}
	}
	ver := ""
	if c.verRe != nil {
		src := body
		if r.Header != "" {
			src = h.Get(r.Header)
		}
		if src == "" {
			src = title
		}
		if m := c.verRe.FindStringSubmatch(src); len(m) > 1 {
			ver = m[1]
		}
	}
	return component{Name: r.Name, Version: ver, Icon: r.Category}, true
}

var (
	fpMu      sync.RWMutex
	customFP  []*compiledFP
	fpReplace bool
)

// SetFingerprintRules installs the rules carried by the current task. When
// replace is true the engine drops its built-in rules and uses exactly this
// set; otherwise the custom rules are applied in addition.
func SetFingerprintRules(rules []FPRule, replace bool) {
	compiled := make([]*compiledFP, 0, len(rules))
	for _, r := range rules {
		c := &compiledFP{rule: r, icons: map[string]bool{}}
		ok := false
		if r.HeaderRe != "" {
			if re, err := regexp.Compile(r.HeaderRe); err == nil {
				c.headerRe = re
				ok = true
			} else {
				log.Printf("[fingerprint] rule %s has an invalid header_re: %v", r.Name, err)
			}
		}
		if r.BodyRe != "" {
			if re, err := regexp.Compile(r.BodyRe); err == nil {
				c.bodyRe = re
				ok = true
			} else {
				log.Printf("[fingerprint] rule %s has an invalid body_re: %v", r.Name, err)
			}
		}
		if r.TitleRe != "" {
			if re, err := regexp.Compile(r.TitleRe); err == nil {
				c.titleRe = re
				ok = true
			} else {
				log.Printf("[fingerprint] rule %s has an invalid title_re: %v", r.Name, err)
			}
		}
		if r.IconHash != "" {
			for _, h := range strings.Split(r.IconHash, ",") {
				if s := strings.ToLower(strings.TrimSpace(h)); s != "" {
					c.icons[s] = true
					ok = true
				}
			}
		}
		if !ok {
			log.Printf("[fingerprint] rule %s has no usable pattern; skipped", r.Name)
			continue
		}
		if r.VersionRe != "" {
			if re, err := regexp.Compile(r.VersionRe); err == nil {
				c.verRe = re
			}
		}
		compiled = append(compiled, c)
	}
	fpMu.Lock()
	customFP = compiled
	fpReplace = replace
	fpMu.Unlock()
}

// CustomRuleCount reports how many custom rules are installed (for logs).
func CustomRuleCount() int {
	fpMu.RLock()
	defer fpMu.RUnlock()
	return len(customFP)
}

// FingerprintReplacing reports whether custom rules replace the built-ins.
func FingerprintReplacing() bool {
	fpMu.RLock()
	defer fpMu.RUnlock()
	return fpReplace
}
