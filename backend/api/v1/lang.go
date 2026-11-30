package v1

import (
	"strings"

	"github.com/gin-gonic/gin"
)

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
