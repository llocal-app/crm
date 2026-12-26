package push

import (
	"net/url"
	"slices"
	"strings"
)

// Notice is what somebody is told with the app closed. A later one of a topic takes the place of the one before it.
type Notice struct {
	Topic       string // what it is about, as channel:12
	Title, Body string
	Page        string // the app's own, which it opens
	Ask         string // where the browser asks for {title, body} as the person, in place of these: an address under /api/
}

// makers are where the browsers' makers take pushes, and nothing is sent anywhere else: the address comes from a page.
var makers = []string{"fcm.googleapis.com", "jmt17.google.com", "updates.push.services.mozilla.com", "web.push.apple.com", "notify.windows.com"}

func Known(address string) bool {
	at, err := url.Parse(address)
	return err == nil && at.Scheme == "https" && at.Host == at.Hostname() && at.User == nil && len(address) < 2000 &&
		slices.ContainsFunc(makers, func(maker string) bool { return at.Host == maker || strings.HasSuffix(at.Host, "."+maker) })
}

// Silent is whether a browser there may be told something and show nothing. Apple's end the subscription of one that does.
func Silent(address string) bool { return !strings.HasPrefix(address, "https://web.push.apple.com/") }
