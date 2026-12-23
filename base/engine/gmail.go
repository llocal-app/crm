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

	"github.com/llocal-app/crm/base/i18n"
)

const gmailAPI = "https://gmail.googleapis.com/gmail/v1/users/me"

type gmail struct {
	e       *Engine
	c       *Conn
	address string
}

func (g gmail) Start(ctx context.Context) (string, error) {
	var p struct{ HistoryID string }
	err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/profile", nil, &p)
	return p.HistoryID, err
}

func (g gmail) Fetch(ctx context.Context, position string) ([]Message, string, error) {
	var h struct {
		History []struct {
			ID            string
			MessagesAdded []struct{ Message struct{ ID string } }
		}
		HistoryID     string
		NextPageToken string
	}
	if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/history?"+url.Values{"startHistoryId": {position}, "historyTypes": {"messageAdded"},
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
	if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages?"+q.Encode(), nil, &l); err != nil {
		return nil, page, err
	}
	ids := make([]string, len(l.Messages))
	for i, m := range l.Messages {
		ids[i] = m.ID
	}
	got, err := g.messages(ctx, ids)
	return got, l.NextPageToken, err
}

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
		if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(id)+"?format=full", nil, &raw); err == ErrGone {
			continue
		} else if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(raw.LabelIDs, func(l string) bool { return slices.Contains(notMail, l) }) {
			continue
		}
		m := Message{Key: raw.ID, Thread: "gmail:" + raw.ThreadID, URL: "https://mail.google.com/mail/?authuser=" + url.QueryEscape(g.address) + "#all/" + raw.ThreadID, Headers: map[string]string{},
			Filed: slices.ContainsFunc(raw.LabelIDs, func(l string) bool { return slices.Contains(filedUnder, l) }), Sent: slices.Contains(raw.LabelIDs, "SENT")}
		results := ""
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
			case "reply-to":
				m.ReplyTo = v
			case "auto-submitted", "precedence", "x-autoreply", "x-autorespond", "x-loop", "list-id", "list-unsubscribe":
				m.Headers[h.Name] = v
			case "content-type":
				m.ContentType = v
			case "authentication-results":
				results = cmp.Or(results, v)
			}
		}
		m.Vouched = vouched(results, m.sender(), "mx.google.com") || m.sender() == g.address && slices.Contains(raw.LabelIDs, "SENT")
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
		m.Text = Cut(cmp.Or(plain, HTMLText(html)), 1<<20)
		if size += len(m.Text); len(out) > 0 && size > fetchBytes {
			break
		}
		out = append(out, m)
	}
	return out, nil
}

var (
	notMail    = []string{"DRAFT", "CHAT", "SPAM", "TRASH"}
	filedUnder = []string{"CATEGORY_UPDATES", "CATEGORY_PROMOTIONS", "CATEGORY_SOCIAL", "CATEGORY_FORUMS"}
)

func unbase(data string) string {
	raw, err := base64.URLEncoding.DecodeString(data)
	if err != nil {
		raw, _ = base64.RawURLEncoding.DecodeString(data)
	}
	return string(raw)
}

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

func (g gmail) sendsAs(ctx context.Context) ([]SendsAs, error) {
	var l struct {
		SendAs []struct {
			SendAsEmail, DisplayName, VerificationStatus string
			IsPrimary, IsDefault                         bool
		}
	}
	err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/settings/sendAs", nil, &l)
	var out []SendsAs
	for _, a := range l.SendAs {
		if address := strings.ToLower(a.SendAsEmail); (a.IsPrimary || a.VerificationStatus == "accepted") && EmailForm.MatchString(address) {
			out = append(out, SendsAs{Address: address, Name: a.DisplayName, Default: a.IsDefault})
		}
	}
	return out, err
}

func (g gmail) Send(ctx context.Context, m Message) (string, error) {
	// Gmail sends it under an id of its own, and a relay behind it under a third. This one an answer names whichever it answers.
	if len(m.References) == 0 {
		m.References = []string{m.ID}
	}
	thread := ""
	if m.InReplyTo != "" {
		var l struct{ Messages []struct{ ThreadID string } }
		if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages?"+url.Values{"q": {"rfc822msgid:" + strings.Trim(m.InReplyTo, "<>")}, "maxResults": {"1"}}.Encode(), nil, &l); err != nil {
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
	err := g.e.Call(ctx, g.c, "POST", "https://gmail.googleapis.com/upload/gmail/v1/users/me/messages/send?uploadType=multipart", pr, &sent,
		"Content-Type", "multipart/related; boundary="+form.Boundary())
	pr.Close()
	if err != nil {
		return "", err
	}
	var kept struct{ Payload gmailPart }
	if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(sent.ID)+"?format=metadata&metadataHeaders=Message-ID", nil, &kept); err != nil {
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
		if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages?"+url.Values{"q": {"rfc822msgid:" + strings.Trim(key, "<>")}, "maxResults": {"1"}}.Encode(), nil, &l); err != nil {
			return nil, err
		}
		if len(l.Messages) == 0 {
			return nil, Refusing(404, i18n.T("mailbox.gone", "The mailbox no longer has that message."))
		}
		key = l.Messages[0].ID
	}
	var raw struct{ Raw string }
	if err := g.e.Call(ctx, g.c, "GET", gmailAPI+"/messages/"+url.PathEscape(key)+"?format=raw", nil, &raw); err != nil {
		return nil, err
	}
	return io.NopCloser(base64.NewDecoder(base64.URLEncoding, strings.NewReader(raw.Raw))), nil
}
