package scanner

import (
	"net"
	"strconv"
	"strings"
	"time"
)

func detectSSHService(ip string, port int, timeout time.Duration) (isSSH bool, banner string) {
	address := net.JoinHostPort(ip, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return false, ""
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err == nil {
		resp := string(buf[:n])
		if strings.HasPrefix(resp, "SSH-") {
			return true, strings.TrimSpace(resp)
		}
	}
	return false, ""
}
