package engine

import (
	"regexp"
	"strings"
)

var aside = []*regexp.Regexp{regexp.MustCompile(`"(?:[^"\\]|\\.)*"`), regexp.MustCompile(`\([^()]*\)`)}

// Vouched reads the Authentication-Results its own server put on a message: whether the domain it
// says it is from sent it, by DMARC, or where that domain has none, by SPF or DKIM for that same domain.
func vouched(results, from, server string) bool {
	results = strings.ToLower(results)
	for _, a := range aside {
		results = a.ReplaceAllString(results, "")
	}
	parts := strings.Split(results, ";")
	if server != "" && strings.TrimSpace(parts[0]) != server {
		return false
	}
	_, domain, _ := strings.Cut(from, "@")
	passed := false
	for _, part := range parts {
		said := map[string]string{}
		for _, f := range strings.Fields(part) {
			k, v, _ := strings.Cut(f, "=")
			said[k] = v[strings.LastIndex(v, "@")+1:]
		}
		if said["dmarc"] != "" && said["dmarc"] != "none" {
			return (said["dmarc"] == "pass" || said["dmarc"] == "bestguesspass") && said["header.from"] == domain
		}
		passed = passed || domain != "" && (said["spf"] == "pass" && said["smtp.mailfrom"] == domain || said["dkim"] == "pass" && (said["header.d"] == domain || said["header.i"] == domain))
	}
	return passed
}
