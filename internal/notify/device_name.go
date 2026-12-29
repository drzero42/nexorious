package notify

import "strings"

// deviceName names a browser from its User-Agent, as "<browser> on <system>"
// (e.g. "Firefox on Linux"). A part it cannot tell is left out; with neither,
// it is "Browser". The user can rename the channel.
func deviceName(userAgent string) string {
	browser := uaBrowser(userAgent)
	system := uaSystem(userAgent)
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return "Browser on " + system
	}
	return "Browser"
}

// uaBrowser returns the browser a User-Agent names. Order matters: Edge and
// Opera also claim Chrome, and Chrome claims Safari.
func uaBrowser(ua string) string {
	for _, b := range []struct{ token, name string }{
		{"Edg/", "Edge"},
		{"EdgA/", "Edge"},
		{"EdgiOS/", "Edge"},
		{"OPR/", "Opera"},
		{"SamsungBrowser/", "Samsung Internet"},
		{"Firefox/", "Firefox"},
		{"FxiOS/", "Firefox"},
		{"Chromium/", "Chromium"},
		{"Chrome/", "Chrome"},
		{"CriOS/", "Chrome"},
		{"Safari/", "Safari"},
	} {
		if strings.Contains(ua, b.token) {
			return b.name
		}
	}
	return ""
}

// uaSystem returns the operating system a User-Agent names. Android before
// Linux, which Android's User-Agent also names; iPhone and iPad before macOS,
// whose "Mac OS X" theirs also contain.
func uaSystem(ua string) string {
	for _, s := range []struct{ token, name string }{
		{"Android", "Android"},
		{"iPhone", "iPhone"},
		{"iPad", "iPad"},
		{"CrOS", "ChromeOS"},
		{"Windows", "Windows"},
		{"Macintosh", "macOS"},
		{"Mac OS X", "macOS"},
		{"Linux", "Linux"},
	} {
		if strings.Contains(ua, s.token) {
			return s.name
		}
	}
	return ""
}
