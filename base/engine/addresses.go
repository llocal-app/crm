package engine

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// OutsideAddress is one an Admin lets letters go to, or a domain, for everyone there.
type OutsideAddress struct {
	ID      int64  `json:"id"`
	Address string `json:"address"`
}

// KeptToList has letters of these purposes go outside only to who is on the Admins' list, as those of a flow kept to a
// place do. It is asked as one is saved or written, and again as it leaves.
func (e *Engine) KeptToList(purposes ...string) {
	e.notices.listed = append(e.notices.listed, purposes...)
}

func whose(ctx context.Context, q Queryer, address string) (person int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT id FROM _user WHERE lower(email) = lower(?) AND gone_at IS NULL`, address).Scan(&person)
	return person, Ignore(err, sql.ErrNoRows)
}

func (e *Engine) onList(ctx context.Context, q Queryer, address string) (bool, error) {
	err := e.Exists(ctx, q, `SELECT 1 FROM outside_address WHERE address IN (lower(?1), lower(substr(?1, instr(?1, '@') + 1)))`, address)
	return err == nil, Ignore(err, sql.ErrNoRows)
}

// Letters refuses addresses that such a letter may not go to: neither here, nor on the list.
func (e *Engine) Letters(ctx context.Context, q Queryer, field string, addresses []string) error {
	var not []string
	for _, one := range addresses {
		if one = strings.ToLower(strings.TrimSpace(one)); !EmailForm.MatchString(one) {
			return RefusingOn(field, i18n.T("flow.mail_address", "“{address}” is no address to write to.", "address", one))
		}
		here, err := whose(ctx, q, one)
		if err != nil {
			return err
		} else if may, err := e.onList(ctx, q, one); err != nil {
			return err
		} else if here == 0 && !may && !slices.Contains(not, one) {
			not = append(not, one)
		}
	}
	if len(not) == 0 {
		return nil
	}
	refusal := RefusingOn(field, i18n.T("mail.not_allowed", "Only an Admin allows letters to {address}, outside the company.", "address", Listed(not)))
	refusal.Ask = strings.Join(not, ",")
	return refusal
}

// astray refuses, as it leaves, a letter that may no longer go where it was let: to who can't see now what it is about, or
// to an address taken off the list.
func (e *Engine) astray(ctx context.Context, o *Outgoing) (string, error) {
	if !o.flow.Valid && !slices.Contains(e.notices.listed, o.Purpose) {
		return "", nil
	}
	for _, to := range o.Mail.To {
		person, err := whose(ctx, e.db, to)
		if err != nil {
			return "", err
		} else if person == 0 {
			if may, err := e.onList(ctx, e.db, to); err != nil || !may {
				return "Not sent: no Admin allows letters to " + to + ".", err
			}
			continue
		} else if !o.about.Valid {
			continue
		}
		them, err := e.People(ctx, person)
		if err != nil {
			return "", err
		}
		if page, err := e.PageOf(ctx, them, o.about.Int64); err != nil || page == "" {
			return "Not sent: its reader can no longer open the record.", err
		}
	}
	return "", nil
}

func (e *Engine) outsideAddresses(ctx context.Context) ([]OutsideAddress, error) {
	out := []OutsideAddress{}
	return out, Each(ctx, e.db, `SELECT id, address FROM outside_address ORDER BY substr(address, instr(address, '@') + 1), address`, nil, func(rows *sql.Rows) error {
		var a OutsideAddress
		err := rows.Scan(&a.ID, &a.Address)
		out = append(out, a)
		return err
	})
}

// AllowLetters puts an address on the list, or everyone at a domain.
func (e *Engine) AllowLetters(ctx context.Context, v *Viewer, address string) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	address = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(address)), "@")
	if FreeMail(address) {
		return RefusingOn("address", i18n.T("mail.anyones", "Anyone can have an address at {domain}. Allow them one by one.", "domain", address))
	} else if !strings.Contains(address, "@") {
		address = NormalDomain(address)
	} else if !EmailForm.MatchString(address) {
		address = ""
	}
	if address == "" {
		return RefusingOn("address", i18n.T("mail.allow_what", "Give an address, or everyone at one: till@shop.example, or shop.example."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := CmpErr(w.Exec(`INSERT INTO outside_address (address, created_at, created_by) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, address, w.Now, w.Me()), w.Audit("mail", "made", address, nil)); err != nil {
			return err
		}
		return w.allowed(func(a *Wish) bool {
			return a.Address != "" && (a.Address == address || strings.HasSuffix(a.Address, "@"+address))
		})
	})
}

func (e *Engine) StopLetters(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var address string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM outside_address WHERE id = ? RETURNING address`, id).Scan(&address); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("mail.not_listed", "That address isn’t on the list.")))
		}
		return w.Audit("mail", "removed", address, nil)
	})
}
