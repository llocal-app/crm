package engine

import (
	"context"
	"database/sql"
)

type CompanyPart struct {
	Of    func() any
	Read  func(ctx context.Context, q Queryer) (any, error)
	Shown func(ctx context.Context, q Queryer) (any, error)
	Save  func(ctx context.Context, tx *sql.Tx, own any) error
}

func (e *Engine) CompanyPart(p CompanyPart) { e.company = p }

func (c Company) MarshalJSON() ([]byte, error) {
	type plain Company
	return spliced(plain(c), c.Own)
}

func (s CompanySettings) MarshalJSON() ([]byte, error) {
	type plain CompanySettings
	return spliced(plain(s), s.Own)
}

func (s *CompanySettings) UnmarshalJSON(raw []byte) error {
	type plain CompanySettings
	return parted(raw, (*plain)(s), &s.Own)
}
