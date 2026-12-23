package rich

import "encoding/json"

// A long text takes a hundred times its length while it is read, and while it is written as JSON. Two are at it at once in the
// whole app, whoever asks, and the rest wait: every way into the package goes by here.
const long = 16 << 10

var gate = make(chan struct{}, 2)

func turn(length int) (over func()) {
	if length < long {
		return func() {}
	}
	gate <- struct{}{}
	return func() { <-gate }
}

// From reads what is sent: a document, a web page's HTML, or Markdown with its lines as they were typed.
func From(text string) (Node, error) {
	defer turn(len(text))()
	return from(text)
}

// Sent is From, as the JSON it is kept as.
func Sent(text string) (json.RawMessage, error) {
	defer turn(len(text))()
	doc, err := from(text)
	if err != nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// Stored reads what a table holds: a document, or the HTML kept before there were any.
func Stored(text string) Node {
	defer turn(len(text))()
	return stored(text)
}

// Shown is Stored, as the JSON a screen gets.
func Shown(text string) json.RawMessage {
	defer turn(len(text))()
	raw, _ := json.Marshal(stored(text))
	return raw
}

func Read(raw []byte) (Node, error) {
	defer turn(len(raw))()
	return parsed(raw)
}

func FromHTML(text string) Node {
	defer turn(len(text))()
	return fromHTML(text)
}

func FromMarkdown(text string) Node {
	defer turn(len(text))()
	return kept(false).doc(text)
}

func FromLines(text string) Node {
	defer turn(len(text))()
	return kept(true).doc(text)
}
