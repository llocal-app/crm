package app

import (
	"cmp"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Stand-ins for Google's and Microsoft's servers, answering the calls the CRM makes with the
// request and response shapes their documents give (docs/integrations/GOOGLE.md, docs/integrations/MICROSOFT.md): enough of
// each to connect, read mail back and forward, send in a thread, keep a calendar both ways,
// refresh and revoke tokens, ask the CRM to wait, and fail a slice.

type fakeMessage struct {
	ID, Thread string
	Date       time.Time
	Headers    map[string]string
	Text       string
	Labels     []string
	Raw        []byte // what was sent through the stand-in
	MIME       []byte // the whole message as the system keeps it, for format=raw and $value
}

type fakeEvent struct {
	ID, Summary, Start, End, Link, Status string
	Attendees                             []string
	Busy                                  bool
	// Location, Description, Visibility: as Google gives them; Names, the name each address came
	// with; Organizer, who made it, the calendar's own person when empty.
	Location, Description, Visibility, Organizer string
	Names                                        map[string]string
}

// fakeProvider is one provider's servers: its tokens, mailbox and calendar.
type fakeProvider struct {
	t       *testing.T
	kind    string
	srv     *httptest.Server
	mu      sync.Mutex
	account string
	secret  string // Google: the client secret it takes
	cert    *x509.Certificate
	access  string
	issued  int
	refresh string
	revoked bool
	// withheld is a permission the person left unticked on Google's screen.
	withheld string
	// limited answers the next calls 429; failing fails the next window read once; hostile
	// answers mail reads with what a provider must never send.
	limited, failing int
	hostile          string
	// writesAs are the addresses under Google's Send mail as beside the account's own, each verified or
	// not; lasts is how long a sign-in holds, in seconds, where Google says so.
	writesAs []map[string]any
	lasts    int
	// uploaded is what upload sessions took, by the session's address; pieces counts the PUTs.
	uploaded map[string][]byte
	pieces   int
	messages []*fakeMessage
	history  []string // the ids of messages added, in order: a history id is a place in it
	events   []*fakeEvent
	eventLog []string // ids of events changed, in order: a sync token is a place in it
	calls    int
}

func newFake(t *testing.T, kind, account string) *fakeProvider {
	f := &fakeProvider{t: t, kind: kind, account: account, secret: "GOCSPX-test-secret"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

// hosts are the provider's hosts, each answered by the stand-in.
func (f *fakeProvider) hosts() map[string]string {
	out := map[string]string{}
	names := []string{"accounts.google.com", "oauth2.googleapis.com", "openidconnect.googleapis.com", "gmail.googleapis.com", "www.googleapis.com"}
	if f.kind == "microsoft" {
		names = []string{"login.microsoftonline.com", "graph.microsoft.com", "outlook.office.com"}
	}
	for _, n := range names {
		out[n] = f.srv.URL
	}
	return out
}

func (f *fakeProvider) add(m *fakeMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m.ID == "" {
		m.ID = fmt.Sprintf("m%04d", len(f.messages)+1)
	}
	m.Thread = cmp.Or(m.Thread, m.ID)
	f.messages = append(f.messages, m)
	f.history = append(f.history, m.ID)
}

func (f *fakeProvider) write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (f *fakeProvider) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	p := r.URL.Path
	switch {
	case p == "/token" || strings.HasSuffix(p, "/oauth2/v2.0/token"):
		f.token(w, r)
		return
	case p == "/revoke":
		r.ParseForm()
		if r.PostForm.Get("token") == f.refresh || r.PostForm.Get("token") == f.access {
			f.revoked = true
		}
		w.WriteHeader(200)
		return
	}
	if strings.HasPrefix(p, "/api/v2.0/") {
		f.piece(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+f.access || f.revoked || f.access == "" {
		f.write(w, 401, map[string]any{"error": map[string]any{"code": 401, "message": "Request had invalid authentication credentials."}})
		return
	}
	if f.limited > 0 {
		f.limited--
		w.Header().Set("Retry-After", "1")
		f.write(w, 429, map[string]any{"error": map[string]any{"code": 429, "message": "Too many requests"}})
		return
	}
	if f.kind == "google" {
		f.google(w, r)
	} else {
		f.microsoft(w, r)
	}
}

func (f *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	form := r.PostForm
	if f.kind == "google" && form.Get("client_secret") != f.secret {
		f.write(w, 401, map[string]string{"error": "invalid_client"})
		return
	}
	if f.kind == "microsoft" && !f.assertion(form) {
		f.write(w, 401, map[string]string{"error": "invalid_client"})
		return
	}
	switch form.Get("grant_type") {
	case "authorization_code":
		if form.Get("code") != "good-code" {
			f.write(w, 400, map[string]string{"error": "invalid_grant"})
			return
		}
		f.revoked, f.refresh = false, "refresh-"+strconv.Itoa(f.issued)
	case "refresh_token":
		if f.revoked || form.Get("refresh_token") != f.refresh {
			f.write(w, 400, map[string]string{"error": "invalid_grant", "error_description": "Token has been expired or revoked."})
			return
		}
	}
	f.issued++
	f.access = "access-" + strconv.Itoa(f.issued)
	scope := "openid https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/gmail.readonly https://www.googleapis.com/auth/gmail.send " +
		"https://www.googleapis.com/auth/calendar.events https://www.googleapis.com/auth/calendar.freebusy"
	if f.withheld != "" {
		scope = strings.Replace(scope, " "+f.withheld, "", 1)
	}
	if f.kind == "microsoft" {
		scope = "openid email offline_access User.Read Mail.Read Mail.Send Calendars.ReadWrite"
	}
	out := map[string]any{"access_token": f.access, "refresh_token": f.refresh, "expires_in": 3599, "scope": scope, "token_type": "Bearer"}
	if f.lasts > 0 {
		out["refresh_token_expires_in"] = f.lasts
	}
	f.write(w, 200, out)
}

// assertion checks Microsoft's client assertion against the certificate uploaded: PS256, the
// certificate's thumbprint, and the claims its document asks for.
func (f *fakeProvider) assertion(form url.Values) bool {
	if form.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" || f.cert == nil {
		return false
	}
	parts := strings.Split(form.Get("client_assertion"), ".")
	if len(parts) != 3 {
		return false
	}
	var head struct {
		Alg, Typ string
		Thumb    string `json:"x5t#S256"`
	}
	var claims struct {
		Aud, Iss, Sub, Jti string
		Exp, Nbf           int64
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[0])
	json.Unmarshal(raw, &head)
	raw, _ = base64.RawURLEncoding.DecodeString(parts[1])
	json.Unmarshal(raw, &claims)
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	thumb := sha256.Sum256(f.cert.Raw)
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return head.Alg == "PS256" && head.Thumb == base64.RawURLEncoding.EncodeToString(thumb[:]) && claims.Iss == claims.Sub && claims.Jti != "" &&
		strings.HasSuffix(claims.Aud, "/oauth2/v2.0/token") && claims.Exp > time.Now().Unix() &&
		rsa.VerifyPSS(f.cert.PublicKey.(*rsa.PublicKey), crypto.SHA256, digest[:], sig, nil) == nil
}

// upload is the certificate an Admin uploads to the app registration.
func (f *fakeProvider) upload(certificate string) {
	block, _ := pem.Decode([]byte(certificate))
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	f.cert = cert
	f.mu.Unlock()
}

func (f *fakeProvider) google(w http.ResponseWriter, r *http.Request) {
	p, q := r.URL.Path, r.URL.Query()
	const me = "/gmail/v1/users/me"
	switch {
	case p == "/v1/userinfo":
		f.write(w, 200, map[string]any{"sub": "10769150350006150715113082367", "email": f.account, "email_verified": true})
	case p == me+"/profile":
		f.write(w, 200, map[string]any{"emailAddress": f.account, "messagesTotal": len(f.messages), "historyId": strconv.Itoa(len(f.history))})
	case p == me+"/history":
		start, err := strconv.Atoi(q.Get("startHistoryId"))
		if err != nil || start > len(f.history) {
			f.write(w, 404, map[string]any{"error": map[string]any{"code": 404, "message": "Requested entity was not found."}})
			return
		}
		most, _ := strconv.Atoi(q.Get("maxResults"))
		var records []map[string]any
		for i := start; i < len(f.history) && len(records) < most; i++ {
			records = append(records, map[string]any{"id": strconv.Itoa(i + 1), "messagesAdded": []map[string]any{{"message": map[string]string{"id": f.history[i], "threadId": f.find(f.history[i]).Thread}}}})
		}
		out := map[string]any{"history": records, "historyId": strconv.Itoa(len(f.history))}
		if start+len(records) < len(f.history) {
			out["nextPageToken"] = "more"
		}
		f.write(w, 200, out)
	case p == me+"/settings/sendAs":
		own := !slices.ContainsFunc(f.writesAs, func(a map[string]any) bool { return a["isDefault"] == true })
		f.write(w, 200, map[string]any{"sendAs": append([]map[string]any{{"sendAsEmail": f.account, "displayName": "", "isPrimary": true, "isDefault": own}}, f.writesAs...)})
	case p == me+"/messages":
		f.list(w, q)
	case strings.HasPrefix(p, me+"/messages/") && strings.Contains(p, "/attachments/"):
		f.write(w, 200, map[string]any{"size": 5, "data": base64.URLEncoding.EncodeToString([]byte("hello"))})
	case strings.HasPrefix(p, me+"/messages/"):
		m := f.find(strings.TrimPrefix(p, me+"/messages/"))
		if m == nil {
			f.write(w, 404, map[string]any{"error": map[string]any{"code": 404, "message": "Requested entity was not found."}})
			return
		}
		f.gmailMessage(w, m, q.Get("format"))
	case p == "/upload/gmail/v1/users/me/messages/send":
		f.gmailSend(w, r)
	case p == "/calendar/v3/calendars/primary/events" && r.Method == "GET":
		f.eventList(w, q)
	case p == "/calendar/v3/calendars/primary/events" && r.Method == "POST", strings.HasPrefix(p, "/calendar/v3/calendars/primary/events/") && r.Method == "PATCH":
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		ev := &fakeEvent{ID: strings.TrimPrefix(p, "/calendar/v3/calendars/primary/events/"), Busy: true}
		if r.Method == "POST" {
			ev.ID = fmt.Sprintf("g%d", len(f.events)+1)
			f.events = append(f.events, ev)
		} else if ev = f.event(ev.ID); ev == nil {
			f.write(w, 404, map[string]any{"error": map[string]any{"code": 404, "message": "Not Found"}})
			return
		}
		ev.Summary, _ = in["summary"].(string)
		ev.Start, ev.End = in["start"].(map[string]any)["dateTime"].(string), in["end"].(map[string]any)["dateTime"].(string)
		ev.Attendees = nil
		for _, a := range asList(in["attendees"]) {
			ev.Attendees = append(ev.Attendees, a.(map[string]any)["email"].(string))
		}
		if cd, ok := in["conferenceData"].(map[string]any); ok && cd["createRequest"] != nil && q.Get("conferenceDataVersion") == "1" {
			ev.Link = "https://meet.google.com/abc-defg-hij"
		}
		f.eventLog = append(f.eventLog, ev.ID)
		f.write(w, 200, f.googleEvent(ev))
	case strings.HasPrefix(p, "/calendar/v3/calendars/primary/events/") && r.Method == "DELETE":
		if ev := f.event(strings.TrimPrefix(p, "/calendar/v3/calendars/primary/events/")); ev != nil {
			ev.Status = "cancelled"
			f.eventLog = append(f.eventLog, ev.ID)
		}
		w.WriteHeader(204)
	case p == "/calendar/v3/freeBusy":
		var busy []map[string]string
		for _, ev := range f.events {
			if ev.Busy && ev.Status != "cancelled" {
				busy = append(busy, map[string]string{"start": ev.Start, "end": ev.End})
			}
		}
		f.write(w, 200, map[string]any{"kind": "calendar#freeBusy", "calendars": map[string]any{"primary": map[string]any{"busy": busy}}})
	default:
		f.t.Errorf("Google was asked %s %s", r.Method, r.URL)
		w.WriteHeader(404)
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func (f *fakeProvider) find(id string) *fakeMessage {
	for _, m := range f.messages {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (f *fakeProvider) event(id string) *fakeEvent {
	for _, ev := range f.events {
		if ev.ID == id {
			return ev
		}
	}
	return nil
}

// list answers users.messages.list: by rfc822msgid:, or after: and before: in seconds, newest first.
func (f *fakeProvider) list(w http.ResponseWriter, q url.Values) {
	words := strings.Fields(q.Get("q"))
	var after, before int64
	var found []*fakeMessage
	for _, word := range words {
		switch {
		case strings.HasPrefix(word, "rfc822msgid:"):
			for _, m := range f.messages {
				if strings.Trim(m.Headers["Message-ID"], "<>") == strings.TrimPrefix(word, "rfc822msgid:") {
					found = append(found, m)
				}
			}
		case strings.HasPrefix(word, "after:"):
			after, _ = strconv.ParseInt(strings.TrimPrefix(word, "after:"), 10, 64)
		case strings.HasPrefix(word, "before:"):
			before, _ = strconv.ParseInt(strings.TrimPrefix(word, "before:"), 10, 64)
		}
	}
	if before > 0 {
		if f.failing > 0 {
			f.failing--
			f.write(w, 500, map[string]any{"error": map[string]any{"code": 500, "message": "Backend Error"}})
			return
		}
		for _, m := range f.messages {
			// Mail the person sent is listed too, as Gmail lists it: the read back meets it again.
			if m.Date.Unix() >= after && m.Date.Unix() < before {
				found = append(found, m)
			}
		}
		slices.SortFunc(found, func(a, b *fakeMessage) int { return b.Date.Compare(a.Date) })
	}
	most, _ := strconv.Atoi(q.Get("maxResults"))
	from, _ := strconv.Atoi(q.Get("pageToken"))
	out := map[string]any{"resultSizeEstimate": len(found)}
	var ids []map[string]string
	for _, m := range found[min(from, len(found)):min(from+most, len(found))] {
		ids = append(ids, map[string]string{"id": m.ID, "threadId": m.Thread})
	}
	out["messages"] = ids
	if from+most < len(found) {
		out["nextPageToken"] = strconv.Itoa(from + most)
	}
	if f.hostile == "huge" {
		out["padding"] = strings.Repeat("x", 9<<20)
	}
	if f.hostile == "malformed" {
		w.Write([]byte(`{"messages": [{"id": "m0001"`))
		return
	}
	f.write(w, 200, out)
}

func (f *fakeProvider) gmailMessage(w http.ResponseWriter, m *fakeMessage, format string) {
	var headers []map[string]string
	for _, k := range slices.Sorted(func(yield func(string) bool) {
		for k := range m.Headers {
			if !yield(k) {
				return
			}
		}
	}) {
		headers = append(headers, map[string]string{"name": k, "value": m.Headers[k]})
	}
	switch format {
	case "raw":
		// The whole message, every header as it was sent, as Gmail gives it.
		var raw []byte
		for _, h := range headers {
			raw = fmt.Appendf(raw, "%s: %s\r\n", h["name"], h["value"])
		}
		raw = append(append(raw, "\r\n"...), m.Text...)
		if m.MIME != nil {
			raw = m.MIME
		}
		f.write(w, 200, map[string]any{"id": m.ID, "threadId": m.Thread, "raw": base64.URLEncoding.EncodeToString(raw)})
		return
	case "metadata":
		f.write(w, 200, map[string]any{"id": m.ID, "threadId": m.Thread, "payload": map[string]any{"headers": headers}})
		return
	}
	payload := map[string]any{"mimeType": "multipart/mixed", "headers": headers, "parts": []map[string]any{
		{"partId": "0", "mimeType": "text/plain", "filename": "", "body": map[string]any{"size": len(m.Text), "data": base64.URLEncoding.EncodeToString([]byte(m.Text))}},
	}}
	if strings.Contains(m.Text, "attached") {
		payload["parts"] = append(payload["parts"].([]map[string]any), map[string]any{"partId": "1", "mimeType": "application/pdf", "filename": "quote.pdf",
			"body": map[string]any{"attachmentId": "att1", "size": 5}})
	}
	f.write(w, 200, map[string]any{"id": m.ID, "threadId": m.Thread, "labelIds": m.Labels, "snippet": "", "historyId": "1",
		"internalDate": strconv.FormatInt(m.Date.UnixMilli(), 10), "sizeEstimate": len(m.Text), "payload": payload})
}

// gmailSend takes Gmail's multipart upload: the metadata, then the message as RFC 5322. The
// message joins the mailbox's sent mail, as Gmail's does.
func (f *fakeProvider) gmailSend(w http.ResponseWriter, r *http.Request) {
	_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	parts := multipart.NewReader(r.Body, params["boundary"])
	meta, err := parts.NextPart()
	if err != nil {
		f.t.Errorf("a send with no metadata: %v", err)
		return
	}
	var m struct{ ThreadID string }
	json.NewDecoder(meta).Decode(&m)
	body, _ := parts.NextPart()
	raw, _ := io.ReadAll(body)
	parsed, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		f.t.Errorf("Gmail was sent a message it can't read: %v\n%s", err, raw)
		return
	}
	sent := &fakeMessage{ID: fmt.Sprintf("s%d", len(f.messages)+1), Thread: cmp.Or(m.ThreadID, fmt.Sprintf("t%d", len(f.messages)+1)), Date: time.Now(), Labels: []string{"SENT"}, Raw: raw,
		Headers: map[string]string{"Message-ID": fmt.Sprintf("<s%d@mail.gmail.com>", len(f.messages)+1), "From": parsed.Header.Get("From"), "To": parsed.Header.Get("To"), "Subject": parsed.Header.Get("Subject"),
			"In-Reply-To": parsed.Header.Get("In-Reply-To"), "References": parsed.Header.Get("References"), "X-Loop": parsed.Header.Get("X-Loop"), "Auto-Submitted": parsed.Header.Get("Auto-Submitted")}}
	text, _ := io.ReadAll(parsed.Body)
	if parsed.Header.Get("Content-Transfer-Encoding") == "base64" {
		text, _ = base64.StdEncoding.DecodeString(strings.ReplaceAll(string(text), "\r\n", ""))
	}
	sent.Text = string(text)
	f.messages = append(f.messages, sent)
	f.history = append(f.history, sent.ID)
	f.write(w, 200, map[string]any{"id": sent.ID, "threadId": sent.Thread, "labelIds": []string{"SENT"}})
}

func (f *fakeProvider) sent() []*fakeMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*fakeMessage
	for _, m := range f.messages {
		if m.Raw != nil {
			out = append(out, m)
		}
	}
	return out
}

func (f *fakeProvider) googleEvent(ev *fakeEvent) map[string]any {
	organizer := cmp.Or(ev.Organizer, f.account)
	out := map[string]any{"id": ev.ID, "status": cmp.Or(ev.Status, "confirmed"), "summary": ev.Summary, "htmlLink": "https://www.google.com/calendar/event?eid=" + ev.ID,
		"start": map[string]string{"dateTime": ev.Start}, "end": map[string]string{"dateTime": ev.End}, "organizer": map[string]any{"email": organizer, "displayName": ev.Names[organizer], "self": organizer == f.account},
		"location": ev.Location, "description": ev.Description, "visibility": cmp.Or(ev.Visibility, "default")}
	var attendees []map[string]any
	for _, a := range ev.Attendees {
		attendees = append(attendees, map[string]any{"email": a, "displayName": ev.Names[a], "self": a == f.account, "responseStatus": "needsAction"})
	}
	out["attendees"] = attendees
	if ev.Link != "" {
		out["hangoutLink"] = ev.Link
		out["conferenceData"] = map[string]any{"entryPoints": []map[string]string{{"entryPointType": "video", "uri": ev.Link}}}
	}
	return out
}

// eventList answers events.list: a full read, then what changed since a sync token.
func (f *fakeProvider) eventList(w http.ResponseWriter, q url.Values) {
	from := 0
	if token := q.Get("syncToken"); token != "" {
		n, err := strconv.Atoi(token)
		if err != nil || n > len(f.eventLog) {
			f.write(w, 410, map[string]any{"error": map[string]any{"code": 410, "message": "Sync token is no longer valid, a full sync is required."}})
			return
		}
		from = n
	}
	var items []map[string]any
	seen := map[string]bool{}
	for _, id := range f.eventLog[from:] {
		if !seen[id] {
			seen[id] = true
			items = append(items, f.googleEvent(f.event(id)))
		}
	}
	f.write(w, 200, map[string]any{"kind": "calendar#events", "items": items, "nextSyncToken": strconv.Itoa(len(f.eventLog))})
}

// schedule puts an event on the stand-in's calendar, as someone made it there.
func (f *fakeProvider) schedule(summary string, start time.Time, minutes int, attendees ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ev := &fakeEvent{ID: fmt.Sprintf("x%d", len(f.events)+1), Summary: summary, Start: start.UTC().Format(time.RFC3339), End: start.Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339),
		Attendees: attendees, Busy: true}
	f.events = append(f.events, ev)
	f.eventLog = append(f.eventLog, ev.ID)
}

// Microsoft Graph ------------------------------------------------------------------------------

func (f *fakeProvider) microsoft(w http.ResponseWriter, r *http.Request) {
	p, q := r.URL.Path, r.URL.Query()
	const me = "/v1.0/me"
	link := func(path string, v url.Values) string { return "https://graph.microsoft.com" + path + "?" + v.Encode() }
	switch {
	case p == me:
		f.write(w, 200, map[string]any{"mail": f.account, "userPrincipalName": f.account})
	case strings.HasPrefix(p, me+"/mailFolders/") && strings.HasSuffix(p, "/messages/delta"):
		folder := strings.TrimSuffix(strings.TrimPrefix(p, me+"/mailFolders/"), "/messages/delta")
		from, _ := strconv.Atoi(q.Get("$deltatoken"))
		if q.Get("$filter") != "" {
			from = len(f.messages)
		}
		var value []map[string]any
		for _, m := range f.messages[min(from, len(f.messages)):] {
			if (folder == "sentitems") == slices.Contains(m.Labels, "SENT") {
				value = append(value, f.graphMessage(m))
			}
		}
		delta := link(p, url.Values{"$deltatoken": {strconv.Itoa(len(f.messages))}})
		if f.hostile == "elsewhere" {
			delta = "https://evil.example/v1.0/me/messages/delta?$deltatoken=1"
		}
		f.write(w, 200, map[string]any{"value": value, "@odata.deltaLink": delta})
	case p == me+"/messages" && r.Method == "GET":
		if id := q.Get("$filter"); strings.HasPrefix(id, "internetMessageId eq ") {
			var value []map[string]any
			for _, m := range f.messages {
				if "'"+m.Headers["Message-ID"]+"'" == strings.TrimPrefix(id, "internetMessageId eq ") {
					value = append(value, map[string]any{"id": m.ID})
				}
			}
			f.write(w, 200, map[string]any{"value": value})
			return
		}
		f.write(w, 200, map[string]any{"value": []any{}})
	case p == me+"/messages" && r.Method == "POST", strings.HasSuffix(p, "/createReply"):
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		m := &fakeMessage{ID: fmt.Sprintf("d%d", len(f.messages)+1), Labels: []string{"DRAFT"}, Date: time.Now(), Headers: map[string]string{"Message-ID": fmt.Sprintf("<draft%d@outlook.example>", len(f.messages)+1)}}
		if strings.HasSuffix(p, "/createReply") {
			original := f.find(strings.TrimSuffix(strings.TrimPrefix(p, me+"/messages/"), "/createReply"))
			m.Thread, m.Headers["In-Reply-To"] = original.Thread, original.Headers["Message-ID"]
		}
		f.fill(m, in)
		f.messages = append(f.messages, m)
		f.write(w, 201, f.graphMessage(m))
	case strings.HasPrefix(p, me+"/messages/") && r.Method == "PATCH":
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		m := f.find(strings.TrimPrefix(p, me+"/messages/"))
		f.fill(m, in)
		f.write(w, 200, f.graphMessage(m))
	case strings.HasSuffix(p, "/attachments/createUploadSession"):
		var in struct {
			AttachmentItem struct {
				AttachmentType, Name string
				Size                 int64
			}
		}
		json.NewDecoder(r.Body).Decode(&in)
		if in.AttachmentItem.Size < 3<<20 || in.AttachmentItem.AttachmentType != "file" {
			f.write(w, 400, map[string]any{"error": map[string]any{"code": "ErrorAttachmentSizeShouldNotBeLessThanMinimumSize", "message": "too small"}})
			return
		}
		session := fmt.Sprintf("/api/v2.0/Users('x')/Messages('d')/AttachmentSessions('%s')", in.AttachmentItem.Name)
		f.write(w, 201, map[string]any{"uploadUrl": "https://outlook.office.com" + session + "?authtoken=abc", "expirationDateTime": time.Now().Add(time.Hour).Format(time.RFC3339), "nextExpectedRanges": []string{"0-"}})
	case strings.HasSuffix(p, "/attachments") && r.Method == "POST":
		w.WriteHeader(201)
		w.Write([]byte("{}"))
	case strings.HasPrefix(p, me+"/messages/") && strings.HasSuffix(p, "/$value"):
		m := f.find(strings.TrimSuffix(strings.TrimPrefix(p, me+"/messages/"), "/$value"))
		w.Write(m.MIME)
	case strings.HasSuffix(p, "/send"):
		m := f.find(strings.TrimSuffix(strings.TrimPrefix(p, me+"/messages/"), "/send"))
		m.Labels, m.Raw = []string{"SENT"}, []byte(m.Text)
		f.history = append(f.history, m.ID)
		w.WriteHeader(202)
	case p == me+"/events" && r.Method == "POST":
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		ev := &fakeEvent{ID: fmt.Sprintf("o%d", len(f.events)+1), Summary: in["subject"].(string), Busy: true,
			Start: in["start"].(map[string]any)["dateTime"].(string) + "Z", End: in["end"].(map[string]any)["dateTime"].(string) + "Z"}
		if in["isOnlineMeeting"] == true && in["onlineMeetingProvider"] == "teamsForBusiness" {
			ev.Link = "https://teams.microsoft.com/l/meetup-join/19%3ameeting"
		}
		f.events = append(f.events, ev)
		f.eventLog = append(f.eventLog, ev.ID)
		out := map[string]any{"id": ev.ID, "subject": ev.Summary, "start": map[string]string{"dateTime": strings.TrimSuffix(ev.Start, "Z") + ".0000000", "timeZone": "UTC"},
			"end": map[string]string{"dateTime": strings.TrimSuffix(ev.End, "Z") + ".0000000", "timeZone": "UTC"}, "webLink": "https://outlook.office365.com/owa/?itemid=" + ev.ID, "showAs": "busy"}
		if ev.Link != "" {
			out["onlineMeeting"] = map[string]string{"joinUrl": ev.Link}
		}
		f.write(w, 201, out)
	case p == me+"/calendarView/delta":
		f.write(w, 200, map[string]any{"value": []any{}, "@odata.deltaLink": link(p, url.Values{"$deltatoken": {"1"}})})
	case p == me+"/calendar/getSchedule":
		f.write(w, 200, map[string]any{"value": []map[string]any{{"scheduleId": f.account, "scheduleItems": []any{}}}})
	default:
		f.t.Errorf("Microsoft was asked %s %s", r.Method, r.URL)
		w.WriteHeader(404)
	}
}

func (f *fakeProvider) fill(m *fakeMessage, in map[string]any) {
	if s, ok := in["subject"].(string); ok {
		m.Headers["Subject"] = s
	}
	if b, ok := in["body"].(map[string]any); ok {
		m.Text, _ = b["content"].(string)
	}
	var to []string
	for _, a := range asList(in["toRecipients"]) {
		to = append(to, a.(map[string]any)["emailAddress"].(map[string]any)["address"].(string))
	}
	if to != nil {
		m.Headers["To"] = strings.Join(to, ", ")
	}
}

func (f *fakeProvider) graphMessage(m *fakeMessage) map[string]any {
	from, _ := mail.ParseAddress(cmp.Or(m.Headers["From"], f.account))
	var to []map[string]any
	for _, a := range strings.Split(m.Headers["To"], ",") {
		if a = strings.TrimSpace(a); a != "" {
			to = append(to, map[string]any{"emailAddress": map[string]string{"address": a}})
		}
	}
	var headers []map[string]string
	for _, k := range []string{"In-Reply-To", "References", "Content-Type"} {
		// The copy in Sent Items has none: they are the ones a message arrived with.
		if m.Headers[k] != "" && !slices.Contains(m.Labels, "SENT") {
			headers = append(headers, map[string]string{"name": k, "value": m.Headers[k]})
		}
	}
	return map[string]any{"id": m.ID, "internetMessageId": m.Headers["Message-ID"], "conversationId": cmp.Or(m.Thread, m.ID), "subject": m.Headers["Subject"],
		"from": map[string]any{"emailAddress": map[string]string{"name": from.Name, "address": from.Address}}, "toRecipients": to, "ccRecipients": []any{},
		"receivedDateTime": m.Date.UTC().Format(time.RFC3339), "body": map[string]string{"contentType": "text", "content": m.Text}, "hasAttachments": false,
		"webLink": "https://outlook.office365.com/owa/?ItemID=" + m.ID, "isDraft": slices.Contains(m.Labels, "DRAFT"), "internetMessageHeaders": headers}
}

// piece takes one PUT of an upload session: no token, a Content-Range, at most 4 MB.
func (f *fakeProvider) piece(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "" || r.Method != "PUT" {
		f.write(w, 401, map[string]string{"error": "an upload session takes no token"})
		return
	}
	var from, to, total int64
	if _, err := fmt.Sscanf(r.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &total); err != nil {
		f.write(w, 400, map[string]string{"error": "no Content-Range"})
		return
	}
	body, _ := io.ReadAll(r.Body)
	if f.uploaded == nil {
		f.uploaded = map[string][]byte{}
	}
	if int64(len(body)) != to-from+1 || len(body) > 4<<20 || int64(len(f.uploaded[r.URL.Path])) != from {
		f.write(w, 400, map[string]string{"error": "a piece out of order or too large"})
		return
	}
	f.uploaded[r.URL.Path] = append(f.uploaded[r.URL.Path], body...)
	f.pieces++
	if to+1 == total {
		w.Header().Set("Location", "https://outlook.office.com"+r.URL.Path+"/Attachments('a1')")
		w.WriteHeader(201)
		return
	}
	f.write(w, 200, map[string]any{"nextExpectedRanges": []string{fmt.Sprint(to + 1)}})
}
