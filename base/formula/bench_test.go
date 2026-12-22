package formula

import (
	"testing"
	"time"
)

// A record as an engine would hand it over: values already read, looked up by field.
func benchRecord() Record {
	amount, probability, stage, closeDate, name := any(int64(468000)), any(int64(75)), any("Proposal/Price Quote"), any("2027-01-31"), any("Acme Supply: 40 seats")
	return Record{Value: func(r Ref) (any, error) {
		switch r.Field {
		case "amount":
			return amount, nil
		case "probability":
			return probability, nil
		case "name":
			if r.Object == "stage" {
				return stage, nil
			}
			return name, nil
		case "close_date":
			return closeDate, nil
		}
		return nil, nil
	}, Now: sampleNow, Zone: time.UTC}
}

var benchFormulas = map[string]string{
	"simple":     `Amount * Probability`,
	"typical":    `IF(ISPICKVAL(StageName, "Closed Won"), Amount * 0.02, 0)`,
	"text":       `Name & " (" & TEXT(Probability * 100) & "%)"`,
	"date":       `CloseDate - TODAY()`,
	"validation": `AND(Amount > 100000, ISBLANK(NextStep)) || CloseDate < TODAY()`,
}

func BenchmarkParse(b *testing.B) {
	for name, src := range benchFormulas {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := Parse(src, testCatalog, anywhere); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkEval(b *testing.B) {
	for name, src := range benchFormulas {
		f, err := Parse(src, testCatalog, anywhere)
		if err != nil {
			b.Fatal(err)
		}
		on := benchRecord()
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := f.Eval(on); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
