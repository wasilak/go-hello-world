package main

import (
	"context"
	"strings"

	"github.com/wasilak/cachego"
	cachecfg "github.com/wasilak/cachego/config"
)

// defaultRedactKeys lists attribute keys whose log values are hidden (loggergo RedactKeys).
const defaultRedactKeys = "authorization,cookie,set-cookie,proxy-authorization,password,token,api_key"

// redactKeys turns the -log-redact-keys flag into the loggergo list: trimmed, lower case, no blanks.
func redactKeys(csv string) []string {
	var keys []string
	for _, key := range strings.Split(csv, ",") {
		if key = strings.ToLower(strings.TrimSpace(key)); key != "" {
			keys = append(keys, key)
		}
	}

	return keys
}

// newCache builds the optional cache for the /cache demo route. An empty type means disabled.
func newCache(ctx context.Context, cacheType, address, ttl string) (cachego.CacheInterface, error) {
	if cacheType == "" {
		return nil, nil
	}

	return cachego.New(ctx, cachecfg.Config{Type: cacheType, RedisHost: address, Expiration: ttl})
}
