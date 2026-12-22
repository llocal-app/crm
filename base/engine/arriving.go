package engine

import (
	"context"
	"errors"

	"github.com/llocal-app/crm/base/i18n"
)

// Arrived is a file staged on its way in: what it is, and its bytes beside the store.
type Arrived struct {
	*FileInfo
	part string
}

// Arriving stages the files someone sends, by mail or with a form, each read once and never
// more than the largest file kept, and no more in a day than mailFilesMost;
// what is not kept is named in a sentence for the message it came with. Unstage removes what
// was not put in the store.
func (e *Engine) Arriving(ctx context.Context, list []Attachment) ([]Arrived, []string, error) {
	var files []Arrived
	var dropped []string
	var today int64
	if err := e.db.QueryRowContext(ctx, `SELECT coalesce(sum(f.size), 0) FROM file f JOIN item i ON i.id = f.item_id WHERE (i.direction = 'in' OR i.created_through = 'mail') AND f.created_at > ?`,
		e.Now().AddDate(0, 0, -1).UTC().Format(Stamp)).Scan(&today); err != nil {
		return files, nil, err
	}
	for _, a := range list {
		over := i18n.T("mail.file_big", "{name} was over 25 MB, so it was not kept.", "name", a.Name).String()
		if a.Size > FileMost {
			dropped = append(dropped, over)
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
		info, part, err := e.StageFile(a.Name, body)
		body.Close()
		var refusal *Error
		if errors.As(err, &refusal) {
			if e.Data.Remove(part); refusal.Status == 413 {
				dropped = append(dropped, over)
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

// mailFilesMost is what mail may bring in files in a day, so that strangers never fill the
// disk the records share.
const mailFilesMost = 200 << 20

// KeepArrived puts a staged file in the store.
func (e *Engine) KeepArrived(files []Arrived) error {
	for _, f := range files {
		if err := e.KeepFile(f.FileInfo, f.part); err != nil {
			return err
		}
	}
	return nil
}
