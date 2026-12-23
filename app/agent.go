package app

import (
	"context"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
)

func (a *api) checklist() {
	a.Checklist = func(ctx context.Context, v *base.Viewer) ([]app.Step, error) {
		apps, err := a.e.Apps(ctx, v)
		if err != nil {
			return nil, err
		}
		channels, err := a.e.TeamsChannels(ctx, v)
		if err != nil {
			return nil, err
		}
		data, err := a.Moving(ctx, v, "crm-migrate-salesforce", "crm-migrate-hubspot", "crm-migrate-zendesk", "crm-import-spreadsheet")
		if err != nil {
			return nil, err
		}
		mail := app.Step{Key: "mail", Skills: []string{"crm-connect-google", "crm-connect-microsoft", "crm-connect-mailbox"}}
		chat := app.Step{Key: "chat", Skills: []string{"crm-connect-slack", "crm-connect-microsoft"}}
		zoom := app.Step{Key: "zoom", Skills: []string{"crm-connect-zoom"}}
		for _, x := range apps {
			into := map[string]*app.Step{"google": &mail, "microsoft": &mail, "slack": &chat, "zoom": &zoom}[x.Kind]
			if x.State == "ready" && !into.Done {
				into.Done, into.By, into.At = true, x.Kind, x.TestedAt
			}
		}
		if !mail.Done {
			mine, err := a.e.Engine.Connections(ctx, v)
			if err != nil {
				return nil, err
			}
			for _, c := range mine {
				if c.System == "imap" && c.State == "connected" {
					mail.Done, mail.By, mail.At = true, c.System, &c.ConnectedAt
				}
			}
		}
		if len(channels) > 0 && !chat.Done {
			chat.Done, chat.By = true, "teams"
		}
		team, err := a.Team(ctx, "crm-agent-setup")
		return append([]app.Step{data, mail, chat, zoom}, team...), err
	}
}
