package engine

import (
	"bufio"
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Google Workspace: Gmail by history id, Calendar by sync token, as docs/integrations/GOOGLE.md has the calls.

const gmailAPI = "https://gmail.googleapis.com/gmail/v1/users/me"

type gmail struct {
	e       *Engine
	c       *conn
	address string
}

func (g gmail) Start(ctx context.Context) (string, error) {
	var p struct{ HistoryID string }
	err := g.e.api(ctx, g.c, "GET", gmailAPI+"/profile", nil, &p)
	return p.HistoryID, err
}

// Fetch reads the history after a position: the messages added, and as the position after
// either the last record read (more wait) or the history's own id (none do).
func (g gmail) Fetch(ctx context.Context, position string) ([]Message, string, error) {
	var h struct {
		History []struct {
			ID            string
			MessagesAdded []struct{ Message struct{ ID string } }
		}
		HistoryID     string
		NextPageToken string
	}
	if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/history?"+url.Values{"startHistoryId": {position}, "historyTypes": {"messageAdded"},
		"maxResults": {strconv.Itoa(fetchMost)}}.Encode(), nil, &h); err != nil {
		return nil, position, err
	}
	var ids []string
	for _, r := range h.History {
		for _, a := range r.MessagesAdded {
			ids = append(ids, a.Message.ID)
		}
	}
	got, err := g.messages(ctx, ids)
	if err != nil {
		return nil, position, err
	}
	next := cmp.Or(h.HistoryID, position)
	if h.NextPageToken != "" && len(h.History) > 0 {
		next = h.History[len(h.History)-1].ID
	}
	return got, next, nil
}

func (g gmail) Window(ctx context.Context, from, to time.Time, page string) ([]Message, string, error) {
	var l struct {
		Messages      []struct{ ID string }
		NextPageToken string
	}
	q := url.Values{"q": {fmt.Sprintf("after:%d before:%d -in:chats -in:drafts", from.Unix(), to.Unix())}, "maxResults": {strconv.Itoa(fetchMost)}}
	if page != "" {
		q.Set("pageToken", page)
	}
	if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages?"+q.Encode(), nil, &l); err != nil {
		return nil, page, err
	}
	ids := make([]string, len(l.Messages))
	for i, m := range l.Messages {
		ids[i] = m.ID
	}
	got, err := g.messages(ctx, ids)
	return got, l.NextPageToken, err
}

// gmailPart is a message's MIME part as Gmail gives it.
type gmailPart struct {
	MimeType string
	Filename string
	Headers  []struct{ Name, Value string }
	Body     struct {
		AttachmentID string
		Size         int64
		Data         string
	}
	Parts []gmailPart
}

// messages gets each message in full, leaving out drafts, and stops at fetchBytes of text.
func (g gmail) messages(ctx context.Context, ids []string) ([]Message, error) {
	var out []Message
	size := 0
	for _, id := range ids {
		var raw struct {
			ID, ThreadID string
			LabelIDs     []string
			InternalDate string
			Payload      gmailPart
		}
		if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(id)+"?format=full", nil, &raw); err == errGone {
			continue
		} else if err != nil {
			return nil, err
		}
		if contains(raw.LabelIDs, "DRAFT") || contains(raw.LabelIDs, "CHAT") {
			continue
		}
		m := Message{Key: raw.ID, Thread: "gmail:" + raw.ThreadID, URL: "https://mail.google.com/mail/?authuser=" + url.QueryEscape(g.address) + "#all/" + raw.ThreadID, Headers: map[string]string{},
			Filed: slices.ContainsFunc(raw.LabelIDs, func(l string) bool { return slices.Contains(filedUnder, l) })}
		for _, h := range raw.Payload.Headers {
			switch v := strings.TrimSpace(h.Value); strings.ToLower(h.Name) {
			case "message-id":
				m.ID = v
			case "from":
				m.From = v
			case "to":
				m.To = addresses(v)
			case "cc":
				m.Cc = addresses(v)
			case "subject":
				m.Subject = decodeHeader(v)
			case "in-reply-to":
				m.InReplyTo = v
			case "references":
				m.References = strings.Fields(v)
			case "auto-submitted", "precedence", "x-autoreply", "x-autorespond", "x-loop", "list-id", "list-unsubscribe":
				m.Headers[h.Name] = v
			case "content-type":
				m.ContentType = v
			}
		}
		if ms, err := strconv.ParseInt(raw.InternalDate, 10, 64); err == nil {
			m.Date = time.UnixMilli(ms).UTC()
		}
		plain, html := "", ""
		var walk func(p gmailPart)
		walk = func(p gmailPart) {
			switch {
			case p.Filename != "" && p.Body.AttachmentID != "":
				aid, mid := p.Body.AttachmentID, raw.ID
				m.Files = append(m.Files, Attachment{p.Filename, p.Body.Size, func() (io.ReadCloser, error) { return g.attachment(ctx, mid, aid) }})
			case p.MimeType == "text/plain" && plain == "":
				plain = unbase(p.Body.Data)
			case p.MimeType == "text/html" && html == "":
				html = unbase(p.Body.Data)
			}
			for _, c := range p.Parts {
				walk(c)
			}
		}
		walk(raw.Payload)
		m.Text = cut(cmp.Or(plain, htmlText(html)), 1<<20)
		if size += len(m.Text); len(out) > 0 && size > fetchBytes {
			break
		}
		out = append(out, m)
	}
	return out, nil
}

// filedUnder are Gmail's categories for mail no person wrote to the person.
var filedUnder = []string{"CATEGORY_UPDATES", "CATEGORY_PROMOTIONS", "CATEGORY_SOCIAL", "CATEGORY_FORUMS"}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func unbase(data string) string {
	raw, err := base64.URLEncoding.DecodeString(data)
	if err != nil {
		raw, _ = base64.RawURLEncoding.DecodeString(data)
	}
	return string(raw)
}

// attachment streams an attachment's bytes out of Gmail's JSON, which carries them as
// base64url in its data field, never holding them whole.
func (g gmail) attachment(ctx context.Context, message, id string) (io.ReadCloser, error) {
	resp, err := g.e.send(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(message)+"/attachments/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	r := bufio.NewReader(resp.Body)
	for {
		if _, err := r.ReadString('"'); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("Gmail's attachment had no data")
		}
		key, err := r.ReadString('"')
		if err != nil {
			resp.Body.Close()
			return nil, err
		}
		if key == "data\"" {
			if _, err := r.ReadString('"'); err != nil {
				resp.Body.Close()
				return nil, err
			}
			return struct {
				io.Reader
				io.Closer
			}{base64.NewDecoder(base64.URLEncoding, &untilQuote{r: r}), resp.Body}, nil
		}
	}
}

// untilQuote reads up to a closing quote, and no further.
type untilQuote struct {
	r    *bufio.Reader
	done bool
}

func (u *untilQuote) Read(p []byte) (int, error) {
	if u.done {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) {
		b, err := u.r.ReadByte()
		if err != nil {
			return n, err
		}
		if b == '"' {
			u.done = true
			break
		}
		p[n] = b
		n++
	}
	return n, nil
}

// Send sends through Gmail's upload, the message streamed as it is written, in the thread of
// what it answers. Gmail may give it a Message-ID of its own: the one it kept is answered.
func (g gmail) Send(ctx context.Context, m Message) (string, error) {
	thread := ""
	if m.InReplyTo != "" {
		var l struct{ Messages []struct{ ThreadID string } }
		if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages?"+url.Values{"q": {"rfc822msgid:" + strings.Trim(m.InReplyTo, "<>")}, "maxResults": {"1"}}.Encode(), nil, &l); err != nil {
			return "", err
		}
		if len(l.Messages) == 1 {
			thread = l.Messages[0].ThreadID
		}
	}
	pr, pw := io.Pipe()
	form := multipart.NewWriter(pw)
	go func() {
		meta, _ := form.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
		fmt.Fprintf(meta, `{"threadId": %q}`, thread)
		body, _ := form.CreatePart(textproto.MIMEHeader{"Content-Type": {"message/rfc822"}})
		err := rfc5322(body, m)
		if err == nil {
			err = form.Close()
		}
		pw.CloseWithError(err)
	}()
	var sent struct{ ID string }
	err := g.e.api(ctx, g.c, "POST", "https://gmail.googleapis.com/upload/gmail/v1/users/me/messages/send?uploadType=multipart", pr, &sent,
		"Content-Type", "multipart/related; boundary="+form.Boundary())
	pr.Close()
	if err != nil {
		return "", err
	}
	var kept struct{ Payload gmailPart }
	if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(sent.ID)+"?format=metadata&metadataHeaders=Message-ID", nil, &kept); err != nil {
		return m.ID, nil
	}
	for _, h := range kept.Payload.Headers {
		if strings.EqualFold(h.Name, "Message-ID") {
			return strings.TrimSpace(h.Value), nil
		}
	}
	return m.ID, nil
}

func (g gmail) Raw(ctx context.Context, key string) (io.ReadCloser, error) {
	if strings.HasPrefix(key, "<") {
		var l struct{ Messages []struct{ ID string } }
		if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages?"+url.Values{"q": {"rfc822msgid:" + strings.Trim(key, "<>")}, "maxResults": {"1"}}.Encode(), nil, &l); err != nil {
			return nil, err
		}
		if len(l.Messages) == 0 {
			return nil, base.Refuse(404, "The mailbox no longer has that message.")
		}
		key = l.Messages[0].ID
	}
	var raw struct{ Raw string }
	if err := g.e.api(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(key)+"?format=raw", nil, &raw); err != nil {
		return nil, err
	}
	return io.NopCloser(base64.NewDecoder(base64.URLEncoding, strings.NewReader(raw.Raw))), nil
}

// Google Calendar ---------------------------------------------------------------------------

const calendarAPI = "https://www.googleapis.com/calendar/v3"

type googleCalendar struct {
	e *Engine
	c *conn
}

type googleEvent struct {
	ID           string     `json:"id,omitempty"`
	Status       string     `json:"status,omitempty"`
	Summary      string     `json:"summary"`
	Description  string     `json:"description,omitempty"`
	Location     string     `json:"location,omitempty"`
	HTMLLink     string     `json:"htmlLink,omitempty"`
	HangoutLink  string     `json:"hangoutLink,omitempty"`
	Transparency string     `json:"transparency,omitempty"`
	Visibility   string     `json:"visibility,omitempty"`
	Start        googleTime `json:"start"`
	End          googleTime `json:"end"`
	Organizer    *struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Self        bool   `json:"self"`
	} `json:"organizer,omitempty"`
	Attendees      []googleAttendee `json:"attendees,omitempty"`
	ConferenceData any              `json:"conferenceData,omitempty"`
}

type googleTime struct {
	DateTime string `json:"dateTime,omitempty"`
	Date     string `json:"date,omitempty"`
}

type googleAttendee struct {
	Email          string `json:"email"`
	DisplayName    string `json:"displayName,omitempty"`
	Self           bool   `json:"self,omitempty"`
	ResponseStatus string `json:"responseStatus,omitempty"`
}

func (t googleTime) at() time.Time {
	if t.Date != "" {
		d, _ := time.Parse(time.DateOnly, t.Date)
		return d
	}
	d, _ := time.Parse(time.RFC3339, t.DateTime)
	return d.UTC()
}

func (g googleEvent) event() CalEvent {
	ev := CalEvent{ID: g.ID, Subject: g.Summary, Description: g.Description, Location: g.Location, Start: g.Start.at(), End: g.End.at(), AllDay: g.Start.Date != "",
		Busy: g.Transparency != "transparent", Cancelled: g.Status == "cancelled", MeetingURL: g.HangoutLink, URL: g.HTMLLink, Names: map[string]string{},
		Private: g.Visibility == "private" || g.Visibility == "confidential", Mine: "none"}
	if g.Organizer != nil {
		ev.Organizer = strings.ToLower(g.Organizer.Email)
		ev.Names[ev.Organizer] = g.Organizer.DisplayName
		if g.Organizer.Self {
			ev.Mine = "organizer"
		}
	}
	for _, a := range g.Attendees {
		ev.Attendees = append(ev.Attendees, strings.ToLower(a.Email))
		ev.Names[strings.ToLower(a.Email)] = a.DisplayName
		if a.Self && ev.Mine != "organizer" {
			ev.Mine = map[string]string{"accepted": "accepted", "tentative": "tentative", "declined": "declined"}[a.ResponseStatus]
		}
	}
	// A Zoom or Teams meeting added by a calendar's add-on is a conference's entry point: its video one is the link to join.
	if c, ok := g.ConferenceData.(map[string]any); ok && ev.MeetingURL == "" {
		points, _ := c["entryPoints"].([]any)
		for _, p := range points {
			if p, ok := p.(map[string]any); ok && p["entryPointType"] == "video" {
				ev.MeetingURL, _ = p["uri"].(string)
			}
		}
	}
	return ev
}

// Changes pages through events: a position is "p:" and a page token while a round is read,
// else the sync token its last page gave.
func (k googleCalendar) Changes(ctx context.Context, position string) ([]CalEvent, string, error) {
	q := url.Values{"maxResults": {"50"}}
	switch {
	case strings.HasPrefix(position, "p:"):
		q.Set("pageToken", position[2:])
	case position != "":
		q.Set("syncToken", position)
	default:
		q.Set("timeMin", k.e.Now().AddDate(0, 0, -30).UTC().Format(time.RFC3339))
	}
	var l struct {
		Items                        []googleEvent
		NextPageToken, NextSyncToken string
	}
	if err := k.e.api(ctx, k.c, "GET", calendarAPI+"/calendars/primary/events?"+q.Encode(), nil, &l); err != nil {
		return nil, position, err
	}
	out := make([]CalEvent, len(l.Items))
	for i, g := range l.Items {
		out[i] = g.event()
	}
	if l.NextPageToken != "" {
		return out, "p:" + l.NextPageToken, nil
	}
	return out, cmp.Or(l.NextSyncToken, position), nil
}

func (k googleCalendar) Busy(ctx context.Context, from, to time.Time) ([][2]time.Time, error) {
	var got struct {
		Calendars map[string]struct {
			Busy []struct{ Start, End string }
		}
	}
	if err := k.e.api(ctx, k.c, "POST", calendarAPI+"/freeBusy", map[string]any{"timeMin": from.UTC().Format(time.RFC3339), "timeMax": to.UTC().Format(time.RFC3339),
		"items": []map[string]string{{"id": "primary"}}}, &got); err != nil {
		return nil, err
	}
	var out [][2]time.Time
	for _, b := range got.Calendars["primary"].Busy {
		s, _ := time.Parse(time.RFC3339, b.Start)
		e, _ := time.Parse(time.RFC3339, b.End)
		out = append(out, [2]time.Time{s.UTC(), e.UTC()})
	}
	return out, nil
}

func (k googleCalendar) Put(ctx context.Context, ev CalEvent) (CalEvent, error) {
	g := googleEvent{Summary: ev.Subject, Description: ev.Description, Location: ev.Location}
	if ev.AllDay {
		g.Start, g.End = googleTime{Date: ev.Start.Format(time.DateOnly)}, googleTime{Date: ev.End.AddDate(0, 0, 1).Format(time.DateOnly)}
	} else {
		g.Start, g.End = googleTime{DateTime: ev.Start.UTC().Format(time.RFC3339)}, googleTime{DateTime: ev.End.UTC().Format(time.RFC3339)}
	}
	for _, a := range ev.Attendees {
		g.Attendees = append(g.Attendees, googleAttendee{Email: a})
	}
	if ev.Meeting == "meet" && ev.MeetingURL == "" {
		g.ConferenceData = map[string]any{"createRequest": map[string]any{"requestId": randomID(), "conferenceSolutionKey": map[string]string{"type": "hangoutsMeet"}}}
	}
	method, address := "POST", calendarAPI+"/calendars/primary/events?conferenceDataVersion=1&sendUpdates=all"
	if ev.ID != "" {
		method, address = "PATCH", calendarAPI+"/calendars/primary/events/"+url.PathEscape(ev.ID)+"?conferenceDataVersion=1&sendUpdates=all"
	}
	var got googleEvent
	if err := k.e.api(ctx, k.c, method, address, g, &got); err != nil {
		return ev, err
	}
	return got.event(), nil
}

func (k googleCalendar) Cancel(ctx context.Context, id string) error {
	err := k.e.api(ctx, k.c, "DELETE", calendarAPI+"/calendars/primary/events/"+url.PathEscape(id)+"?sendUpdates=all", nil, nil)
	if err == errGone {
		return nil
	}
	return err
}
