// Package alderwood is the CRM's sample company, Alderwood Kitchen Co., a kitchen-equipment
// dealer on the Front Range and in southern Wyoming, as the old systems hold its history: its
// customers and prospects, their people, its leads, price book, deals, cases and support
// tickets, and six months of calls, mail and meetings. It is engine/sample.go's world grown to
// a real small company's size, dated around the day it is made, the same names on every run.
// The three seeds put it into Salesforce, HubSpot and Zendesk, each in its own shape. Every
// address and website is at <company>.example.com: example.com takes no mail, and the systems
// refuse a reserved name such as .example in an address.
package alderwood

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Account struct {
	Name, Segment, City, State, Phone, Domain string
	Customer                                  bool
	Tier, Kitchen, Plan                       string // the custom fields: Gold or Silver; Small to Institutional; Basic or Priority
	People                                    []*Person
}

func (a *Account) Website() string { return "www." + a.Domain }

// Industry is the account's industry as Salesforce's picklist and sample.go say it.
func (a *Account) Industry() string { return segments[a.Segment].industry }

// HubSpotIndustry is the account's industry as HubSpot's property holds it.
func (a *Account) HubSpotIndustry() string { return segments[a.Segment].hubspot }

type Person struct {
	First, Last, Title, Email, Phone string
	Account                          *Account
}

func (p *Person) Name() string { return p.First + " " + p.Last }

type Lead struct {
	First, Last, Title, Company, City, State, Email, Phone, Source, Rating, Note string
	Working                                                                      bool    // contacted, not yet qualified
	Days                                                                         int     // came in, days ago
	Became                                                                       *Person // converted into this contact
}

type Product struct {
	Code, Name, Family string
	Price              int
}

type Line struct {
	Product  *Product
	Quantity int
}

// Stages are Salesforce's default sales process: eight open steps, then won and lost.
var Stages = []string{"Prospecting", "Qualification", "Needs Analysis", "Value Proposition", "Id. Decision Makers", "Perception Analysis",
	"Proposal/Price Quote", "Negotiation/Review", "Closed Won", "Closed Lost"}

const Won, Lost = 8, 9

type Deal struct {
	Name, About string // About is what it is for, as said in a sentence ("a new walk-in cooler")
	Account     *Account
	Stage       int // into Stages
	Amount      int // whole dollars: its lines' total when it has lines
	Lines       []Line
	Close       int // the close date, in days from today
	Next        string
	Why         string // why it was won or lost, in words
	Reason      string // and as a closed reason: Price, Product Fit, Timing, Competitor or No Decision
	Source      string
}

func (d *Deal) Open() bool { return d.Stage < Won }

// People are those it was worked with: the decision maker first.
func (d *Deal) People() []*Person { return d.Account.People[:min(2, len(d.Account.People))] }

// Case is one request for help: a Salesforce case, a HubSpot ticket or a Zendesk ticket.
type Case struct {
	Subject, Said, Note, Answer, Closing string
	Account                              *Account
	Person                               *Person
	Status                               string // new, open, pending, hold, solved or closed, as a desk says it
	Priority                             string // low, normal, high or urgent
	Kind                                 string // problem, incident, question or task
	Origin                               string // Phone, Email or Web
	Equipment                            string // what it is about, as a tag
	Reason, Type                         string // Salesforce's case reason and type
	Opened                               time.Time
	Number                               string // the number the desk knows it by
}

func (c *Case) Closed() bool { return c.Status == "solved" || c.Status == "closed" }

// Times are when each of its words was said: the request, the internal note, the answer and
// the closing reply, none of them after now.
func (c *Case) Times(now time.Time) (note, answer, closing time.Time) {
	by := func(d time.Duration) time.Time {
		if t := c.Opened.Add(d); t.Before(now) {
			return t
		}
		return now
	}
	return by(35 * time.Minute), by(time.Duration(70+len(c.Subject)%5*25) * time.Minute), by(time.Duration(20+len(c.Said)%3*14) * time.Hour)
}

type Activity struct {
	Kind          string // call, email, meeting, task or note
	Subject, Body string
	At            time.Time
	Minutes       int  // a call's or meeting's length
	In            bool // mail or a call that came in
	Done          bool // a task done
	Deal          *Deal
	Account       *Account
	Person        *Person
	Lead          *Lead
}

type World struct {
	Now        time.Time
	Accounts   []*Account
	People     []*Person
	Leads      []*Lead
	Products   []*Product
	Deals      []*Deal
	Cases      []*Case // Salesforce's and HubSpot's
	Tickets    []*Case // Zendesk's
	Activities []*Activity
}

// Day is a date n days from today.
func (w *World) Day(n int) string { return w.Now.AddDate(0, 0, n).Format(time.DateOnly) }

// At is a time of day n days from today.
func (w *World) At(n, hour, minute int) time.Time {
	d := w.Now.AddDate(0, 0, n)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, w.Now.Location())
}

var segments = map[string]struct {
	industry, hubspot string
	titles            []string
}{
	"restaurant": {"Hospitality", "RESTAURANTS", []string{"Owner", "Executive Chef", "Kitchen Manager", "General Manager"}},
	"cafe":       {"Hospitality", "RESTAURANTS", []string{"Owner", "General Manager", "Kitchen Lead"}},
	"hotel":      {"Hospitality", "HOSPITALITY", []string{"Director of Food & Beverage", "Executive Chef", "Chief Engineer", "Purchasing Manager"}},
	"hospital":   {"Healthcare", "HOSPITAL_HEALTH_CARE", []string{"Food Services Director", "Executive Chef", "Facilities Manager", "Purchasing Manager"}},
	"school":     {"Education", "PRIMARY_SECONDARY_EDUCATION", []string{"Nutrition Services Director", "Facilities Lead", "Business Manager", "Kitchen Supervisor"}},
	"college":    {"Education", "HIGHER_EDUCATION", []string{"Director of Dining Services", "Executive Chef", "Purchasing Manager"}},
	"brewery":    {"Manufacturing", "WINE_AND_SPIRITS", []string{"Taproom Manager", "Owner", "Kitchen Manager", "Operations Manager"}},
	"caterer":    {"Hospitality", "EVENTS_SERVICES", []string{"Owner", "Operations Manager", "Executive Chef"}},
	"bakery":     {"Retail", "FOOD_PRODUCTION", []string{"Head Baker", "Owner", "Production Manager"}},
	"seafood":    {"Retail", "FOOD_BEVERAGES", []string{"Buyer", "Store Manager", "Owner"}},
}

var areas = map[string]string{"Denver": "303", "Boulder": "303", "Golden": "303", "Aurora": "720", "Littleton": "720", "Longmont": "720",
	"Greeley": "970", "Fort Collins": "970", "Loveland": "970", "Colorado Springs": "719", "Castle Rock": "720", "Cheyenne": "307", "Laramie": "307"}

// Make is Alderwood's history, dated around now.
func Make(now time.Time) *World {
	w := &World{Now: now}
	numbers := map[string]int{}
	phone := func(city string) string {
		a := areas[city]
		numbers[a]++
		if numbers[a] > 99 {
			panic("no fictional numbers left in " + a)
		}
		return fmt.Sprintf("+1 %s 555 01%02d", a, numbers[a])
	}

	// Sample.go's ten first, in its words, then thirty more.
	for _, a := range []struct {
		name, segment, city, state string
		customer                   bool
		tier, kitchen, plan        string
	}{
		{"Brightwater Hotel Group", "hotel", "Denver", "CO", true, "Gold", "Large", "Priority"},
		{"Elm Street Bistro", "restaurant", "Boulder", "CO", true, "Silver", "Small", "Basic"},
		{"St. Anne’s Hospital", "hospital", "Denver", "CO", true, "Gold", "Institutional", "Priority"},
		{"Copper Kettle Brewing", "brewery", "Golden", "CO", true, "Silver", "Medium", "Basic"},
		{"Riverside School District", "school", "Greeley", "CO", false, "", "Institutional", ""},
		{"Blue Door Bakery", "bakery", "Denver", "CO", true, "Silver", "Small", "Basic"},
		{"Harvest Table Catering", "caterer", "Longmont", "CO", false, "", "Medium", ""},
		{"Tidewater Seafood", "seafood", "Denver", "CO", true, "Silver", "Small", ""},
		{"Maple & Rye", "restaurant", "Denver", "CO", true, "Silver", "Medium", "Basic"},
		{"Wren Café", "cafe", "Boulder", "CO", false, "", "Small", ""},
		{"Ember & Oak Grill", "restaurant", "Fort Collins", "CO", true, "Silver", "Medium", "Basic"},
		{"Little Sparrow Noodle House", "restaurant", "Denver", "CO", true, "Silver", "Small", ""},
		{"The Pine Room", "restaurant", "Colorado Springs", "CO", true, "Gold", "Medium", "Priority"},
		{"Casa Lumbre Cantina", "restaurant", "Fort Collins", "CO", false, "", "Medium", ""},
		{"Pearl Street Oyster Bar", "restaurant", "Boulder", "CO", true, "Silver", "Small", "Basic"},
		{"Bluebird Diner", "restaurant", "Cheyenne", "WY", true, "Silver", "Small", ""},
		{"Two Forks Tavern", "restaurant", "Laramie", "WY", false, "", "Small", ""},
		{"Saffron Table", "restaurant", "Aurora", "CO", true, "Silver", "Medium", "Basic"},
		{"Summit Ridge Lodge", "hotel", "Colorado Springs", "CO", true, "Gold", "Large", "Priority"},
		{"The Larkspur Inn", "hotel", "Fort Collins", "CO", true, "Silver", "Medium", "Basic"},
		{"Platte River Hotel", "hotel", "Denver", "CO", false, "", "Large", ""},
		{"Vedauwoo Lodge", "hotel", "Laramie", "WY", true, "Silver", "Medium", "Basic"},
		{"Cottonwood Regional Medical Center", "hospital", "Greeley", "CO", true, "Gold", "Institutional", "Priority"},
		{"Big Hollow Health Center", "hospital", "Laramie", "WY", false, "", "Large", ""},
		{"Highline Senior Living", "hospital", "Littleton", "CO", true, "Silver", "Large", "Priority"},
		{"Pikes View Rehabilitation Center", "hospital", "Colorado Springs", "CO", false, "", "Medium", ""},
		{"Aspen Creek Academy", "school", "Boulder", "CO", true, "Silver", "Medium", "Basic"},
		{"Granite Peak Charter School", "school", "Colorado Springs", "CO", false, "", "Medium", ""},
		{"Northfield College Dining Services", "college", "Fort Collins", "CO", true, "Gold", "Institutional", "Priority"},
		{"Prairie Wind School District", "school", "Cheyenne", "WY", false, "", "Institutional", ""},
		{"Tall Grass Brewing", "brewery", "Longmont", "CO", true, "Silver", "Small", "Basic"},
		{"Rattlesnake Ridge Brewery", "brewery", "Golden", "CO", true, "Silver", "Medium", ""},
		{"High Plains Brewing Co.", "brewery", "Cheyenne", "WY", false, "", "Small", ""},
		{"Foundry Hill Brewing", "brewery", "Colorado Springs", "CO", true, "Silver", "Medium", "Basic"},
		{"Fig & Thistle Catering", "caterer", "Denver", "CO", true, "Silver", "Large", "Basic"},
		{"Silver Sage Events", "caterer", "Colorado Springs", "CO", false, "", "Large", ""},
		{"Copperline Catering", "caterer", "Fort Collins", "CO", true, "Silver", "Medium", ""},
		{"Golden Crust Bakehouse", "bakery", "Golden", "CO", true, "Silver", "Medium", "Basic"},
		{"Morning Loaf Bakery", "bakery", "Fort Collins", "CO", false, "", "Small", ""},
		{"Sugar Pine Bakery", "bakery", "Laramie", "WY", true, "Silver", "Small", "Basic"},
	} {
		w.Accounts = append(w.Accounts, &Account{Name: a.name, Segment: a.segment, City: a.city, State: a.state, Customer: a.customer, Tier: a.tier, Kitchen: a.kitchen,
			Plan: a.plan, Domain: slug(a.name) + ".example.com", Phone: phone(a.city)})
	}

	// Three people at each, sample.go's thirteen among them, the first the one Alderwood deals with.
	known := map[int][][3]string{
		0: {{"Dana", "Reyes", "Executive Chef"}, {"Marcus", "Lee", "Facilities Manager"}, {"Priya", "Nair", "Purchasing Manager"}},
		1: {{"Owen", "Brandt", "Owner"}, {"Marco", "Bianchi", "Kitchen Manager"}}, 2: {{"Carla", "Mendes", "Food Services Director"}},
		3: {{"Jules", "Park", "Taproom Manager"}}, 4: {{"Hank", "Sorensen", "Facilities Lead"}}, 5: {{"Ines", "Okoro", "Head Baker"}},
		6: {{"Abel", "Ortiz", "Operations Manager"}}, 7: {{"Ray", "Whitfield", "Buyer"}}, 8: {{"Mei", "Tanaka", "Co-owner"}}, 9: {{"Sofia", "Lind", "Owner"}},
	}
	firsts := strings.Fields("Alicia Ben Camila Daniel Elena Farid Grace Hector Imani Jonah Keiko Liam Maria Nate Olivia Pablo Quinn Rosa Samir Tara " +
		"Umar Vera Wes Ximena Yusuf Zoe Aaron Bea Caleb Dina Eli Fiona Gabe Hana Isaac Jade Kofi Lena Miles Nadia")
	lasts := strings.Fields("Abbott Bauer Chen Delgado Ellison Fischer Garza Hughes Ibarra Jensen Kowalski Larsen Medina Novak Ochoa Patel Quintero Russo " +
		"Sandoval Thompson Underwood Vasquez Walsh Xu Yamada Zimmerman Alvarez Brooks Castro Dunn Espinoza Foster Gallagher Haddad Iverson Jimenez Kim " +
		"Lindqvist Morales Nguyen O’Brien Price Rahman Schultz Tran Ulrich Vance Whitaker Young Zamora Ahmed Becker Cruz Doyle Engel Flores Grant Holloway Ito Keller")
	made := 0
	for i, a := range w.Accounts {
		people := known[i]
		titles := segments[a.Segment].titles
		for len(people) < 3 {
			title := titles[len(people)%len(titles)]
			for _, p := range people {
				if p[2] == title {
					title = titles[(len(people)+1)%len(titles)]
				}
			}
			people = append(people, [3]string{firsts[made*7%len(firsts)], lasts[(made*13+5)%len(lasts)], title})
			made++
		}
		for j, n := range people {
			p := &Person{First: n[0], Last: n[1], Title: n[2], Email: slug(n[0]) + "." + slug(n[1]) + "@" + a.Domain, Account: a}
			if j == 0 {
				p.Phone = phone(a.City)
			}
			a.People = append(a.People, p)
			w.People = append(w.People, p)
		}
	}

	w.Products = []*Product{
		{"WIC-0810", "Walk-in cooler, 8 × 10 ft", "Refrigeration", 18500}, {"WIC-1014", "Walk-in cooler, 10 × 14 ft", "Refrigeration", 27900},
		{"WIF-0810", "Walk-in freezer, 8 × 10 ft", "Refrigeration", 22400}, {"CMB-10", "Combi oven, 10-pan electric", "Cooking", 16800},
		{"CMB-20", "Combi oven, 20-pan electric", "Cooking", 29500}, {"ICE-500", "Ice machine, 500 lb with bin", "Ice", 5900},
		{"ICE-1000", "Ice machine, 1,000 lb with bin", "Ice", 8700}, {"DSH-DR", "Dish machine, door type", "Warewashing", 11200},
		{"DSH-CV", "Dish machine, conveyor", "Warewashing", 38600}, {"INS-STD", "Installation and startup", "Service", 1850},
		{"SVC-PM", "Service plan, preventive maintenance (one year)", "Service", 2400}, {"SVC-PR", "Service plan, priority repair (one year)", "Service", 4800},
	}
	product := map[string]*Product{}
	for _, p := range w.Products {
		product[p.Code] = p
	}
	for _, d := range []struct {
		account          int
		name, about      string
		stage, close     int
		amount           int
		lines, next, why string
		reason           string
	}{
		{0, "Walk-in cooler replacement", "a new walk-in cooler", 6, 12, 0, "WIC-1014 INS-STD SVC-PM", "Call Dana Reyes about the delivery date", "", ""},
		{1, "Combi oven and install", "the combi oven", 6, 8, 0, "CMB-10 INS-STD", "Send the revised quote", "", ""},
		{2, "Tray line conveyor", "the tray line conveyor", 7, 6, 44000, "", "Site walk-through with facilities", "", ""},
		{3, "Taproom kitchen hood", "a hood for the taproom kitchen", 1, 19, 18900, "", "Measure the site", "", ""},
		{4, "Dish room, three schools", "dish machines for three school kitchens", 3, 43, 0, "DSH-CV DSH-DR*2 INS-STD*3", "Board presentation", "", ""},
		{5, "Deck oven upgrade", "a two-deck oven", 6, 5, 12600, "", "Follow up on the proposal", "", ""},
		{6, "Mobile kitchen trailer", "a mobile kitchen trailer", 0, 38, 36200, "", "Intro call", "", ""},
		{7, "Blast chiller", "a blast chiller", 7, 4, 11500, "", "Countersign the order", "", ""},
		{8, "Second location package", "the kitchen for their second location", 1, 36, 0, "WIC-0810 CMB-10 DSH-DR ICE-500 INS-STD*4", "Budget call", "", ""},
		{9, "Espresso bar build-out", "an espresso bar", 0, 50, 14800, "", "Send the catalog", "", ""},
		{0, "Service plan, next year", "next year’s service plan", 3, 27, 0, "SVC-PR*2", "Send the plan options", "", ""},
		{10, "Combi oven pair", "two combi ovens", 4, 21, 0, "CMB-20*2 INS-STD*2", "Meet the owners with the chef", "", ""},
		{12, "Walk-in freezer", "a walk-in freezer", 2, 33, 0, "WIF-0810 INS-STD", "Check the floor load", "", ""},
		{13, "Kitchen package, new cantina", "the whole kitchen for the new cantina", 1, 64, 0, "WIC-0810 WIF-0810 CMB-10 DSH-DR ICE-1000 INS-STD*5", "Send the layout options", "", ""},
		{14, "Oyster bar ice machines", "two ice machines for the raw bar", 5, 16, 0, "ICE-1000*2 INS-STD", "Answer the drain question", "", ""},
		{16, "Bar and kitchen refit", "a refit of the bar and kitchen", 0, 72, 27500, "", "First visit in Laramie", "", ""},
		{18, "Banquet kitchen expansion", "the banquet kitchen expansion", 6, 29, 0, "CMB-20 WIC-1014 DSH-CV INS-STD*3", "Revise the quote for the second phase", "", ""},
		{20, "Hotel restaurant kitchen package", "the kitchen for the hotel’s new restaurant", 2, 95, 118000, "", "Walk the space with the architect", "", ""},
		{22, "Cafeteria dish machine", "a conveyor dish machine for the cafeteria", 7, 10, 0, "DSH-CV INS-STD SVC-PM", "Purchase order from procurement", "", ""},
		{23, "Hospital cafeteria refit", "a refit of the hospital cafeteria", 0, 110, 64000, "", "First meeting with food services", "", ""},
		{24, "Ice machines, three floors", "ice machines for three floors", 4, 24, 0, "ICE-500*3 INS-STD*3", "Confirm the install windows", "", ""},
		{25, "Therapy kitchen equipment", "equipment for the therapy kitchen", 1, 58, 8400, "", "Send the accessible range options", "", ""},
		{27, "Lunch line refresh", "a new lunch serving line", 3, 47, 21300, "", "Present to the school board", "", ""},
		{29, "Central kitchen walk-ins", "walk-ins for the central kitchen", 2, 88, 0, "WIC-1014 WIF-0810 INS-STD*2", "Get the bid requirements", "", ""},
		{30, "Brewpub kitchen line", "the brewpub’s cook line", 5, 18, 26700, "", "Price the hood with fire suppression", "", ""},
		{32, "Taproom kitchen package", "a kitchen for the taproom", 0, 80, 45000, "", "Visit the taproom", "", ""},
		{33, "Service plan, brewery kitchen", "a service plan for the kitchen", 6, -4, 0, "SVC-PM", "Send the agreement", "", ""},
		{35, "Event kitchen equipment", "equipment for the event kitchen", 1, 41, 33800, "", "Tour the event space", "", ""},
		{36, "Walk-in for the commissary", "a walk-in cooler for the commissary", 7, 7, 0, "WIC-0810 INS-STD", "Schedule the delivery", "", ""},
		{38, "Bakery oven and proofer", "an oven and a proofer", 2, 52, 31200, "", "Bake trial at the showroom", "", ""},
		{37, "Spiral mixer and proofer", "a spiral mixer and a proofer", 4, 15, 17900, "", "Send the financing terms", "", ""},
		{26, "Service plan, two kitchens", "a service plan for both kitchens", 5, 3, 0, "SVC-PM*2", "Confirm the visit dates", "", ""},

		{0, "Ice machine and filters", "a new ice machine", Won, -40, 0, "ICE-500 INS-STD", "", "Won: they liked that we could install it the same week.", "Timing"},
		{7, "Prep line reach-ins", "reach-ins for the prep line", Won, -62, 27400, "", "", "Won: the reach-ins matched the line they already had.", "Product Fit"},
		{3, "Bar refrigeration", "the bar refrigeration", Won, -18, 19800, "", "", "Won: the service plan tipped it.", "Product Fit"},
		{5, "Bakery proofer", "a roll-in proofer", Won, -95, 22100, "", "", "Won: best fit for the space.", "Product Fit"},
		{4, "Steam table line", "a steam table line", Won, -130, 18400, "", "", "Won: on the state contract price.", "Price"},
		{8, "Range and hood", "a range and hood", Won, -27, 23700, "", "", "Won: we could install over a weekend.", "Timing"},
		{1, "Dish machine", "a door-type dish machine", Won, -120, 0, "DSH-DR INS-STD", "", "Won: the owner knew our service team.", "Product Fit"},
		{2, "Patient tray carts", "patient tray carts", Won, -150, 28800, "", "", "Won: through the hospital’s group purchasing contract.", "Price"},
		{10, "Walk-in cooler and install", "a walk-in cooler", Won, -75, 0, "WIC-0810 INS-STD", "", "Won: the quickest delivery.", "Timing"},
		{11, "Noodle station refit", "the noodle station", Won, -9, 15600, "", "", "Won: we built it around their kettles.", "Product Fit"},
		{12, "Service plan, priority", "the priority service plan", Won, -160, 0, "SVC-PR", "", "Won: renewed after a good first year.", "Product Fit"},
		{15, "Griddle and fryer line", "a griddle and fryers", Won, -55, 12900, "", "", "Won: the owner wanted one dealer for parts and service.", "Product Fit"},
		{17, "Tandoor and walk-in", "a tandoor and a walk-in", Won, -110, 31400, "", "", "Won: we found a tandoor that fit their hood.", "Product Fit"},
		{19, "Breakfast buffet equipment", "the breakfast buffet", Won, -35, 16700, "", "", "Won: quick turnaround before the summer season.", "Timing"},
		{21, "Lodge kitchen dish machine", "a dish machine for the lodge kitchen", Won, -170, 0, "DSH-DR INS-STD SVC-PM", "", "Won: the only dealer who would drive to Laramie for service.", "Product Fit"},
		{24, "Combi ovens, two kitchens", "combi ovens for both kitchens", Won, -88, 0, "CMB-10*2 INS-STD*2", "", "Won: the chef cooked on ours at the showroom.", "Product Fit"},
		{28, "Dining hall dish room", "the dining hall dish room", Won, -142, 0, "DSH-CV INS-STD SVC-PR", "", "Won: lowest cost over five years with the service plan.", "Price"},
		{34, "Catering walk-in freezer", "a walk-in freezer", Won, -14, 0, "WIF-0810 INS-STD", "", "Won: they needed it before the wedding season.", "Timing"},
		{39, "Deck oven", "a deck oven", Won, -48, 14200, "", "", "Won: we took their old oven in trade.", "Price"},
		{31, "Kitchen ice machine", "an ice machine", Won, -66, 0, "ICE-500 INS-STD", "", "Won: same-day swap of the failed machine.", "Timing"},

		{9, "Pizza oven pair", "two pizza ovens", Lost, -40, 16500, "", "", "Lost on price: they bought a used pair at auction.", "Price"},
		{6, "Pantry shelving", "pantry shelving", Lost, -22, 8400, "", "", "Lost on timing: pushed to next year’s budget.", "Timing"},
		{8, "Second walk-in", "a second walk-in", Lost, -61, 21000, "", "", "Lost to a competitor who came in 8% lower.", "Competitor"},
		{13, "Ice machine lease", "a leased ice machine", Lost, -100, 5600, "", "", "Lost on price: they rent one from their ice supplier.", "Price"},
		{20, "Lobby café equipment", "the lobby café", Lost, -133, 12300, "", "", "No decision: the café project was shelved.", "No Decision"},
		{25, "Dish machine replacement", "a new dish machine", Lost, -77, 0, "DSH-DR INS-STD", "", "Lost to their group’s national purchasing contract.", "Competitor"},
		{32, "Brewhouse kitchen hood", "a hood for the brewhouse kitchen", Lost, -29, 19600, "", "", "Lost on timing: the landlord hasn’t approved the hood.", "Timing"},
		{38, "Rack oven", "a rack oven", Lost, -168, 26900, "", "", "Lost on price: over what the bank approved.", "Price"},
	} {
		deal := &Deal{Name: d.name, About: d.about, Account: w.Accounts[d.account], Stage: d.stage, Amount: d.amount, Close: d.close, Next: d.next, Why: d.why, Reason: d.reason}
		for _, l := range strings.Fields(d.lines) {
			code, n, _ := strings.Cut(l, "*")
			q := 1
			fmt.Sscan(n, &q)
			deal.Lines = append(deal.Lines, Line{product[code], q})
			deal.Amount += product[code].Price * q
		}
		if !deal.Account.Customer {
			deal.Source = []string{"Web", "Trade Show", "Partner Referral", "Phone Inquiry"}[len(w.Deals)%4]
		}
		w.Deals = append(w.Deals, deal)
	}

	w.leads()
	w.cases()
	w.timelines()
	return w
}

func (w *World) leads() {
	for i, l := range []struct {
		first, last, title, company, city, state, source, rating string
		working                                                  bool
		days                                                     int
		note                                                     string
	}{
		{"Renee", "Castillo", "Owner", "Castillo Catering", "Longmont", "CO", "Web", "Warm", true, 3, "Catering kitchen in a church hall. Needs two ranges and a dish machine."},
		{"Theo", "Marsh", "Owner", "Marsh & Sons Deli", "Denver", "CO", "Phone Inquiry", "Hot", false, 1, "Slicer and deli case are twenty years old."},
		{"Ingrid", "Holm", "Operations Manager", "Northside Commissary", "Denver", "CO", "Partner Referral", "Cold", true, 26, "Referred by their refrigeration contractor. Shared kitchen for food trucks."},
		{"Felix", "Grant", "General Manager", "Grant Street Diner", "Denver", "CO", "Web", "Warm", false, 9, "Asked about financing a new flat-top and fryers."},
		{"Amara", "Diallo", "Director", "Sunrise Daycare Kitchens", "Aurora", "CO", "Web", "Warm", true, 17, "Three daycare kitchens; wants one dealer for all of them."},
		{"Luca", "Romano", "Owner", "Romano’s Trattoria", "Golden", "CO", "Trade Show", "Cold", true, 44, "Met at the Rocky Mountain Restaurant Show. Pizza oven, maybe next year."},
		{"Hazel", "Brennan", "Executive Chef", "Bramble & Rye Kitchen", "Boulder", "CO", "Trade Show", "Hot", true, 12, "Opening in the spring. Wants a combi oven demo at the showroom."},
		{"Victor", "Salas", "Administrator", "Lakeside Senior Center", "Loveland", "CO", "Partner Referral", "Warm", false, 6, "Their kitchen fails inspection on the walk-in door."},
		{"Noor", "Haddad", "Owner", "Hilltop Coffee Roasters", "Colorado Springs", "CO", "Web", "Cold", false, 30, "Café with a small kitchen. Asked for the catalog."},
		{"Graham", "Pike", "Owner", "Redstone Pizza Co.", "Golden", "CO", "Trade Show", "Warm", true, 38, "Met at the Rocky Mountain Restaurant Show. Second store needs a dough mixer and walk-in."},
		{"Yara", "Mendez", "Manager", "Trailhead Commissary", "Denver", "CO", "Web", "Hot", false, 2, "Twelve food trucks share the kitchen. Ice machine and dish machine."},
		{"Cody", "Barnes", "Owner", "Whistle Stop Café", "Cheyenne", "WY", "Phone Inquiry", "Warm", true, 21, "Range is failing. Wants a price before the holidays."},
		{"June", "Albright", "Clubhouse Manager", "Elk Run Golf Club", "Castle Rock", "CO", "Partner Referral", "Warm", true, 15, "Clubhouse kitchen refit over the winter."},
		{"Kai", "Watanabe", "Chef-Owner", "Kismet Dumpling Bar", "Denver", "CO", "Trade Show", "Hot", false, 5, "Met at the Rocky Mountain Restaurant Show. Steamers and a reach-in."},
		{"Ruth", "Okafor", "Food Services Manager", "Lincoln Park Charter School", "Cheyenne", "WY", "Web", "Cold", false, 52, "Asked about the state contract price for a steam table."},
	} {
		w.Leads = append(w.Leads, &Lead{First: l.first, Last: l.last, Title: l.title, Company: l.company, City: l.city, State: l.state, Source: l.source, Rating: l.rating,
			Working: l.working, Days: l.days, Note: l.note, Email: slug(l.first) + "@" + slug(l.company) + ".example.com", Phone: fmt.Sprintf("+1 %s 555 01%02d", areas[l.city], 60+i)})
	}
	// Three of today's customers came in as leads and were converted into their contacts.
	for i, a := range []int{11, 17, 31} {
		p := w.Accounts[a].People[0]
		w.Leads = append(w.Leads, &Lead{First: p.First, Last: p.Last, Title: p.Title, Company: p.Account.Name, City: p.Account.City, State: p.Account.State, Email: p.Email,
			Source: []string{"Web", "Trade Show", "Partner Referral"}[i], Rating: "Hot", Working: true, Days: 150 + i*20, Became: p})
	}
}

// stories are the help people ask for, in their words and Alderwood's: the request, the
// internal note, the answer and the reply that closes it.
type story struct{ equipment, subject, said, note, answer, closing, priority, kind, reason, typ string }

var stories = []story{
	{"dish_machine", "Dishwasher not draining", "The dish machine stopped draining halfway through lunch. Water is sitting in the tank and we have dinner service at five.",
		"Probably the drain valve. Sending Luis with a spare.", "A technician is on his way with a drain valve and will be there by 2:30.",
		"The drain valve was jammed with debris. Cleaned it and replaced the gasket; it drains in under a minute now.", "urgent", "problem", "Breakdown", "Mechanical"},
	{"combi_oven", "Combi oven shows E-34 after cleaning", "After the cleaning cycle last night the combi shows E-34 and won’t heat. We have a banquet on Friday.",
		"E-34 is the steam generator’s level sensor. Usually scale after a cleaning cycle.", "E-34 points to the steam generator’s level sensor. We’ll descale it tomorrow at 7, before your prep.",
		"Descaled the steam generator and cleaned the sensor. It ran a full cycle without the error.", "high", "problem", "Performance", "Electronic"},
	{"parts", "Door gasket missing from delivery", "The new proofer arrived without the door gasket. Can you send one?",
		"The factory ships the gasket separately. Ordered it overnight.", "Sorry about that. Which door is it for, the upper or the lower? A photo of the frame would help.",
		"The gasket arrived and our technician fitted it on his way past.", "normal", "problem", "Installation", "Structural"},
	{"warranty", "Extended warranty question", "Does the extended warranty on our range cover the burners?",
		"Range is 14 months old: still inside the window to extend.", "It covers the burners and valves, not the grates. Checking whether yours can still be extended.",
		"Yours can be extended for two more years. The form is on its way by mail.", "low", "question", "Feedback", "Other"},
	{"ice_machine", "Ice machine filter order", "We need four replacement filters for the ice machines.",
		"Four in stock at the Denver warehouse.", "Four filters ship today and should be with you on Thursday.", "Delivered Thursday.", "normal", "question", "Other", "Other"},
	{"walk_in", "Walk-in door seal", "The walk-in door doesn’t seal at the bottom any more.",
		"Sweep is worn and the hinges have sagged.", "We’ll send a technician on Monday morning with a new door sweep.",
		"The technician fitted a new sweep and adjusted the hinges. It seals all round now.", "normal", "problem", "Performance", "Structural"},
	{"fryer", "Fryer pilot light keeps going out", "The pilot on fryer two keeps going out during service.",
		"Likely the thermocouple. Under the service plan.", "That’s usually the thermocouple. We can be there tomorrow before lunch.",
		"The thermocouple was worn. It’s replaced, and the pilot has held all week.", "high", "problem", "Breakdown", "Mechanical"},
	{"billing", "Invoice shows the wrong install date", "The invoice says the conveyor was installed in March. It was April.",
		"Install date was typed from the order, not the work order.", "Thanks for catching it. We’ll correct the invoice and send it again today.",
		"Corrected and sent again. Sorry for the mix-up.", "low", "question", "Other", "Other"},
	{"refrigeration", "Reach-in cooler running warm", "The reach-in on the prep line is at 46°F and climbing.",
		"Sounds like the evaporator fan. Bring a motor.", "Please move the food to the walk-in for now. A technician will be there within two hours.",
		"A fan motor had failed. Replaced on site the same afternoon; it holds 36°F.", "urgent", "incident", "Breakdown", "Electrical"},
	{"training", "Training for the new combi oven", "Could someone show the evening crew how to run the new combi?",
		"Chef demo team has Tuesdays free.", "Our chef can train the evening crew next Tuesday at 3, before service.",
		"Trained six of the evening crew, and left the quick guide by the oven.", "normal", "task", "Equipment Complexity", "Other"},
	{"ice_machine", "Ice machine not making ice", "Our ice machine stopped making ice overnight. The bin is nearly empty and it’s a hot weekend.",
		"Water inlet valve or a frozen evaporator. Bring both parts.", "We can be there first thing tomorrow. Until then, unplug it for ten minutes and run the clean cycle; that clears a frozen evaporator about half the time.",
		"The water inlet valve had failed. Replaced it; the machine filled the bin by the afternoon.", "high", "problem", "Breakdown", "Mechanical"},
	{"walk_in", "Walk-in freezer iced up at the back", "There’s a thick layer of ice on the back wall of the walk-in freezer and the door frame is frosting.",
		"Door frame heater or the defrost timer. Check both.", "That sounds like the door frame heater or the defrost timer. A technician will come Tuesday morning; keep the door shut as much as you can.",
		"The defrost timer was stuck. Replaced it and cleared the ice; the freezer holds -5°F.", "normal", "problem", "Performance", "Electrical"},
	{"install", "Install date for the new walk-in", "Can we confirm the install date for the walk-in? We need to tell the staff when the kitchen will be closed.",
		"Factory ships on the 14th; the crew is free the Monday after.", "The panels ship on the 14th, and our crew can start the Monday after. The kitchen will need to close for two days.",
		"Installed on schedule and started up. It holds 36°F.", "normal", "task", "Installation", "Structural"},
	{"parts", "Replacement thermostat for the flat-top", "The flat-top griddle won’t hold temperature. Can you send a new thermostat?",
		"Needs the 550°F thermostat. One in stock.", "We have the thermostat in stock and can fit it Thursday; it takes about an hour.",
		"Fitted the new thermostat and calibrated it. It holds 350°F across the plate.", "normal", "problem", "Performance", "Mechanical"},
	{"dish_machine", "Dish machine leaving spots on glasses", "Glasses are coming out of the dish machine with white spots. We’ve tried more rinse aid.",
		"Hard water, most likely. Check the final rinse temperature too.", "Spots like that are usually hard water. We’ll check the water and the final rinse temperature on Wednesday.",
		"The final rinse was at 165°F and the water is hard. Adjusted the booster and fitted a scale filter; the glasses come out clear.", "low", "problem", "Performance", "Mechanical"},
	{"combi_oven", "Combi oven door won’t latch", "The door on the combi oven doesn’t latch any more, so it won’t start.",
		"Latch assembly. Installed in the spring, so it’s under warranty.", "That’s the door latch, and it’s covered by the warranty. Our technician will bring the part on Friday.",
		"Replaced the latch assembly under warranty. The door closes and the oven starts.", "high", "problem", "Breakdown", "Mechanical"},
	{"refrigeration", "Prep table cooler alarm going off", "The alarm on the sandwich prep table keeps beeping and the rail is at 45°F.",
		"Condenser coil is probably clogged with flour: it sits next to the bakery station.", "Please move the food to the walk-in for now. We’ll be there within four hours.",
		"The condenser coil was packed with flour. Cleaned it; the rail is back at 38°F. Showed the crew how to brush it weekly.", "urgent", "incident", "Breakdown", "Mechanical"},
	{"hood", "Hood fan making a grinding noise", "The exhaust fan on the hood started grinding this morning. It still runs.",
		"Fan bearing. We need roof access: call the building manager.", "Grinding like that is usually the fan bearing. We need roof access; can someone let us up tomorrow at 9?",
		"Replaced the fan bearings and the belt. It runs quietly.", "normal", "problem", "Performance", "Mechanical"},
	{"billing", "Copy of the service plan agreement", "Our accountant needs a copy of this year’s service plan agreement.",
		"Signed copy is in the account’s files.", "Here is the signed agreement, with the visit schedule for the year.", "Sent by mail as well.", "low", "question", "Other", "Other"},
	{"steamer", "Steamer trips the breaker", "The convection steamer takes forever to make steam, and now it trips the breaker.",
		"A shorted element. Bring two.", "A tripping breaker points to a heating element. We’ll come Monday morning with replacements.",
		"One element had shorted. Replaced both; the steamer is ready in twelve minutes.", "high", "problem", "Breakdown", "Electrical"},
	{"install", "Second ice machine hookup", "We’d like the second ice machine connected to the new filter line. When can you do it?",
		"Two hours with the plumber.", "We can do the hookup Wednesday after your lunch rush; it’s about two hours of work.",
		"Connected and flushed. Both machines run on the filtered line.", "normal", "task", "Installation", "Mechanical"},
	{"warranty", "Warranty registration for the new range", "Do we need to register the warranty on the range you installed, or did you do it?",
		"Registered on install day.", "We registered it on the day of the install. The warranty runs two years on parts and labor.",
		"Confirmation from the factory is attached.", "low", "question", "Feedback", "Other"},
	{"mixer", "Mixer knocking on second speed", "Our 60-quart mixer knocks on second speed, mostly with bread dough.",
		"Gearbox wear, likely. Check the transmission oil.", "Please stop using second speed until we look at it. We’ll come Thursday morning.",
		"The gearbox was low on oil and one gear was worn. Replaced the gear and refilled; it runs smoothly on every speed.", "high", "problem", "Performance", "Mechanical"},
	{"parts", "Order of spare dish racks", "We need ten more dish racks, the open kind for plates.",
		"Peg racks, ten in stock.", "Ten peg racks ship today and should be there Friday.", "Delivered Friday.", "low", "task", "Other", "Other"},
}

// statuses are a desk's mix: a few new, most worked or done, the old ones closed. Each is
// paired with how long ago such a request came in, in hours.
type desk struct {
	status string
	hours  float64
}

var statuses = []desk{
	{"new", 2}, {"open", 5}, {"pending", 26}, {"hold", 75}, {"solved", 9 * 24}, {"closed", 30 * 24}, {"solved", 16 * 24}, {"closed", 44 * 24},
	{"solved", 52 * 24}, {"new", 0.7}, {"open", 30}, {"closed", 120 * 24}, {"pending", 4 * 24}, {"closed", 75 * 24}, {"open", 50}, {"solved", 21 * 24},
	{"closed", 160 * 24}, {"hold", 8 * 24}, {"closed", 95 * 24}, {"new", 4}, {"solved", 3 * 24}, {"closed", 140 * 24}, {"open", 9}, {"closed", 60 * 24},
	{"pending", 6 * 24}, {"closed", 175 * 24}, {"solved", 12 * 24}, {"open", 70}, {"closed", 105 * 24}, {"solved", 25 * 24},
}

func (w *World) cases() {
	// Salesforce's thirty: sample.go's ten on its accounts, then each story again elsewhere.
	sample := []struct{ account, person int }{{1, 1}, {0, 0}, {5, 0}, {8, 0}, {0, 2}, {0, 1}, {3, 0}, {2, 0}, {7, 0}, {1, 0}}
	var customers []*Account
	for _, a := range w.Accounts {
		if a.Customer {
			customers = append(customers, a)
		}
	}
	for i := range 30 {
		var a *Account
		var p *Person
		if i < len(sample) {
			a = w.Accounts[sample[i].account]
			p = a.People[sample[i].person]
		} else {
			a = customers[(i*7)%len(customers)]
			p = a.People[i%2]
		}
		w.Cases = append(w.Cases, w.request(i, stories[i%len(stories)], a, p, statuses[i], fmt.Sprintf("%05d", 1001+i)))
	}
	// Zendesk's forty, Alderwood's own desk: the same kinds of trouble from other customers.
	for i := range 40 {
		a := customers[(i*11+5)%len(customers)]
		s := statuses[(i*7+3)%len(statuses)]
		w.Tickets = append(w.Tickets, w.request(i, stories[(i*5+2)%len(stories)], a, a.People[(i+1)%2], s, fmt.Sprintf("AKC-%d", 2101+i)))
	}
}

func (w *World) request(i int, s story, a *Account, p *Person, st desk, number string) *Case {
	return &Case{Subject: s.subject, Said: s.said, Note: s.note, Answer: s.answer, Closing: s.closing, Account: a, Person: p, Status: st.status, Priority: s.priority,
		Kind: s.kind, Origin: []string{"Phone", "Email", "Web"}[i%3], Equipment: s.equipment, Reason: s.reason, Type: s.typ, Number: number,
		Opened: w.Now.Add(-time.Duration((st.hours + float64(i%3)) * float64(time.Hour)))}
}

// steps are how a deal is worked, call by call, before it is won or lost.
var steps = []struct {
	kind, subject string
	body          [2]string // said one way on one deal and the other on the next
	in            bool
}{
	{"call", "Intro call with {first}", [2]string{"{first} called about {about}. Went over what they have now, the space, and when they need it.",
		"First call with {first} about {about}. They want it in before their busy season; sent the brochure."}, true},
	{"meeting", "Site visit at {account}", [2]string{"Walked the kitchen with {first} and measured for {about}. Power, water and drains are where they need to be.",
		"Measured the kitchen with {first}. The front door is tight, so {about} will come in through the back."}, false},
	{"email", "Quote: {deal}", [2]string{"{first}, here is the quote for {about}, delivered and installed. The price holds for 30 days.",
		"{first}, the quote for {about} is attached, with delivery, install and startup. Happy to go through it on a call."}, false},
	{"email", "Re: Quote: {deal}", [2]string{"Thanks. We’re going over it with the owners this week and will come back with questions.",
		"Got it, thanks. Can you hold this price until the end of the month?"}, true},
	{"call", "Follow-up on the quote", [2]string{"{first} is comparing our quote with one other. We’re close on price; our install date is what they like.",
		"{first} likes the quote but asked about financing. Sent the leasing terms."}, false},
	{"meeting", "Quote review with {first}", [2]string{"Went through the quote line by line with {first}. They asked for the first year of service in writing.",
		"{first} came to the showroom and saw it running. Asked about training for the crew."}, false},
	{"email", "Revised quote: {deal}", [2]string{"{first}, the revised quote adds the first year of preventive maintenance at no charge.",
		"{first}, the revised quote moves the install to a Monday, when the kitchen is closed."}, false},
	{"call", "Purchase order", [2]string{"The purchase order is with their accounting. {first} expects to send it this week.",
		"{first} has the sign-off. The paperwork is on its way."}, false},
}

var meeting = regexp.MustCompile(`^(Meet|Visit|Site walk|Tour|Walk|Board|Present|First meeting|First visit|Bake)`)

// timelines are six months of work on the deals: the calls, mail and meetings so far, the
// order and the install of each one won, the news of each one lost, the next step of each
// one open, and the notes and calls on accounts and leads between.
func (w *World) timelines() {
	add := func(a *Activity) {
		if a.At.After(w.Now.AddDate(0, 0, -182)) {
			w.Activities = append(w.Activities, a)
		}
	}
	for i, d := range w.Deals {
		p := d.People()[0]
		n, from, to := min(d.Stage+1, len(steps)), -(14 + 10*d.Stage + i%7*3), -1
		if !d.Open() {
			n, from, to = len(steps), d.Close-50, d.Close
			if d.Stage == Lost {
				n = 5
			}
		}
		for j := range n {
			s := steps[j]
			day := from + (to-from)*j/max(n-1, 1)
			if !d.Open() && j == n-1 {
				day = to
			}
			say := strings.NewReplacer("{first}", p.First, "{about}", d.About, "{account}", d.Account.Name, "{deal}", d.Name).Replace
			a := &Activity{Kind: s.kind, Subject: say(s.subject), In: s.in, Done: true, Body: say(s.body[i%2]), At: w.At(day, 8+(i+j*3)%9, (i*7+j*15)%4*15), Deal: d, Account: d.Account, Person: p}
			a.Minutes = map[string]int{"call": 6 + (i+j)%5*4, "meeting": 30 + (i+j)%3*15}[s.kind]
			add(a)
		}
		switch {
		case d.Stage == Won:
			add(&Activity{Kind: "email", Subject: "Signed order: " + d.Name, Body: "Here’s the signed order. When can you deliver?", In: true, Done: true,
				At: w.At(d.Close, 10+i%5, 0), Deal: d, Account: d.Account, Person: p})
			if d.Close+12 < 0 {
				add(&Activity{Kind: "meeting", Subject: "Install: " + d.Name, Body: "Installed and started up " + d.About + ". Trained the crew; they were cooking on it the same day.",
					Minutes: 240, Done: true, At: w.At(d.Close+12, 7, 0), Deal: d, Account: d.Account, Person: p})
			}
		case d.Stage == Lost:
			add(&Activity{Kind: "call", Subject: "Heard back from " + p.First, Body: d.Why, Minutes: 5, Done: true, At: w.At(d.Close, 15, 30), Deal: d, Account: d.Account, Person: p})
		default:
			// The next step: a meeting in the diary, or a task to do.
			due := []int{1, 2, 3, 5, 7, -1, 0, 9}[i%8]
			if meeting.MatchString(d.Next) {
				add(&Activity{Kind: "meeting", Subject: d.Next, Body: "With " + p.Name() + ", about " + d.About + ".", Minutes: 60, At: w.At(max(due, 1), 10, 0), Deal: d, Account: d.Account, Person: p})
			} else {
				add(&Activity{Kind: "task", Subject: d.Next, At: w.At(due, 9, 0), Deal: d, Account: d.Account, Person: p})
			}
		}
	}
	for _, n := range []struct {
		account, person, day int
		subject, body        string
	}{
		{0, 2, -20, "Prefers mail to calls", "Priya places the orders and prefers mail. Copy her on every quote."},
		{4, 0, -7, "Board meets monthly", "The school board approves purchases over $50,000 at its monthly meeting. Hank presents ours next."},
		{18, 0, -33, "Banquet season", "The lodge books weddings from May to October. Any install has to be done by the end of April."},
		{22, 1, -58, "Group purchasing", "Cottonwood buys through its group purchasing organization. Quote the contract price and the contract number."},
		{28, 0, -90, "Semester breaks", "Work in the dining halls only during semester breaks: winter and the summer."},
		{34, 0, -12, "Wedding season", "Fig & Thistle’s busiest months are June and September. No service visits on Fridays."},
	} {
		a := w.Accounts[n.account]
		w.Activities = append(w.Activities, &Activity{Kind: "note", Subject: n.subject, Body: n.body, At: w.At(n.day, 12, 0), Account: a, Person: a.People[n.person], Done: true})
	}
	for i, l := range w.Leads {
		if l.Became == nil && l.Working {
			w.Activities = append(w.Activities, &Activity{Kind: "call", Subject: "First call with " + l.First, Body: l.Note, Minutes: 8 + i%3*4, Done: true,
				At: w.At(-max(l.Days-1, 0), 11, 0), Lead: l})
		}
	}
}

func slug(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return -1
	}, s)
}
