// Command zendesk fills a Zendesk trial with Alderwood Kitchen Co.'s support desk
// (scripts/seed/alderwood), says what the desk holds, and adds a note to one ticket to prove
// a pull of what changed. It reads its credentials from the environment:
//
//	ZENDESK_ADDRESS    acme.zendesk.com
//	ZENDESK_CLIENT_ID  an OAuth client's identifier, made by an admin, allowed read and write
//	ZENDESK_SECRET     and its secret
//
// or, with -crm and a CRM's data folder, borrows the OAuth client that CRM pulls with
// (unsealed in memory with the CRM_SEAL_KEY it runs with, never shown).
//
// It makes the organizations of the customers who wrote in, their people as end users, 40
// tickets imported with their history (each request in its requester's words, the internal
// notes and public replies of the admin the client acts as, statuses, priorities, types and
// tags, dated over the last six months), three macros, and a help center category with two
// sections of articles where the plan has a help center. Imports trigger nothing, so nobody is
// mailed. A run makes only what the desk lacks: organizations by external id (their domain),
// people by mail, tickets by external id (AKC-2101 on), macros, categories, sections and
// articles by title. -clear removes all of it, tickets and people for good, and what the first
// version of this seed made (Granite Works and its belt).
//
//	go run ./scripts/seed/zendesk [-crm folder] [-look | -change | -clear]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/scripts/seed/alderwood"
)

var zd *alderwood.Client

// earlier is what the first version of this seed made, which -clear takes too, by name.
var earlier = struct{ orgs, emails, titles []string }{[]string{"Granite Works", "Prairie Seed", "LP Holdings", "Medicine Bow Clinic"},
	[]string{"kit@granite.example", "lou@medbow.example", "mo@prairieseed.example"},
	[]string{"Belt shipped", "Tag urgent", "Close solved after 4 days", "Open urgent", "Standard", "Belts", "region"}}

var macros = []struct{ title, comment, status string }{
	{"Technician on the way", "A technician is on the way and will call you when he’s ten minutes out.", "open"},
	{"Waiting on parts", "The part is ordered. We’ll book the visit as soon as it arrives, usually within three working days.", "hold"},
	{"Repair done", "The repair is done. If anything isn’t right, just reply here; otherwise this ticket closes in four days.", "solved"},
}

var guide = []struct {
	section  string
	articles [][2]string
}{
	{"Cleaning and upkeep", [][2]string{
		{"Descaling a combi oven", "<p>Run the descaling program once a week, or when the oven shows a scale warning. Use the descaler the maker names; anything else voids the warranty.</p><p>Leave the door shut until the program ends: it takes about two hours.</p>"},
		{"Cleaning an ice machine", "<p>Clean and sanitize the ice machine every six months, more often in a kitchen with flour or grease in the air. Empty the bin, run the clean cycle with ice machine cleaner, then the sanitize cycle.</p><p>Change the water filter at the same time.</p>"},
		{"Keeping a walk-in cold", "<p>Keep the door shut and the strip curtain whole. Brush the condenser coil every month, and leave a hand’s width of space around the evaporator so air can move.</p><p>If the door frame frosts, call us: the frame heater may have failed.</p>"},
	}},
	{"Service and warranty", [][2]string{
		{"How the service plans work", "<p>The Basic plan is two preventive visits a year. The Priority plan adds same-day repair visits and no charge for labor.</p><p>Ask us which one suits your kitchen.</p>"},
		{"What the warranty covers", "<p>New equipment carries the maker’s warranty, usually two years on parts and labor. We register it on the day of the install.</p><p>Wear parts such as gaskets, filters and grates aren’t covered.</p>"},
	}},
}

const category = "Equipment care"

func main() {
	crm := flag.String("crm", "", "a CRM's data folder, whose Zendesk client is borrowed")
	look := flag.Bool("look", false, "say what the desk holds: each kind's count, the tickets by status")
	change := flag.Bool("change", false, "add an internal note to one ticket, to prove a pull of what changed")
	clear := flag.Bool("clear", false, "remove what the seed made, so it can be run again")
	flag.Parse()
	c := alderwood.Credentials{Address: os.Getenv("ZENDESK_ADDRESS"), ClientID: os.Getenv("ZENDESK_CLIENT_ID"), Secret: os.Getenv("ZENDESK_SECRET")}
	if *crm != "" {
		c = alderwood.Borrow(*crm, "zendesk")
	}
	if c.Address == "" || c.ClientID == "" || c.Secret == "" {
		log.Fatal("set ZENDESK_ADDRESS, ZENDESK_CLIENT_ID and ZENDESK_SECRET, or name a CRM's data folder with -crm (one that pulls with an OAuth client)")
	}
	base := alderwood.Base(c.Address, ".zendesk.com")
	// A trial's limit is a few hundred calls a minute.
	zd = &alderwood.Client{Base: base, Every: 250 * time.Millisecond, Token: alderwood.Grant(base+"/oauth/tokens",
		url.Values{"grant_type": {"client_credentials"}, "client_id": {c.ClientID}, "client_secret": {c.Secret}, "scope": {"read write"}})}
	w := alderwood.Make(time.Now())
	switch {
	case *look:
		holds()
	case *clear:
		remove(w)
	case *change:
		for _, t := range list("/api/v2/incremental/tickets/cursor?start_time=0", "tickets") {
			if t["external_id"] == w.Tickets[4].Number && t["status"] != "deleted" {
				note := "Called to check the repair held. All good, at " + time.Now().Format("15:04:05") + "."
				zd.Send("PUT", fmt.Sprintf("/api/v2/tickets/%v", id(t)), map[string]any{"ticket": map[string]any{"comment": map[string]any{"body": note, "public": false}}})
				fmt.Printf("%s has a new note: “%s”\n", w.Tickets[4].Number, note)
				return
			}
		}
		log.Fatalf("the seed's ticket %s isn't there", w.Tickets[4].Number)
	default:
		seed(w)
	}
}

func seed(w *alderwood.World) {
	var me struct {
		User struct {
			ID json.Number `json:"id"`
		} `json:"user"`
	}
	_, raw := zd.Send("GET", "/api/v2/users/me.json", nil)
	json.Unmarshal(raw, &me)
	agent := me.User.ID

	// The organizations and people who wrote in, each once.
	var orgs []*alderwood.Account
	var people []*alderwood.Person
	for _, t := range w.Tickets {
		if !slices.Contains(orgs, t.Account) {
			orgs = append(orgs, t.Account)
		}
		if !slices.Contains(people, t.Person) {
			people = append(people, t.Person)
		}
	}
	org := map[string]any{}
	for _, o := range list("/api/v2/organizations?page[size]=100", "organizations") {
		org[fmt.Sprint(o["external_id"])] = id(o)
	}
	var rows []map[string]any
	for _, a := range orgs {
		if org[a.Domain] == nil {
			tags := []string{"customer"}
			if a.Plan != "" {
				tags = append(tags, strings.ToLower(a.Plan)+"_plan")
			}
			rows = append(rows, map[string]any{"name": a.Name, "external_id": a.Domain, "domain_names": []string{a.Domain}, "details": a.City + ", " + a.State, "tags": tags})
		}
	}
	for done := 0; done < len(rows); done += 100 {
		job("POST", "/api/v2/organizations/create_many", map[string]any{"organizations": rows[done:min(done+100, len(rows))]})
	}
	fmt.Printf("organizations %d made, %d already there\n", len(rows), len(orgs)-len(rows))
	for _, o := range list("/api/v2/organizations?page[size]=100", "organizations") {
		org[fmt.Sprint(o["external_id"])] = id(o)
	}

	// One at a time: Zendesk's bulk user import is off until its support switches it on.
	user := map[string]any{}
	for _, p := range people {
		u := map[string]any{"name": p.Name(), "email": p.Email, "role": "end-user", "organization_id": org[p.Account.Domain], "verified": true}
		if p.Phone != "" {
			u["phone"] = p.Phone
		}
		var out struct {
			User map[string]any `json:"user"`
		}
		_, raw := zd.Send("POST", "/api/v2/users/create_or_update", map[string]any{"user": u})
		json.Unmarshal(raw, &out)
		user[p.Email] = id(out.User)
	}
	fmt.Printf("end users %d made or brought up to date\n", len(people))

	there := map[string]bool{}
	for _, t := range list("/api/v2/incremental/tickets/cursor?start_time=0", "tickets") {
		there[fmt.Sprint(t["external_id"])] = t["status"] != "deleted"
	}
	var tickets []map[string]any
	for _, t := range w.Tickets {
		if there[t.Number] {
			continue
		}
		from := user[t.Person.Email]
		note, answer, closing := t.Times(w.Now)
		comments := []map[string]any{{"author_id": from, "body": t.Said, "public": true, "created_at": stamp(t.Opened)}}
		last := t.Opened
		if t.Status != "new" {
			comments = append(comments, map[string]any{"author_id": agent, "body": t.Note, "public": false, "created_at": stamp(note)},
				map[string]any{"author_id": agent, "body": t.Answer, "public": true, "created_at": stamp(answer)})
			last = answer
		}
		if t.Closed() {
			comments = append(comments, map[string]any{"author_id": agent, "body": t.Closing, "public": true, "created_at": stamp(closing)})
			last = closing
		}
		tags := []string{t.Equipment}
		if t.Account.Plan != "" {
			tags = append(tags, "service_plan")
		}
		ticket := map[string]any{"external_id": t.Number, "subject": t.Subject, "requester_id": from, "organization_id": org[t.Account.Domain], "status": t.Status,
			"priority": t.Priority, "type": t.Kind, "tags": tags, "comments": comments, "created_at": stamp(t.Opened), "updated_at": stamp(last)}
		if t.Status != "new" {
			ticket["assignee_id"] = agent
		}
		if t.Closed() {
			ticket["solved_at"] = stamp(closing)
		}
		tickets = append(tickets, ticket)
	}
	for done := 0; done < len(tickets); done += 100 {
		job("POST", "/api/v2/imports/tickets/create_many", map[string]any{"tickets": tickets[done:min(done+100, len(tickets))]})
	}
	fmt.Printf("tickets %d made, %d already there\n", len(tickets), len(w.Tickets)-len(tickets))

	titles := map[string]bool{}
	for _, m := range list("/api/v2/macros?page[size]=100", "macros") {
		titles[fmt.Sprint(m["title"])] = true
	}
	for _, m := range macros {
		if !titles[m.title] {
			zd.Send("POST", "/api/v2/macros", map[string]any{"macro": map[string]any{"title": m.title,
				"actions": []map[string]any{{"field": "comment_value", "value": m.comment}, {"field": "status", "value": m.status}}}})
		}
	}

	// The help center, where the plan has one.
	status, _ := zd.Send("GET", "/api/v2/help_center/categories", nil)
	if status != 200 {
		fmt.Println("Seeded, without a help center: this plan has none switched on.")
		return
	}
	var groups struct {
		Groups []struct {
			ID json.Number `json:"id"`
		} `json:"permission_groups"`
	}
	_, raw = zd.Send("GET", "/api/v2/guide/permission_groups", nil)
	json.Unmarshal(raw, &groups)
	if len(groups.Groups) == 0 {
		log.Fatal("the help center has no permission group to publish under")
	}
	cat := named("/api/v2/help_center/categories", "categories", "name", category,
		map[string]any{"category": map[string]any{"name": category, "description": "Looking after your kitchen equipment between visits.", "locale": "en-us"}})
	for _, s := range guide {
		sec := named("/api/v2/help_center/categories/"+cat+"/sections", "sections", "name", s.section, map[string]any{"section": map[string]any{"name": s.section, "locale": "en-us"}})
		for _, a := range s.articles {
			named("/api/v2/help_center/sections/"+sec+"/articles", "articles", "title", a[0],
				map[string]any{"article": map[string]any{"title": a[0], "body": a[1], "locale": "en-us", "user_segment_id": nil, "permission_group_id": groups.Groups[0].ID}})
		}
	}
	fmt.Println("Seeded.")
}

// named is the id of what a list holds by a name, made there when it isn't there yet.
func named(address, key, by, name string, body map[string]any) string {
	for _, r := range list(address, key) {
		if r[by] == name {
			return fmt.Sprint(id(r))
		}
	}
	_, raw := zd.Send("POST", address, body)
	var out map[string]map[string]any
	json.Unmarshal(raw, &out)
	for _, v := range out {
		return fmt.Sprint(id(v))
	}
	log.Fatalf("Zendesk made no %s %s", key, name)
	return ""
}

// remove takes what the seed made, and what its first version made: tickets for good, then
// people for good, organizations, macros and the help center's category with all in it.
func remove(w *alderwood.World) {
	numbers, domains, emails := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range w.Tickets {
		numbers[t.Number], domains[t.Account.Domain], emails[t.Person.Email] = true, true, true
	}
	for _, e := range earlier.emails {
		emails[e] = true
	}
	var orgs, users, tickets []string
	for _, o := range list("/api/v2/organizations?page[size]=100", "organizations") {
		if domains[fmt.Sprint(o["external_id"])] || slices.Contains(earlier.orgs, fmt.Sprint(o["name"])) {
			orgs = append(orgs, fmt.Sprint(id(o)))
		}
	}
	for _, u := range list("/api/v2/users?role=end-user&page[size]=100", "users") {
		if emails[fmt.Sprint(u["email"])] {
			users = append(users, fmt.Sprint(id(u)))
		}
	}
	for _, t := range list("/api/v2/incremental/tickets/cursor?start_time=0", "tickets") {
		if t["status"] != "deleted" && (numbers[fmt.Sprint(t["external_id"])] || slices.Contains(users, fmt.Sprint(id(t["requester_id"]))) ||
			slices.Contains(orgs, fmt.Sprint(id(t["organization_id"])))) {
			tickets = append(tickets, fmt.Sprint(id(t)))
		}
	}
	for done := 0; done < len(tickets); done += 100 {
		ids := strings.Join(tickets[done:min(done+100, len(tickets))], ",")
		job("DELETE", "/api/v2/tickets/destroy_many?ids="+ids, nil)
		job("DELETE", "/api/v2/deleted_tickets/destroy_many?ids="+ids, nil)
	}
	for done := 0; done < len(users); done += 100 {
		job("DELETE", "/api/v2/users/destroy_many?ids="+strings.Join(users[done:min(done+100, len(users))], ","), nil)
	}
	for _, u := range users {
		zd.Send("DELETE", "/api/v2/deleted_users/"+u, nil)
	}
	for done := 0; done < len(orgs); done += 100 {
		job("DELETE", "/api/v2/organizations/destroy_many?ids="+strings.Join(orgs[done:min(done+100, len(orgs))], ","), nil)
	}
	fmt.Printf("removed %d tickets, %d end users and %d organizations\n", len(tickets), len(users), len(orgs))
	titles := slices.Clone(earlier.titles)
	for _, m := range macros {
		titles = append(titles, m.title)
	}
	for _, kind := range []struct{ address, key, by string }{{"/api/v2/macros", "macros", "title"}, {"/api/v2/triggers", "triggers", "title"},
		{"/api/v2/automations", "automations", "title"}, {"/api/v2/views", "views", "title"}, {"/api/v2/slas/policies", "sla_policies", "title"},
		{"/api/v2/organization_fields", "organization_fields", "key"}, {"/api/v2/help_center/categories", "categories", "name"}} {
		for _, r := range list(kind.address, kind.key) {
			if slices.Contains(titles, fmt.Sprint(r[kind.by])) || kind.key == "categories" && r["name"] == category {
				zd.Send("DELETE", fmt.Sprintf("%s/%v", kind.address, id(r)), nil)
				fmt.Printf("removed %s from %s\n", r[kind.by], kind.key)
			}
		}
	}
}

// holds says what the desk holds: the yardstick a move is checked against.
func holds() {
	for _, c := range []string{"/api/v2/organizations/count", "/api/v2/users/count?role=end-user", "/api/v2/tickets/count"} {
		var n struct {
			Count struct {
				Value int `json:"value"`
			} `json:"count"`
		}
		_, raw := zd.Send("GET", c, nil)
		json.Unmarshal(raw, &n)
		fmt.Printf("%-40s %d\n", strings.TrimPrefix(c, "/api/v2/"), n.Count.Value)
	}
	status := map[string]int{}
	for _, t := range list("/api/v2/incremental/tickets/cursor?start_time=0", "tickets") {
		status[fmt.Sprint(t["status"])]++
	}
	fmt.Println()
	for _, s := range []string{"new", "open", "pending", "hold", "solved", "closed"} {
		fmt.Printf("%-8s %d\n", s, status[s])
	}
	fmt.Printf("\nmacros %d\n", len(list("/api/v2/macros?page[size]=100", "macros")))
}

// list reads every page of a Zendesk list: by its links, or an incremental export by its cursor.
func list(address, key string) []map[string]any {
	var all []map[string]any
	for next := address; next != ""; {
		var page struct {
			Meta struct {
				More bool `json:"has_more"`
			} `json:"meta"`
			Links struct {
				Next string `json:"next"`
			} `json:"links"`
			Cursor string `json:"after_cursor"`
			End    bool   `json:"end_of_stream"`
		}
		_, raw := zd.Send("GET", next, nil)
		var rows map[string]json.RawMessage
		json.Unmarshal(raw, &rows)
		var these []map[string]any
		json.Unmarshal(rows[key], &these)
		all = append(all, these...)
		json.Unmarshal(raw, &page)
		switch path, _, _ := strings.Cut(next, "?"); {
		case strings.Contains(next, "/incremental/") && !page.End && page.Cursor != "":
			next = path + "?cursor=" + page.Cursor
		case page.Meta.More && page.Links.Next != "":
			next = strings.TrimPrefix(page.Links.Next, zd.Base)
		default:
			next = ""
		}
	}
	return all
}

// job sends a call Zendesk answers with a job, and waits for the job to end.
func job(method, path string, body any) {
	var out struct {
		Job struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Message string `json:"message"`
		} `json:"job_status"`
	}
	_, raw := zd.Send(method, path, body)
	json.Unmarshal(raw, &out)
	for tries := 0; out.Job.ID != "" && out.Job.Status != "completed" && out.Job.Status != "failed" && tries < 120; tries++ {
		time.Sleep(time.Second)
		_, raw = zd.Send("GET", "/api/v2/job_statuses/"+out.Job.ID, nil)
		json.Unmarshal(raw, &out)
	}
	if out.Job.Status == "failed" {
		log.Printf("%s %s: %s", method, strings.SplitN(path, "?", 2)[0], out.Job.Message)
	}
}

// id is a record's id as Zendesk gives it, or an id given as it is.
func id(v any) any {
	if m, ok := v.(map[string]any); ok {
		v = m["id"]
	}
	if f, ok := v.(float64); ok {
		return int64(f)
	}
	return v
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
