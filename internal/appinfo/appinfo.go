package appinfo

// Version is overridden at build time via -ldflags for release builds.
var Version = "0.5.0"

func Name() string {
	if Dev {
		return "Fettle Dev"
	}
	return "Fettle"
}

func BundleID() string {
	if Dev {
		return "dev.iyazerski.fettle.dev"
	}
	return "dev.iyazerski.fettle"
}

func DefaultShortcut() string {
	if Dev {
		return "Ctrl+Alt+Shift+E"
	}
	return "Ctrl+Alt+E"
}
