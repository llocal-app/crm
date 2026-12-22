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

	"github.com/llocal-app/crm/base/i18n"
)

// Microsoft 365: mail and calendar through Graph's delta, as docs/integrations/MICROSOFT.md has the calls.

const graphAPI = "https://graph.microsoft.com/v1.0/me"

// graphSelect is what a message is read with: never its formatted body.
const graphSelect = "id,internetMessageId,conversationId,subject,from,toRecipients,ccRecipients,receivedDateTime,body,hasAttachments,webLink,isDraft,internetMessageHeaders"

type outlook struct {
	e       *Engine
	c       *Conn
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
	results, inside := "", ""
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
		case "authentication-results":
			results = cmp.Or(results, v)
		case "x-ms-exchange-organization-authas":
			inside = cmp.Or(inside, v)
		}
	}
	m.Vouched = vouched(results, m.sender(), "") || inside == "Internal"
	m.Text = g.Body.Content
	if strings.EqualFold(g.Body.ContentType, "html") {
		m.Text = HTMLText(m.Text)
	}
	m.Text = Cut(m.Text, 1<<20)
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
	if err := o.e.Call(ctx, o.c, "GET", base+"?$select=id,name,size", nil, &l); err != nil {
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
	err := o.e.Call(ctx, o.c, "GET", address, nil, &p, "Prefer", fmt.Sprintf(`odata.maxpagesize=%d, outlook.body-content-type="text"`, fetchMost))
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
		return nil, position, ErrGone
	}
	var out []Message
	for _, f := range folders {
		if links[f] == "" {
			return nil, position, ErrGone
		}
		p, err := o.read(ctx, links[f])
		if err != nil {
			return nil, position, err
		}
		got, err := o.keep(ctx, p)
		if err != nil {
			return nil, position, err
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
		if err := o.e.Call(ctx, o.c, "GET", graphAPI+"/messages?"+url.Values{"$filter": {"internetMessageId eq '" + strings.ReplaceAll(m.InReplyTo, "'", "''") + "'"}, "$select": {"id"}}.Encode(), nil, &found); err != nil {
			return "", err
		}
		if len(found.Value) == 1 {
			if err := o.e.Call(ctx, o.c, "POST", graphAPI+"/messages/"+url.PathEscape(found.Value[0].ID)+"/createReply", map[string]any{}, &made); err != nil {
				return "", err
			}
			if err := o.e.Call(ctx, o.c, "PATCH", graphAPI+"/messages/"+url.PathEscape(made.ID), draft, &made); err != nil {
				return "", err
			}
		}
	}
	if made.ID == "" {
		if len(headers) > 0 {
			draft["internetMessageHeaders"] = headers
		}
		if err := o.e.Call(ctx, o.c, "POST", graphAPI+"/messages", draft, &made); err != nil {
			return "", err
		}
	}
	for _, f := range m.Files {
		if err := o.attach(ctx, made.ID, f); err != nil {
			return "", err
		}
	}
	if err := o.e.Call(ctx, o.c, "POST", graphAPI+"/messages/"+url.PathEscape(made.ID)+"/send", nil, nil); err != nil {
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
		return o.e.Call(ctx, o.c, "POST", base, map[string]string{"@odata.type": "#microsoft.graph.fileAttachment", "name": f.Name, "contentBytes": base64.StdEncoding.EncodeToString(raw)}, &struct{}{})
	}
	var session struct{ UploadURL string }
	if err := o.e.Call(ctx, o.c, "POST", base+"/createUploadSession", map[string]any{"AttachmentItem": map[string]any{"attachmentType": "file", "name": f.Name, "size": f.Size}}, &session); err != nil {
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
		resp, err := o.e.Provider("microsoft").Do(req)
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
		if err := o.e.Call(ctx, o.c, "GET", graphAPI+"/messages?"+url.Values{"$filter": {"internetMessageId eq '" + strings.ReplaceAll(key, "'", "''") + "'"}, "$select": {"id"}}.Encode(), nil, &found); err != nil {
			return nil, err
		}
		if len(found.Value) == 0 {
			return nil, Refusing(404, i18n.T("mailbox.gone", "The mailbox no longer has that message."))
		}
		key = found.Value[0].ID
	}
	resp, err := o.e.send(ctx, o.c, "GET", graphAPI+"/messages/"+url.PathEscape(key)+"/$value", nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}
