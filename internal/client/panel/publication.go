package panel

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
)

type Endpoint struct {
	Host string
	Port int
}
type Publication map[int]Endpoint

var publicLabel = regexp.MustCompile(`^[\pL\pN][\pL\pN ._()-]{0,63}$`)
var dnsLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func publicHost(h string) bool {
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	if strings.Trim(h, "0123456789.") == "" || strings.HasSuffix(h, ".local") || len(h) > 253 || !strings.Contains(h, ".") || strings.HasSuffix(h, ".localhost") {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if !dnsLabel.MatchString(l) {
			return false
		}
	}
	return true
}
func ParsePublication(raw string) (Publication, error) {
	p := Publication{}
	invalid := errors.New("MASTER_TARGETS requires distinct master-id=public-host:port entries separated by commas")
	for _, entry := range strings.Split(raw, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(entry), "=")
		id, e := strconv.Atoi(k)
		h, port, err := net.SplitHostPort(v)
		n, bad := strconv.Atoi(port)
		if !ok || e != nil || id <= 0 || strconv.Itoa(id) != k || p[id].Host != "" || err != nil || !publicHost(h) || bad != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return nil, invalid
		}
		for _, prior := range p {
			if prior == (Endpoint{h, n}) {
				return nil, invalid
			}
		}
		p[id] = Endpoint{h, n}
	}
	return p, nil
}
func validReality(key string, names, short []string) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(key)
	if err != nil || len(b) != 32 {
		return false
	}
	for _, n := range names {
		if !publicHost(n) {
			return false
		}
	}
	for _, s := range short {
		if b, err := hex.DecodeString(s); err != nil || len(b) == 0 || len(b) > 8 {
			return false
		}
	}
	return true
}
