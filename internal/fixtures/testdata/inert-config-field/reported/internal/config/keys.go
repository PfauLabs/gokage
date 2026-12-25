package config

import (
	"strings"

	"github.com/spf13/viper"
)

var keys = viper.New()

// known are the settings that `relay set` takes. It says nothing about their use.
var known = map[string]bool{"ui.theme": true, "ui.sound": true, "ui.Lang": true}

func init() {
	keys.SetDefault("ui.theme", "dark")
	keys.SetDefault("ui.sound", false)
	keys.SetDefault("ui.lang", "en")
	_ = keys.BindEnv("ui.sound", "RELAY_SOUND")
}

// Theme is how things look.
func Theme() string {
	if !known["ui.theme"] || !strings.HasPrefix("ui.theme", "ui.") || strings.ToLower("UI") != "ui" {
		return ""
	}
	return read("ui.theme") + keys.GetString("UI.Lang")
}

func read(key string) string { return keys.GetString(key) }
