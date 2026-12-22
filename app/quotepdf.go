package app

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// A quote as a PDF, to go with the mail that sends it: the sheet the page prints, in the same
// words, drawn in the PDF standard's own Helvetica so it needs no font file, on as many Letter
// pages as it takes, the lines' head again on each, a running head and "Page 1 of 2". A letter
// Helvetica cannot draw is written as its inkFace Latin letter, else as a question mark; the
// customer's link shows every letter.

const (
	sheetW, sheetH = 612.0, 792.0
	margin         = 54.0
	footRoom       = 36.0
)

type pdfFace struct {
	size float64
	bold bool
	gray float64
}

var (
	inkFace   = pdfFace{size: 10}
	boldFace  = pdfFace{size: 10, bold: true}
	noteFace  = pdfFace{size: 8.5, gray: 0.4}
	labelFace = pdfFace{size: 8, bold: true, gray: 0.45}
	titleFace = pdfFace{size: 16, bold: true}
)

// sheetPDF lays a paper out page by page; y runs down from the top of the page.
type sheetPDF struct {
	pages []*bytes.Buffer
	on    int
	y     float64
	again func()
}

func (d *sheetPDF) page() {
	d.pages = append(d.pages, &bytes.Buffer{})
	d.on, d.y = len(d.pages)-1, margin
	if len(d.pages) > 1 {
		d.y += 18
	}
	if d.again != nil {
		d.again()
	}
}

// room starts a new page when h does not fit on this one.
func (d *sheetPDF) room(h float64) {
	if d.y+h > sheetH-margin-footRoom {
		d.page()
	}
}

func (d *sheetPDF) text(x, y float64, f pdfFace, s string) {
	font := "F1"
	if f.bold {
		font = "F2"
	}
	fmt.Fprintf(d.pages[d.on], "BT /%s %.1f Tf %.2f g %.2f %.2f Td (%s) Tj ET\n", font, f.size, f.gray, x, sheetH-y-f.size*0.8, pdfText(winText(s)))
}

func (d *sheetPDF) right(x, y float64, f pdfFace, s string) { d.text(x-inked(s, f), y, f, s) }

func (d *sheetPDF) rule(x1, x2, y, w, gray float64) {
	fmt.Fprintf(d.pages[d.on], "%.2f G %.2f w %.2f %.2f m %.2f %.2f l S\n", gray, w, x1, sheetH-y, x2, sheetH-y)
}

// lines writes words wrapped to a inked from x, and answers how far down they reach.
func (d *sheetPDF) lines(x, y, w float64, f pdfFace, s string) float64 {
	for _, l := range wrapped(s, w, f) {
		d.text(x, y, f, l)
		y += f.size * 1.35
	}
	return y
}

func (p *paper) pdf() []byte {
	say := func(m i18n.Msg) string { return m.In(p.Lang) }
	d := &sheetPDF{}
	d.page()
	full := sheetW - 2*margin

	// The seller on the left, the quote's number and days on the right.
	left := d.lines(margin, d.y, 280, pdfFace{size: 15, bold: true}, p.Seller.Name)
	for _, l := range append(append([]string{}, p.Address...), p.Seller.Phone, p.Seller.Email) {
		if l != "" {
			left = d.lines(margin, left+2, 280, noteFace, l)
		}
	}
	if p.Seller.TaxNumber != "" {
		left = d.lines(margin, left+2, 280, noteFace, say(i18n.T("quote.tax_number", "Tax no. {n}", "n", p.Seller.TaxNumber)))
	}
	d.right(sheetW-margin, d.y, labelFace, strings.ToUpper(say(i18n.T("quote.kind", "Quote"))))
	d.right(sheetW-margin, d.y+12, pdfFace{size: 20, bold: true}, p.Number)
	at := d.y + 40
	for _, row := range [][2]string{{say(i18n.T("quote.prepared", "Prepared")), p.Prepared}, {say(i18n.T("quote.good_until", "Good until")), p.Expire}} {
		if row[1] != "" {
			d.right(sheetW-margin, at, pdfFace{size: 9, bold: true}, row[1])
			d.right(sheetW-margin-inked(row[1], pdfFace{size: 9, bold: true})-10, at, pdfFace{size: 9, gray: 0.45}, row[0])
			at += 13
		}
	}
	d.y = max(left, at) + 26

	// Whom it is for, and who prepared it.
	d.text(margin, d.y, labelFace, say(i18n.T("quote.for", "For")))
	to := d.y + 13
	for i, l := range append(append([]string{}, p.To...), p.Contact, p.Email, p.Phone) {
		if l != "" {
			to = d.lines(margin, to, 250, map[bool]pdfFace{true: boldFace, false: inkFace}[i == 0], l)
		}
	}
	by := d.y + 13
	if p.Owner != "" {
		d.text(margin+full/2, d.y, labelFace, say(i18n.T("quote.prepared_by", "Prepared by")))
		by = d.lines(margin+full/2, by, full/2, boldFace, p.Owner)
		if p.OwnerEmail != "" {
			by = d.lines(margin+full/2, by, full/2, inkFace, p.OwnerEmail)
		}
	}
	d.y = max(to, by) + 22
	d.y = d.lines(margin, d.y, full, titleFace, p.Name) + 12

	// The lines, their head again on every page they run onto.
	amount := sheetW - margin
	discount, price := amount-80, amount-80
	if p.Discounts {
		price -= 70
	}
	qty := price - 76
	item := qty - 40 - margin
	head := func() {
		d.text(margin, d.y, labelFace, say(i18n.T("quote.item", "Item")))
		d.right(qty, d.y, labelFace, say(i18n.T("quote.qty", "Qty")))
		d.right(price, d.y, labelFace, say(i18n.T("quote.price", "Price")))
		if p.Discounts {
			d.right(discount, d.y, labelFace, say(i18n.T("quote.discount", "Discount")))
		}
		d.right(amount, d.y, labelFace, say(i18n.T("quote.line_total", "Amount")))
		d.rule(margin, amount, d.y+14, 0.9, 0)
		d.y += 24
	}
	d.again = head
	head()
	for i, l := range p.Lines {
		notes := wrapped(l.Description, item, noteFace)
		if l.NoTax {
			notes = append(notes, say(i18n.T("quote.line_no_tax", "No tax")))
		}
		names := wrapped(l.Name, item, inkFace)
		h := float64(len(names))*inkFace.size*1.35 + float64(len(notes))*noteFace.size*1.35 + 14
		d.room(h)
		top := d.y
		d.right(qty, top, inkFace, l.Quantity)
		d.right(price, top, inkFace, l.Price)
		if p.Discounts {
			d.right(discount, top, inkFace, l.Discount)
		}
		d.right(amount, top, boldFace, l.Total)
		below := d.lines(margin, top, item, inkFace, l.Name)
		for _, n := range notes {
			d.text(margin, below, noteFace, n)
			below += noteFace.size * 1.35
		}
		d.y = below + 8
		if i < len(p.Lines)-1 {
			d.rule(margin, amount, d.y-3, 0.5, 0.78)
		}
		d.y += 4
	}

	// The totals, kept together under the lines.
	var sums [][2]string
	if p.Subtotal != "" {
		sums = append(sums, [2]string{say(i18n.T("quote.subtotal", "Subtotal")), p.Subtotal})
	}
	if p.Discount != "" {
		sums = append(sums, [2]string{say(i18n.T("quote.discount", "Discount")), p.Discount})
	}
	if p.Tax != "" && p.TaxRate != 0 {
		sums = append(sums, [2]string{say(i18n.T("quote.tax_rate", "Tax at {p, number}%", "p", p.TaxRate)), p.Tax})
	} else if p.Tax != "" {
		sums = append(sums, [2]string{say(i18n.T("quote.tax", "Tax")), p.Tax})
	} else if p.Exempt {
		sums = append(sums, [2]string{say(i18n.T("quote.tax", "Tax")), say(i18n.T("quote.exempt", "Exempt"))})
	}
	if p.Shipping != "" {
		sums = append(sums, [2]string{say(i18n.T("quote.shipping", "Shipping")), p.Shipping})
	}
	d.room(float64(len(sums))*16 + 40)
	from := amount - 240
	d.rule(from, amount, d.y+2, 0.5, 0.78)
	d.y += 10
	for _, s := range sums {
		d.text(from, d.y, pdfFace{size: 10, gray: 0.35}, s[0])
		d.right(amount, d.y, inkFace, s[1])
		d.y += 16
	}
	if p.Total != "" {
		d.rule(from, amount, d.y, 0.9, 0)
		d.y += 8
		d.text(from, d.y, pdfFace{size: 12, bold: true}, say(i18n.T("quote.total", "Total")))
		d.right(amount, d.y, pdfFace{size: 12, bold: true}, p.Total)
		d.y += 22
	}
	d.again = nil

	if p.Terms != "" {
		d.room(40)
		d.y += 10
		d.text(margin, d.y, labelFace, say(i18n.T("quote.terms", "Terms")))
		d.y += 13
		for _, l := range wrapped(p.Terms, full, pdfFace{size: 9, gray: 0.3}) {
			d.room(12)
			d.text(margin, d.y, pdfFace{size: 9, gray: 0.3}, l)
			d.y += 12
		}
	}

	// Where it is signed, when it is accepted on paper.
	d.room(52)
	d.y += 36
	gap := 18.0
	cell := (full - 2*gap) / 5
	x := margin
	for i, w := range []float64{2, 1, 2} {
		d.rule(x, x+cell*w, d.y, 0.75, 0)
		d.text(x, d.y+5, noteFace, []string{say(i18n.T("quote.sign_name", "Accepted by (name)")), say(i18n.T("quote.sign_date", "Date")), say(i18n.T("quote.sign_signature", "Signature"))}[i])
		x += cell*w + gap
	}

	// Each page's head and footRoom, once the count of pages is known.
	f := pdfFace{size: 7.5, gray: 0.4}
	for i := range d.pages {
		d.on = i
		if i > 0 {
			d.text(margin, margin-6, f, p.Seller.Name)
			d.right(sheetW-margin, margin-6, f, say(i18n.T("quote.pdf_head", "Quote {number}", "number", p.Number)))
		}
		d.text(margin, sheetH-margin+8, f, p.Number+" · "+p.Name)
		d.right(sheetW-margin, sheetH-margin+8, f, say(i18n.T("quote.page", "Page {page} of {pages}", "page", i+1, "pages", len(d.pages))))
	}
	return d.file()
}

// file is the pages as a PDF: a catalog, the pages, the two fonts, and each page's drawing.
func (d *sheetPDF) file() []byte {
	var b bytes.Buffer
	var at []int
	obj := func(body string) {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(at), body)
	}
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	var kids []string
	for i := range d.pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", 5+2*i))
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", sheetW, sheetH, 6+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", p.Len(), p.String()))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, o := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, xref)
	return b.Bytes()
}

// The letters of WinAnsi above ASCII that are not Latin-1's; and Latin Extended-A, U+0100 to
// U+017F, each as the inkFace letter Helvetica draws in its place.
var (
	winAnsi = map[rune]byte{'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8a, '‹': 0x8b, 'Œ': 0x8c, 'Ž': 0x8e,
		'‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9a, '›': 0x9b, 'œ': 0x9c, 'ž': 0x9e, 'Ÿ': 0x9f, ' ': ' ', ' ': ' ', '‑': '-', '−': '-'}
	latinA = "AaAaAa" + "CcCcCcCc" + "DdDd" + "EeEeEeEeEe" + "GgGgGgGg" + "HhHh" + "IiIiIiIiIi" + "Ii" + "Jj" + "Kkk" + "LlLlLlLlLl" + "NnNnNnnNn" + "OoOoOoOo" + "RrRrRr" + "SsSsSsSs" + "TtTtTt" + "UuUuUuUuUuUu" + "Ww" + "YyY" + "ZzZzZz" + "s"
)

// winText is text as WinAnsi bytes.
func winText(s string) string {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch b, ok := winAnsi[r]; {
		case ok:
			out = append(out, b)
		case r < 0x80 || r >= 0xa0 && r <= 0xff:
			out = append(out, byte(r))
		case r >= 0x100 && r <= 0x17f:
			out = append(out, latinA[r-0x100])
		default:
			out = append(out, '?')
		}
	}
	return string(out)
}

func pdfText(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`, "\r", " ", "\n", " ").Replace(s)
}

// Helvetica's and Helvetica-Bold's helvetica of the printable ASCII letters, in thousandths of the size.
var helvetica = [2][95]int{
	{278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
		1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
		333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584},
	{278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611,
		975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556,
		333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584},
}

// latin1 is each Latin-1 letter from U+00C0 as the ASCII letter its inked is near.
const latin1 = "AAAAAAACEEEEIIIIDNOOOOO+OUUUUYPsaaaaaaaceeeeiiiidnooooo+ouuuuypy"

func inked(s string, f pdfFace) float64 {
	n := 0
	for _, c := range []byte(winText(s)) {
		switch {
		case c >= 0xc0:
			c = latin1[c-0xc0]
		case c == 0x91 || c == 0x92 || c == 0xb7 || c == 0xa0:
			c = '.'
		case c == 0x97 || c == 0x85:
			c = 'W'
		case c >= 0x7f:
			c = 'n'
		case c < 32:
			c = ' '
		}
		n += helvetica[map[bool]int{false: 0, true: 1}[f.bold]][c-32]
	}
	return float64(n) * f.size / 1000
}

// wrapped breaks words into lines no wider than w, keeping the lines a writer broke.
func wrapped(s string, w float64, f pdfFace) []string {
	var out []string
	for _, para := range strings.Split(strings.TrimSpace(s), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if line != "" && inked(line+" "+word, f) > w {
				out = append(out, line)
				line = word
			} else if line != "" {
				line += " " + word
			} else {
				line = word
			}
		}
		if line != "" || len(para) == 0 && s != "" {
			out = append(out, line)
		}
	}
	return out
}
