package v1

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// reqLang returns the UI language of a request: ?lang= first, then the X-Lang
// header set by the frontend, then Accept-Language. Result is "en" or "zh".
func reqLang(c *gin.Context) string {
	for _, v := range []string{c.Query("lang"), c.GetHeader("X-Lang"), c.GetHeader("Accept-Language")} {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "en") {
			return "en"
		}
		if strings.HasPrefix(v, "zh") {
			return "zh"
		}
	}
	return "zh"
}
