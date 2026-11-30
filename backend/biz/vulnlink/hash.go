package vulnlink

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
)

// AssetHash matches scanner/utils.GenerateHash: MD5 of "host:port".
func AssetHash(host string, port int) string {
	sum := md5.Sum([]byte(fmt.Sprintf("%s:%d", host, port)))
	return hex.EncodeToString(sum[:])
}
