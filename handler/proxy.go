package handler

import (
	"ElmoBeacon/db"
	"ElmoBeacon/model"
	"ElmoBeacon/request"

	"github.com/pkg/errors"
	"github.com/rs/zerolog/log"
)

// Setting 表中代理设置的键名。
const (
	settingKeyProxyMode = "proxy_mode"
	settingKeyProxyURL  = "proxy_url"
)

// ProxySettings 前端代理设置界面读写的数据结构。
type ProxySettings struct {
	Mode string `json:"mode"` // system | direct | custom
	URL  string `json:"url"`  // mode == custom 时的自定义代理地址
}

// GetProxySettings 返回当前代理设置（含运行中已生效的值）。
func (a *App) GetProxySettings() (*ProxySettings, error) {
	mode, customURL := request.CurrentProxyMode()
	return &ProxySettings{Mode: mode, URL: customURL}, nil
}

// SetProxySettings 校验、保存并立即应用代理设置。
func (a *App) SetProxySettings(mode, customURL string) error {
	if err := request.ConfigureProxy(mode, customURL); err != nil {
		if errors.Is(err, request.ErrInvalidProxyURL) {
			return errors.New("proxy.url.invalid")
		}
		return errors.New("proxy.mode.invalid")
	}

	if err := a.SetSetting(settingKeyProxyMode, mode); err != nil {
		return errors.New("proxy.save.failed")
	}
	if err := a.SetSetting(settingKeyProxyURL, customURL); err != nil {
		return errors.New("proxy.save.failed")
	}

	log.Info().Str("mode", mode).Msg("proxy settings updated")
	return nil
}

// LoadProxySettings 应用启动时从数据库恢复上次保存的代理设置。
// 设置缺失或非法时保持默认的"跟随系统代理"，不影响启动。
func LoadProxySettings() {
	mode, err := appSetting(settingKeyProxyMode)
	if err != nil {
		return
	}
	customURL, _ := appSetting(settingKeyProxyURL)
	if err := request.ConfigureProxy(mode, customURL); err != nil {
		log.Warn().Err(err).Str("mode", mode).Msg("invalid saved proxy settings, fallback to system proxy")
	}
}

// appSetting 读取 Setting 表的独立入口，避免依赖 App 实例。
func appSetting(key string) (string, error) {
	setting := model.Setting{Key: key}
	_, err := db.Engine.Get(&setting)
	if err != nil {
		log.Error().Err(err).Str("key", key).Msg("failed to load setting from db")
		return "", err
	}
	return setting.Value, nil
}
