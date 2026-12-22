package engine

import (
	"context"
	"database/sql"
	"math"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

type Papers struct {
	Terms string `json:"quote_terms"`
	Documents
	HasLogo bool `json:"has_logo"`
}

type Documents struct {
	Address   string  `json:"document_address"`
	Phone     string  `json:"document_phone"`
	Email     string  `json:"document_email"`
	TaxNumber string  `json:"document_tax_number"`
	TaxRate   float64 `json:"tax_rate"`
}

type taxed struct {
	Rate float64 `json:"tax_rate,omitempty"`
}

func (e *Engine) TaxRate() float64 { return e.Catalog().Company.Own.(taxed).Rate }

func (e *Engine) papers() {
	e.CompanyPart(base.CompanyPart{
		Of: func() any { return new(Papers) },
		Read: func(ctx context.Context, q base.Queryer) (any, error) {
			p := new(Papers)
			return p, q.QueryRowContext(ctx, `SELECT quote_terms, document_address, document_phone, document_email, document_tax_number, tax_rate / 100.0, logo IS NOT NULL FROM company`).
				Scan(&p.Terms, &p.Address, &p.Phone, &p.Email, &p.TaxNumber, &p.TaxRate, &p.HasLogo)
		},
		Shown: func(ctx context.Context, q base.Queryer) (any, error) {
			var t taxed
			err := q.QueryRowContext(ctx, `SELECT tax_rate / 100.0 FROM company`).Scan(&t.Rate)
			return t, err
		},
		Save: func(ctx context.Context, tx *sql.Tx, own any) error {
			p := own.(*Papers)
			if len(p.Terms) > 20000 {
				return base.RefusingOn("quote_terms", i18n.T("company.terms", "Terms are under 20,000 letters."))
			}
			for _, f := range []struct {
				name  string
				value *string
				most  int
			}{{"document_address", &p.Address, 500}, {"document_phone", &p.Phone, 40}, {"document_email", &p.Email, 254}, {"document_tax_number", &p.TaxNumber, 60}} {
				if *f.value = strings.TrimSpace(*f.value); len(*f.value) > f.most {
					return base.RefusingOn(f.name, i18n.T("company.document_long", "Keep it under {n, number} characters.", "n", f.most))
				}
			}
			if p.TaxRate < 0 || p.TaxRate > 100 || math.Round(p.TaxRate*100) != p.TaxRate*100 {
				return base.RefusingOn("tax_rate", i18n.T("company.tax_rate_form", "A tax rate is a percent from 0 to 100, to two places: 8.81."))
			}
			if p.Email != "" && !base.EmailForm.MatchString(p.Email) {
				return base.RefusingOn("document_email", i18n.T("company.document_email", "An email is an address like sales@example.com."))
			}
			_, err := tx.ExecContext(ctx, `UPDATE company SET quote_terms = ?, document_address = ?, document_phone = ?, document_email = ?, document_tax_number = ?, tax_rate = ?`,
				strings.TrimSpace(p.Terms), p.Address, p.Phone, p.Email, p.TaxNumber, int64(math.Round(p.TaxRate*100)))
			return err
		},
	})
}
