package engine

import (
	"context"
	"errors"

	"github.com/llocal-app/crm/base/i18n"
)

type Arrived struct {
	*FileInfo
	part string
}

func (e *Engine) Arriving(ctx context.Context, list []Attachment) ([]Arrived, []string, error) {
	var files []Arrived
	var dropped []string
	var today int64
	if err := e.db.QueryRowContext(ctx, `SELECT coalesce(sum(f.size), 0) FROM file f JOIN item i ON i.id = f.item_id WHERE (i.direction = 'in' OR i.created_through = 'mail') AND f.created_at > ?`,
		e.Now().AddDate(0, 0, -1).UTC().Format(Stamp)).Scan(&today); err != nil {
		return files, nil, err
	}
	for _, a := range list {
		unkept := func(why i18n.Msg) {
			dropped = append(dropped, i18n.T("mail.file_unkept", "{name} was not kept. {why}", "name", a.Name, "why", why).String())
		}
		if a.Size > FileMost {
			unkept(i18n.T("mail.file_big", "A file that comes by mail is 25 MB at most."))
			continue
		}
		if today+a.Size > mailFilesMost {
			dropped = append(dropped, i18n.T("mail.files_most", "{name} was not kept: more files than {app} keeps in a day came by mail.", "name", a.Name).String())
			continue
		}
		body, err := a.Open()
		if err != nil {
			return files, nil, err
		}
		info, part, err := e.StageFile(ctx, a.Name, body)
		body.Close()
		var refusal *Error
		if errors.As(err, &refusal) {
			if e.Data.Remove(part); refusal.Status == 413 {
				unkept(*refusal.Msg)
			}
			continue
		}
		if part != "" {
			files = append(files, Arrived{info, part})
		}
		if err != nil {
			return files, nil, err
		}
		today += info.Size
	}
	return files, dropped, nil
}

func (e *Engine) Unstage(files []Arrived) {
	for _, f := range files {
		e.Data.Remove(f.part)
	}
}

const mailFilesMost = 200 << 20

func (e *Engine) KeepArrived(files []Arrived) error {
	for _, f := range files {
		if err := e.KeepFile(f.FileInfo, f.part); err != nil {
			return err
		}
	}
	return nil
}
