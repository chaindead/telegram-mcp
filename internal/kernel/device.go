package kernel

import (
	"runtime"
	"strings"

	"github.com/gotd/td/telegram"
)

// Version is the app version shown in Telegram's device list.
var Version = "dev"

// DeviceConfig names this client honestly in Settings → Devices
// instead of gotd's defaults (Go version / GOOS).
func DeviceConfig() telegram.DeviceConfig {
	system := runtime.GOOS
	if system != "" {
		system = strings.ToUpper(system[:1]) + system[1:]
	}

	return telegram.DeviceConfig{
		DeviceModel:   "telegram-mcp",
		SystemVersion: system,
		AppVersion:    Version,
	}
}
