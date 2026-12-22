package bungie

import (
	"fmt"
	"net/http"
	"raidhub/lib/env"
	"time"
)

var (
	PGCRClient *BungieClient
	Client     *BungieClient
)

func init() {
	clientLogger.Info("BUNGIE_CLIENT_INITIALIZED", map[string]any{
		"host": env.ZeusHost,
		"port": env.ZeusPort,
	})
	httpClient := &http.Client{
		Timeout: 15 * time.Second,
	}
	zeusURL := fmt.Sprintf("%s:%s", env.ZeusHost, env.ZeusPort)
	Client = &BungieClient{
		scheme:     "http",
		httpClient: httpClient,
		host:       zeusURL,
		apiKey:     env.BungieAPIKey,
	}
	PGCRClient = &BungieClient{
		scheme:     "http",
		httpClient: httpClient,
		host:       zeusURL,
		apiKey:     env.BungieAPIKey,
	}
}

// SetPriority tags every request this process sends through Zeus with a priority class (see lib/web/zeus).
// Call it once at startup, before any requests: Atlas uses zeus.PriorityRealtime.
func SetPriority(priority string) {
	Client.priority = priority
	PGCRClient.priority = priority
}
