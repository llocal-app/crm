package engine

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// How two values are compared, once each is reduced to what it means: the normalised forms a
// rule keeps of a record, and nothing else, are what a check looks up.

// hows are the ways a rule compares, by the types of field each takes.
var hows = map[string][]string{
	"email":   {"email", "text"},
	"phone":   {"phone", "text"},
	"domain":  {"url", "email", "text"},
	"name":    {"text", "formula"},
	"company": {"text", "formula"},
	"exact":   {"text", "email", "phone", "url", "picklist", "lookup", "number", "date", "auto_number"},
}

// normal is a value as a rule compares it, or "" for one that says nothing.
func Normal(how string, v any) string {
	if v == nil {
		return ""
	}
	switch how {
	case "email":
		return normalEmail(fmt.Sprint(v))
	case "phone":
		return NormalPhone(fmt.Sprint(v))
	case "domain":
		return NormalDomain(fmt.Sprint(v))
	case "name":
		return NormalName(fmt.Sprint(v), false)
	case "company":
		return NormalName(fmt.Sprint(v), true)
	}
	return strings.Join(strings.Fields(strings.ToLower(fmt.Sprint(v))), " ")
}

// shared are the parts before the @ of an address that a team, a role or a machine answers:
// two people writing from one of them are not one person.
var shared = []string{"info", "sales", "support", "help", "hello", "contact", "admin", "office", "team", "billing", "accounts", "accounting",
	"enquiries", "inquiries", "marketing", "hr", "jobs", "careers", "webmaster", "postmaster", "hostmaster", "abuse", "mailer-daemon",
	"service", "services", "orders", "press", "media", "news", "newsletter", "notifications", "noreply", "no-reply", "donotreply",
	"do-not-reply", "reception", "frontdesk", "mail", "email", "general", "feedback", "security", "privacy", "legal", "finance", "ops"}

// FreeMail says anyone can have an address at a domain, so it says nothing of a company.
func FreeMail(domain string) bool { return slices.Contains(FreeMailDomains, strings.ToLower(domain)) }

// freeMail are domains anyone can have an address at, so they say nothing of a company.
var FreeMailDomains = []string{"gmail.com", "googlemail.com", "yahoo.com", "yahoo.co.uk", "yahoo.fr", "ymail.com", "outlook.com", "hotmail.com",
	"hotmail.co.uk", "hotmail.fr", "live.com", "msn.com", "icloud.com", "me.com", "mac.com", "aol.com", "proton.me", "protonmail.com",
	"pm.me", "gmx.com", "gmx.de", "gmx.net", "web.de", "mail.com", "mail.ru", "yandex.ru", "yandex.com", "zoho.com", "fastmail.com",
	"hey.com", "tutanota.com", "qq.com", "163.com", "126.com", "naver.com", "daum.net", "rediffmail.com", "libero.it", "orange.fr",
	"free.fr", "laposte.net", "t-online.de", "comcast.net", "att.net", "verizon.net", "sbcglobal.net", "btinternet.com", "bigpond.com"}

// normalEmail is an address without case, a plus-tag or, at Gmail, its dots; "" for one a
// team or a machine answers.
func normalEmail(s string) string {
	local, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "@")
	if !ok || local == "" || !strings.Contains(domain, ".") || strings.ContainsAny(domain, "@ ") {
		return ""
	}
	local, _, _ = strings.Cut(local, "+")
	if domain == "googlemail.com" {
		domain = "gmail.com"
	}
	if domain == "gmail.com" {
		local = strings.ReplaceAll(local, ".", "")
	}
	if local == "" || slices.Contains(shared, local) || strings.HasPrefix(local, "noreply") || strings.HasPrefix(local, "no-reply") || strings.HasPrefix(local, "bounce") {
		return ""
	}
	return local + "@" + domain
}

// twoDigit are the country calling codes of two digits; 1 and 7 are of one, the rest of three.
// The codes are prefix-free, so a number's first digits say how long its code is.
var twoDigit = []string{"20", "27", "30", "31", "32", "33", "34", "36", "39", "40", "41", "43", "44", "45", "46", "47", "48", "49", "51", "52",
	"53", "54", "55", "56", "57", "58", "60", "61", "62", "63", "64", "65", "66", "81", "82", "84", "86", "90", "91", "92", "93", "94", "95", "98"}

// normalPhone is a number's digits after its country code and trunk prefix, without an
// extension: "+1 (307) 555-0100", "307.555.0100" and "001 307 555 0100" are all 3075550100.
// Under eight digits (a number without its area) it says nothing.
func NormalPhone(s string) string {
	s = strings.ToLower(s)
	for _, ext := range []string{"ext", "x", "#", ";", ",", "доб"} {
		s, _, _ = strings.Cut(s, ext)
	}
	var digits strings.Builder
	plus := false
	for i, r := range strings.TrimSpace(s) {
		switch {
		case r == '+' && digits.Len() == 0 && i == 0:
			plus = true
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		default:
			for _, zero := range []rune{0xFF10, 0x0660, 0x06F0, 0x0966} {
				if r >= zero && r <= zero+9 {
					digits.WriteRune('0' + r - zero)
				}
			}
		}
	}
	d := digits.String()
	if !plus && strings.HasPrefix(d, "00") {
		d, plus = d[2:], true
	}
	switch {
	case plus && len(d) > 1 && (d[0] == '1' || d[0] == '7'):
		d = d[1:]
	case plus && len(d) > 2 && slices.Contains(twoDigit, d[:2]):
		d = d[2:]
	case plus && len(d) > 3:
		d = d[3:]
	case len(d) == 11 && d[0] == '1':
		d = d[1:] // the trunk prefix of North America
	}
	d = strings.TrimPrefix(d, "0") // a national trunk prefix, or the 0 some countries write after their code
	if len(d) < 8 {
		return ""
	}
	return d
}

// normalDomain is the host of a web address or an address, without www; "" for a domain
// anyone can have an address at. A subdomain is its own: eu.acme.com is not acme.com.
func NormalDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, after, ok := strings.Cut(s, "@"); ok {
		s = after
	} else {
		if _, after, ok := strings.Cut(s, "://"); ok {
			s = after
		}
		s, _, _ = strings.Cut(s, "/")
		s, _, _ = strings.Cut(s, "?")
		s, _, _ = strings.Cut(s, "#")
		s = strings.TrimPrefix(s, "www.")
	}
	s, _, _ = strings.Cut(s, ":")
	s = strings.TrimSuffix(s, ".")
	if !strings.Contains(s, ".") || strings.ContainsAny(s, " _") || slices.Contains(FreeMailDomains, s) {
		return ""
	}
	return s
}

var (
	titles   = []string{"mr", "mrs", "ms", "miss", "mx", "dr", "prof", "sir", "dame", "madam", "herr", "frau", "sr", "sra", "srta", "m", "mme", "mlle"}
	after    = []string{"jr", "sr", "ii", "iii", "iv", "phd", "md", "esq", "mba", "cpa"}
	suffixes = []string{"inc", "incorporated", "llc", "llp", "lp", "ltd", "limited", "corp", "corporation", "co", "company", "plc", "gmbh", "ag",
		"sa", "sas", "sarl", "srl", "spa", "bv", "nv", "pty", "pvt", "oy", "ab", "as", "aps", "kk", "kg", "the"}
	saints = map[string]string{"st": "saint", "ste": "sainte", "mt": "mount", "ft": "fort"}
	folded = map[rune]string{'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'đ': "d", 'ð': "d", 'þ': "th", 'ł': "l", 'ı': "i"}
)

// latin folds a Latin letter with a mark to the letter alone: é to e. Letters of other
// scripts stay as they are.
func latin(r rune) string {
	if s, ok := folded[r]; ok {
		return s
	}
	for _, set := range []struct {
		to   string
		from string
	}{{"a", "àáâãäåāăąǎ"}, {"c", "çćĉċč"}, {"d", "ďđ"}, {"e", "èéêëēĕėęě"}, {"g", "ĝğġģ"}, {"h", "ĥħ"}, {"i", "ìíîïĩīĭįı"},
		{"j", "ĵ"}, {"k", "ķ"}, {"l", "ĺļľŀł"}, {"n", "ñńņňŉ"}, {"o", "òóôõöōŏőǒ"}, {"r", "ŕŗř"}, {"s", "śŝşšș"}, {"t", "ţťŧț"},
		{"u", "ùúûüũūŭůűųǔ"}, {"w", "ŵ"}, {"y", "ýÿŷ"}, {"z", "źżž"}} {
		if strings.ContainsRune(set.from, r) {
			return set.to
		}
	}
	return string(r)
}

// normalName is a name without case, marks, punctuation, spacing, titles and, for a company,
// the words that only say what kind of company it is: "ACME, Incorporated" is "acme" and
// "St. Anne's" is "saintannes". A name in any script keeps its letters.
func NormalName(s string, company bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == '&' || r == '+':
			b.WriteString(" and ")
		case r == '\'' || r == '’' || r == '`' || r == '.' && company:
			// an apostrophe joins (Anne's), and in a company's name a full stop does too (L.L.C.)
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r):
			b.WriteString(latin(r))
		default:
			b.WriteByte(' ')
		}
	}
	words := strings.Fields(b.String())
	for i, w := range words {
		if to, ok := saints[w]; ok {
			words[i] = to
		}
	}
	drop := func(from []string, at func() int) {
		for len(words) > 1 && slices.Contains(from, words[at()]) {
			words = slices.Delete(words, at(), at()+1)
		}
	}
	first, last := func() int { return 0 }, func() int { return len(words) - 1 }
	if company {
		drop(suffixes, last)
		drop([]string{"the"}, first)
	} else {
		drop(titles, first)
		drop(after, last)
	}
	return strings.Join(words, "")
}

// keyOf is what a rule keeps of normalised values: the first 64 bits of their SHA-256.
func keyOf(parts []string) int64 {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}
