// Package managed connects the full application updater to the active local
// proxy. The standalone desktop client has no local proxy to start or inspect.
package managed

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"github.com/arthurpanhku/Warden/internal/appupdate"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/arthurpanhku/Warden/internal/managedproxy"
)

func Updater() appupdate.Updater { return appupdate.Updater{OpenManaged: managedClient} }

func managedClient(ctx context.Context, configPath string) (*http.Transport, error) {
	cfg, err := warden.Load(configPath)
	if err != nil {
		return nil, errors.New("MarchWarden 所选代理尚未配置")
	}
	profile := filepath.Dir(configPath)
	p, err := managedproxy.Applied(profile, cfg.ProxyURL, cfg.ProxyRevision)
	if err != nil {
		return nil, &appupdate.ProxyUnavailableError{Message: "MarchWarden 所选代理尚未应用"}
	}
	if !managedproxy.Running(ctx, profile, p) {
		return nil, &appupdate.ProxyUnavailableError{Message: "MarchWarden 所选代理未运行"}
	}
	egress, err := warden.NewEgress(cfg)
	if err != nil {
		return nil, errors.New("更新代理配置无效")
	}
	return &http.Transport{Proxy: nil, DialContext: egress.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: 10 * time.Second}, nil
}
