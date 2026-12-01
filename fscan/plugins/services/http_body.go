package services

import (
	"io"
	"strings"
)

const maxServiceHTTPBodyBytes = 2 << 20

func readServiceHTTPBody(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, maxServiceHTTPBodyBytes))
}

// httpBodyIdentifiesService reports whether an HTTP body clearly names the
// service under test. A generic 200 OK / empty body is not enough.
func httpBodyIdentifiesService(body []byte, service string) bool {
	token := strings.ToLower(strings.TrimSpace(service))
	if token == "" || len(body) == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(string(body)), token)
}
