package engine

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Microsoft 365: mail and calendar through Graph's delta, as docs/integrations/MICROSOFT.md has the calls.

const graphAPI = "https://graph.microsoft.com/v1.0/me"

// graphSelect is what a message is read with: never its formatted body.
const graphSelect = "id,internetMessageId,conversationId,subject,from,toRecipients,ccRecipients,receivedDateTime,body,hasAttachments,webLink,isDraft,internetMessageHeaders"

type outlook struct {
	e       *Engine
	c       *conn
	address string
}

type graphAddress struct {
	EmailAddress struct {
		Name    string `json:"name,omitempty"`
		Address string `json:"address"`
	} `json:"emailAddress"`
}

type graphMessage struct {
	ID                     string
	InternetMessageID      string
	ConversationID         string
	Subject                string
	From                   *graphAddress
	ToRecipients           []graphAddress
	CcRecipients           []graphAddress
	ReceivedDateTime       time.Time
	Body                   struct{ ContentType, Content string }
	HasAttachments         bool
	WebLink                string
	IsDraft                bool
	InternetMessageHeaders []struct{ Name, Value string }
	Removed                any `json:"@removed"`
}

type graphPage struct {
	Value     []graphMessage
	NextLink  string `json:"@odata.nextLink"`
	DeltaLink string `json:"@odata.deltaLink"`
}

func (o outlook) message(g graphMessage) Message {
	m := Message{ID: g.InternetMessageID, Subject: g.Subject, Date: g.ReceivedDateTime.UTC(), Key: g.ID, Thread: "graph:" + g.ConversationID, URL: g.WebLink, Headers: map[string]string{}}
	if g.From != nil {
		m.From, m.Name = g.From.EmailAddress.Address, g.From.EmailAddress.Name
	}
	for _, a := range g.ToRecipients {
		m.To = append(m.To, strings.ToLower(a.EmailAddress.Address))
	}
	for _, a := range g.CcRecipients {
		m.Cc = append(m.Cc, strings.ToLower(a.EmailAddress.Address))
	}
	for _, h := range g.InternetMessageHeaders {
		switch v := strings.TrimSpace(h.Value); strings.ToLower(h.Name) {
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
	m.Text = g.Body.Content
	if strings.EqualFold(g.Body.ContentType, "html") {
		m.Text = htmlText(m.Text)
	}
	m.Text = cut(m.Text, 1<<20)
	return m
}

// files are a message's attachments, each read as a stream when it is opened.
func (o outlook) files(ctx context.Context, id string) ([]Attachment, error) {
	var l struct {
		Value []struct {
			ID, Name string
			Size     int64
		}
	}
	base := graphAPI + "/messages/" + url.PathEscape(id) + "/attachments"
	if err := o.e.api(ctx, o.c, "GET", base+"?$select=id,name,size", nil, &l); err != nil {
		return nil, err
	}
	var out []Attachment
	for _, a := range l.Value {
		address := base + "/" + url.PathEscape(a.ID) + "/$value"
		out = append(out, Attachment{a.Name, a.Size, func() (io.ReadCloser, error) {
			resp, err := o.e.send(ctx, o.c, "GET", address, nil)
			if err != nil {
				return nil, err
			}
			return resp.Body, nil
		}})
	}
	return out, nil
}

// read is one page of messages at an address Graph gave or the CRM made, which must be Graph's.
func (o outlook) read(ctx context.Context, address string) (graphPage, error) {
	var p graphPage
	if u, err := url.Parse(address); err != nil || u.Host != "graph.microsoft.com" || u.Scheme != "https" {
		return p, fmt.Errorf("Graph gave an address that is not its own")
	}
	err := o.e.api(ctx, o.c, "GET", address, nil, &p, "Prefer", fmt.Sprintf(`odata.maxpagesize=%d, outlook.body-content-type="text"`, fetchMost))
	return p, err
}

func (o outlook) keep(ctx context.Context, p graphPage) ([]Message, error) {
	var out []Message
	size := 0
	for _, g := range p.Value {
		if g.Removed != nil || g.IsDraft || g.InternetMessageID == "" {
			continue
		}
		m := o.message(g)
		if g.HasAttachments {
			files, err := o.files(ctx, g.ID)
			if err != nil {
				return nil, err
			}
			m.Files = files
		}
		if size += len(m.Text); len(out) > 0 && size > fetchBytes {
			break
		}
		out = append(out, m)
	}
	return out, nil
}

// folders are the folders a position follows: what arrives, and what is sent.
var folders = []string{"inbox", "sentitems"}

// Start follows each folder's delta from now: an empty first round, and its delta link.
func (o outlook) Start(ctx context.Context) (string, error) {
	position := map[string]string{}
	for _, f := range folders {
		next := graphAPI + "/mailFolders/" + f + "/messages/delta?" + url.Values{"$select": {graphSelect},
			"$filter": {"receivedDateTime ge " + o.e.Now().UTC().Format(time.RFC3339)}}.Encode()
		for next != "" {
			p, err := o.read(ctx, next)
			if err != nil {
				return "", err
			}
			next, position[f] = p.NextLink, p.DeltaLink
		}
	}
	raw, _ := json.Marshal(position)
	return string(raw), nil
}

// Fetch reads a page of each folder's delta that has one, and keeps each folder's next link.
func (o outlook) Fetch(ctx context.Context, position string) ([]Message, string, error) {
	links := map[string]string{}
	if err := json.Unmarshal([]byte(position), &links); err != nil {
		return nil, position, errGone
	}
	var out []Message
	for _, f := range folders {
		if links[f] == "" {
			return nil, position, errGone
		}
		p, err := o.read(ctx, links[f])
		if err != nil {
			return nil, position, err
		}
		got, err := o.keep(ctx, p)
		if err != nil {
			return nil, position, err
		}
		for i := range got {
			got[i].Sent = f == "sentitems"
		}
		out = append(out, got...)
		links[f] = cmp.Or(p.NextLink, p.DeltaLink, links[f])
	}
	raw, _ := json.Marshal(links)
	return out, string(raw), nil
}

func (o outlook) Window(ctx context.Context, from, to time.Time, page string) ([]Message, string, error) {
	if page == "" {
		page = graphAPI + "/messages?" + url.Values{"$select": {graphSelect}, "$top": {fmt.Sprint(fetchMost)}, "$orderby": {"receivedDateTime desc"},
			"$filter": {fmt.Sprintf("receivedDateTime ge %s and receivedDateTime lt %s", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))}}.Encode()
	}
	p, err := o.read(ctx, page)
	if err != nil {
		return nil, page, err
	}
	got, err := o.keep(ctx, p)
	return got, p.NextLink, err
}

// Send writes the message as a draft (a reply's in its thread, by createReply), attaches its
// files, and sends it: a draft is how Graph says which Message-ID a message goes with.
func (o outlook) Send(ctx context.Context, m Message) (string, error) {
	recipients := func(list []string) []graphAddress {
		out := make([]graphAddress, len(list))
		for i, a := range list {
			out[i].EmailAddress.Address = a
		}
		return out
	}
	draft := map[string]any{"subject": strings.Join(strings.Fields(m.Subject), " "), "body": map[string]string{"contentType": "text", "content": m.Text},
		"toRecipients": recipients(m.To), "ccRecipients": recipients(m.Cc), "bccRecipients": recipients(m.Bcc)}
	var headers []map[string]string
	for k, v := range m.Headers {
		if strings.HasPrefix(strings.ToLower(k), "x-") {
			headers = append(headers, map[string]string{"name": k, "value": v})
		}
	}
	var made graphMessage
	if m.InReplyTo != "" {
		var found graphPage
		if err := o.e.api(ctx, o.c, "GET", graphAPI+"/messages?"+url.Values{"$filter": {"internetMessageId eq '" + strings.ReplaceAll(m.InReplyTo, "'", "''") + "'"}, "$select": {"id"}}.Encode(), nil, &found); err != nil {
			return "", err
		}
		if len(found.Value) == 1 {
			if err := o.e.api(ctx, o.c, "POST", graphAPI+"/messages/"+url.PathEscape(found.Value[0].ID)+"/createReply", map[string]any{}, &made); err != nil {
				return "", err
			}
			if err := o.e.api(ctx, o.c, "PATCH", graphAPI+"/messages/"+url.PathEscape(made.ID), draft, &made); err != nil {
				return "", err
			}
		}
	}
	if made.ID == "" {
		if len(headers) > 0 {
			draft["internetMessageHeaders"] = headers
		}
		if err := o.e.api(ctx, o.c, "POST", graphAPI+"/messages", draft, &made); err != nil {
			return "", err
		}
	}
	for _, f := range m.Files {
		if err := o.attach(ctx, made.ID, f); err != nil {
			return "", err
		}
	}
	if err := o.e.api(ctx, o.c, "POST", graphAPI+"/messages/"+url.PathEscape(made.ID)+"/send", nil, nil); err != nil {
		return "", err
	}
	return cmp.Or(made.InternetMessageID, m.ID), nil
}

// attach puts a file on a draft: under 3 MB in one call; from 3 MB to the CRM's largest file
// through an upload session, in pieces of at most 4 MB sent to the session's own address,
// which carries its own authority and is sent no token.
func (o outlook) attach(ctx context.Context, draft string, f Attachment) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	base := graphAPI + "/messages/" + url.PathEscape(draft) + "/attachments"
	if f.Size < 3<<20 {
		raw, err := io.ReadAll(io.LimitReader(r, 3<<20))
		if err != nil {
			return err
		}
		return o.e.api(ctx, o.c, "POST", base, map[string]string{"@odata.type": "#microsoft.graph.fileAttachment", "name": f.Name, "contentBytes": base64.StdEncoding.EncodeToString(raw)}, &struct{}{})
	}
	var session struct{ UploadURL string }
	if err := o.e.api(ctx, o.c, "POST", base+"/createUploadSession", map[string]any{"AttachmentItem": map[string]any{"attachmentType": "file", "name": f.Name, "size": f.Size}}, &session); err != nil {
		return err
	}
	if u, err := url.Parse(session.UploadURL); err != nil || u.Scheme != "https" || u.Host != "outlook.office.com" {
		return fmt.Errorf("Graph gave an upload address that is not Outlook's own")
	}
	piece := make([]byte, 4<<20)
	for at := int64(0); at < f.Size; {
		n, err := io.ReadFull(r, piece[:min(int64(len(piece)), f.Size-at)])
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, session.UploadURL, bytes.NewReader(piece[:n]))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", at, at+int64(n)-1, f.Size))
		resp, err := o.e.provider("microsoft").Do(req)
		if err != nil {
			return fmt.Errorf("microsoft could not be reached: %w", err)
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if resp.StatusCode != 200 && resp.StatusCode != 201 {
			return fmt.Errorf("microsoft answered %d to a piece of %s", resp.StatusCode, f.Name)
		}
		at += int64(n)
	}
	return nil
}

func (o outlook) Raw(ctx context.Context, key string) (io.ReadCloser, error) {
	if strings.HasPrefix(key, "<") {
		var found graphPage
		if err := o.e.api(ctx, o.c, "GET", graphAPI+"/messages?"+url.Values{"$filter": {"internetMessageId eq '" + strings.ReplaceAll(key, "'", "''") + "'"}, "$select": {"id"}}.Encode(), nil, &found); err != nil {
			return nil, err
		}
		if len(found.Value) == 0 {
			return nil, refuse(404, "The mailbox no longer has that message.")
		}
		key = found.Value[0].ID
	}
	resp, err := o.e.send(ctx, o.c, "GET", graphAPI+"/messages/"+url.PathEscape(key)+"/$value", nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Outlook's calendar --------------------------------------------------------------------------

type outlookCalendar struct {
	e       *Engine
	c       *conn
	address string
}

type graphTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

func (t graphTime) at() time.Time {
	d, err := time.Parse("2006-01-02T15:04:05.9999999", t.DateTime)
	if err != nil {
		d, _ = time.Parse(time.RFC3339, t.DateTime)
	}
	return d.UTC()
}

type graphEvent struct {
	ID      string `json:"id,omitempty"`
	Subject string `json:"subject"`
	Body    *struct {
		ContentType string `json:"contentType"`
		Content     string `json:"content"`
	} `json:"body,omitempty"`
	Start    graphTime `json:"start"`
	End      graphTime `json:"end"`
	IsAllDay bool      `json:"isAllDay"`
	ShowAs   string    `json:"showAs,omitempty"`
	Location *struct {
		DisplayName string `json:"displayName"`
	} `json:"location,omitempty"`
	Attendees []struct {
		EmailAddress struct {
			Address string `json:"address"`
			Name    string `json:"name,omitempty"`
		} `json:"emailAddress"`
		Type string `json:"type"`
	} `json:"attendees,omitempty"`
	Organizer      *graphAddress `json:"organizer,omitempty"`
	Sensitivity    string        `json:"sensitivity,omitempty"`
	ResponseStatus *struct {
		Response string `json:"response"`
	} `json:"responseStatus,omitempty"`
	IsCancelled           bool   `json:"isCancelled,omitempty"`
	IsOnlineMeeting       bool   `json:"isOnlineMeeting,omitempty"`
	OnlineMeetingProvider string `json:"onlineMeetingProvider,omitempty"`
	OnlineMeeting         *struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting,omitempty"`
	WebLink string `json:"webLink,omitempty"`
	Removed any    `json:"@removed,omitempty"`
}

func (g graphEvent) event() CalEvent {
	ev := CalEvent{ID: g.ID, Subject: g.Subject, Start: g.Start.at(), End: g.End.at(), AllDay: g.IsAllDay, Busy: g.ShowAs != "free", Cancelled: g.IsCancelled || g.Removed != nil, URL: g.WebLink,
		Names: map[string]string{}, Private: g.Sensitivity == "private" || g.Sensitivity == "personal" || g.Sensitivity == "confidential", Mine: "none"}
	if g.ResponseStatus != nil {
		ev.Mine = cmp.Or(map[string]string{"organizer": "organizer", "accepted": "accepted", "tentativelyAccepted": "tentative", "declined": "declined"}[g.ResponseStatus.Response], "none")
	}
	if g.Body != nil {
		ev.Description = g.Body.Content
		if strings.EqualFold(g.Body.ContentType, "html") {
			ev.Description = htmlText(ev.Description)
		}
	}
	if g.Location != nil {
		ev.Location = g.Location.DisplayName
	}
	if g.Organizer != nil {
		ev.Organizer = strings.ToLower(g.Organizer.EmailAddress.Address)
		ev.Names[ev.Organizer] = g.Organizer.EmailAddress.Name
	}
	if g.OnlineMeeting != nil {
		ev.MeetingURL = g.OnlineMeeting.JoinURL
	}
	for _, a := range g.Attendees {
		ev.Attendees = append(ev.Attendees, strings.ToLower(a.EmailAddress.Address))
		ev.Names[strings.ToLower(a.EmailAddress.Address)] = a.EmailAddress.Name
	}
	return ev
}

func (k outlookCalendar) Changes(ctx context.Context, position string) ([]CalEvent, string, error) {
	if position == "" {
		now := k.e.Now().UTC()
		position = graphAPI + "/calendarView/delta?" + url.Values{"startDateTime": {now.AddDate(0, 0, -30).Format(time.RFC3339)}, "endDateTime": {now.AddDate(1, 0, 0).Format(time.RFC3339)}}.Encode()
	}
	if u, err := url.Parse(position); err != nil || u.Host != "graph.microsoft.com" {
		return nil, "", errGone
	}
	var p struct {
		Value     []graphEvent
		NextLink  string `json:"@odata.nextLink"`
		DeltaLink string `json:"@odata.deltaLink"`
	}
	if err := k.e.api(ctx, k.c, "GET", position, nil, &p, "Prefer", "odata.maxpagesize=50"); err != nil {
		return nil, position, err
	}
	out := make([]CalEvent, len(p.Value))
	for i, g := range p.Value {
		out[i] = g.event()
	}
	return out, cmp.Or(p.NextLink, p.DeltaLink, position), nil
}

func (k outlookCalendar) Busy(ctx context.Context, from, to time.Time) ([][2]time.Time, error) {
	var got struct {
		Value []struct {
			ScheduleItems []struct {
				Status     string
				Start, End graphTime
			}
		}
	}
	at := func(t time.Time) graphTime { return graphTime{t.UTC().Format("2006-01-02T15:04:05"), "UTC"} }
	if err := k.e.api(ctx, k.c, "POST", graphAPI+"/calendar/getSchedule", map[string]any{"schedules": []string{k.address}, "startTime": at(from), "endTime": at(to),
		"availabilityViewInterval": 15}, &got, "Prefer", `outlook.timezone="UTC"`); err != nil {
		return nil, err
	}
	var out [][2]time.Time
	for _, s := range got.Value {
		for _, i := range s.ScheduleItems {
			if i.Status != "free" {
				out = append(out, [2]time.Time{i.Start.at(), i.End.at()})
			}
		}
	}
	return out, nil
}

func (k outlookCalendar) Put(ctx context.Context, ev CalEvent) (CalEvent, error) {
	g := map[string]any{"subject": ev.Subject, "body": map[string]string{"contentType": "text", "content": ev.Description},
		"start": graphTime{ev.Start.UTC().Format("2006-01-02T15:04:05"), "UTC"}, "end": graphTime{ev.End.UTC().Format("2006-01-02T15:04:05"), "UTC"}, "isAllDay": ev.AllDay}
	if ev.Location != "" {
		g["location"] = map[string]string{"displayName": ev.Location}
	}
	var attendees []map[string]any
	for _, a := range ev.Attendees {
		attendees = append(attendees, map[string]any{"emailAddress": map[string]string{"address": a}, "type": "required"})
	}
	if attendees != nil {
		g["attendees"] = attendees
	}
	if ev.Meeting == "teams" && ev.MeetingURL == "" {
		g["isOnlineMeeting"], g["onlineMeetingProvider"] = true, "teamsForBusiness"
	}
	method, address := "POST", graphAPI+"/events"
	if ev.ID != "" {
		method, address = "PATCH", graphAPI+"/events/"+url.PathEscape(ev.ID)
	}
	var got graphEvent
	if err := k.e.api(ctx, k.c, method, address, g, &got, "Prefer", `outlook.timezone="UTC"`); err != nil {
		return ev, err
	}
	return got.event(), nil
}

func (k outlookCalendar) Cancel(ctx context.Context, id string) error {
	err := k.e.api(ctx, k.c, "DELETE", graphAPI+"/events/"+url.PathEscape(id), nil, nil)
	if err == errGone {
		return nil
	}
	return err
}
