package engine

import (
	"cmp"
	"context"
	"crypto/rand"
	"net/url"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Google Calendar ---------------------------------------------------------------------------

const calendarAPI = "https://www.googleapis.com/calendar/v3"

type googleCalendar struct {
	e *Engine
	c *base.Conn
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
	if err := k.e.Call(ctx, k.c, "GET", calendarAPI+"/calendars/primary/events?"+q.Encode(), nil, &l); err != nil {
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
	if err := k.e.Call(ctx, k.c, "POST", calendarAPI+"/freeBusy", map[string]any{"timeMin": from.UTC().Format(time.RFC3339), "timeMax": to.UTC().Format(time.RFC3339),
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
	if err := k.e.Call(ctx, k.c, method, address, g, &got); err != nil {
		return ev, err
	}
	return got.event(), nil
}

func (k googleCalendar) Cancel(ctx context.Context, id string) error {
	err := k.e.Call(ctx, k.c, "DELETE", calendarAPI+"/calendars/primary/events/"+url.PathEscape(id)+"?sendUpdates=all", nil, nil)
	if err == base.ErrGone {
		return nil
	}
	return err
}

func randomID() string { return strings.ToLower(rand.Text()) }
