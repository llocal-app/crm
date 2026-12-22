package engine

import "context"

// Trait is what the app says of an object that its row in the catalog doesn't.
type Trait struct {
	// Over is the field whose time says a record is history, which no duplicate rule matches, and
	// Became the object it is one of since: a report still counts it as what it was.
	Over, Became string
	// Private is the checkbox that hides a record from everyone but its owner.
	Private string
	// Pick is which rows a picker offers, for the kit's own tables: those not gone, unless it says.
	Pick string
	// Dress adds to a page of records what no field of theirs holds.
	Dress func(context.Context, *Page, Query) error
}

func (e *Engine) Trait(object string, t Trait) { e.traits[object] = t }

// Unit says what a field's number counts where its type does not, by its object and name:
// "case.solve_minutes".
func (e *Engine) Unit(field, unit string) { e.units[field] = unit }

// Signal names an event of the app's that is about no record: with own it is for one person,
// whose id it carries, and otherwise for everyone signed in.
func (e *Engine) Signal(name string, own bool) { e.signals[name] = own }
