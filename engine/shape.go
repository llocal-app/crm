package engine

import "github.com/llocal-app/crm/base/define"

var shape = define.App{
	Roles: []define.Role{
		{Name: "manager", May: "create read edit delete"},
		{Name: "sales", May: "create read edit"},
		{Name: "support", May: "create read edit"},
		{Name: "viewer", May: "read"},
	},
	Tabs: []define.Tabs{{Group: "sales"}, {Group: "service"}},
	Stages: map[string]define.Kind{
		"open": define.Open, "won": define.Done, "lost": define.Lost,
		"new": define.Open, "pending": define.Open, "on_hold": define.Open,
		"solved": {Over: true}, "closed": {Over: true, Ended: true, Aside: true},
	},
}
