package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

type HTTPSecurityConfig struct {
	Origins        []string
	TrustedProxies []netip.Prefix
}

func LoadHTTPSecurityConfig(environment string) (HTTPSecurityConfig, error) {
	var c HTTPSecurityConfig
	defaults := ""
	if environment == "development" {
		defaults = "http://localhost:4200,http://localhost:8100,capacitor://localhost,https://localhost"
	}
	for _, v := range strings.Split(getEnv("HTTP_ALLOWED_ORIGINS", defaults), ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		u, e := url.Parse(v)
		if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "capacitor") {
			return c, fmt.Errorf("invalid HTTP_ALLOWED_ORIGINS")
		}
		if environment != "development" && u.Scheme == "http" {
			return c, fmt.Errorf("HTTP origin requires development mode")
		}
		c.Origins = append(c.Origins, v)
	}
	for _, v := range strings.Split(getEnv("HTTP_TRUSTED_PROXIES", ""), ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		p, e := netip.ParsePrefix(v)
		if e != nil || p.Bits() == 0 {
			return c, fmt.Errorf("invalid HTTP_TRUSTED_PROXIES")
		}
		c.TrustedProxies = append(c.TrustedProxies, p.Masked())
	}
	return c, nil
}
