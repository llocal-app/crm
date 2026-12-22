package engine

import (
	"cmp"
	"context"
	"net/url"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

const graphAPI = "https://graph.microsoft.com/v1.0/me"

// Outlook's calendar --------------------------------------------------------------------------

type outlookCalendar struct {
	e       *Engine
	c       *base.Conn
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
	Organizer *struct {
		EmailAddress struct {
			Name    string `json:"name,omitempty"`
			Address string `json:"address"`
		} `json:"emailAddress"`
	} `json:"organizer,omitempty"`
	Sensitivity    string `json:"sensitivity,omitempty"`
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
			ev.Description = base.HTMLText(ev.Description)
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
		return nil, "", base.ErrGone
	}
	var p struct {
		Value     []graphEvent
		NextLink  string `json:"@odata.nextLink"`
		DeltaLink string `json:"@odata.deltaLink"`
	}
	if err := k.e.Call(ctx, k.c, "GET", position, nil, &p, "Prefer", "odata.maxpagesize=50"); err != nil {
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
	if err := k.e.Call(ctx, k.c, "POST", graphAPI+"/calendar/getSchedule", map[string]any{"schedules": []string{k.address}, "startTime": at(from), "endTime": at(to),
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
	if err := k.e.Call(ctx, k.c, method, address, g, &got, "Prefer", `outlook.timezone="UTC"`); err != nil {
		return ev, err
	}
	return got.event(), nil
}

func (k outlookCalendar) Cancel(ctx context.Context, id string) error {
	err := k.e.Call(ctx, k.c, "DELETE", graphAPI+"/events/"+url.PathEscape(id), nil, nil)
	if err == base.ErrGone {
		return nil
	}
	return err
}
