package engine

// Guard is asked of a record before anything that hangs on it changes: what goes with it when it is deleted, and what is said
// on it, filed on it or follows it. It holds whoever does so, by whichever road.
func (e *Engine) Guard(ask func(w *Work, record int64) error) { e.guard = ask }

func (w *Work) guarded(records ...int64) error {
	if w.e.guard == nil {
		return nil
	}
	for _, id := range records {
		if err := w.e.guard(w, id); err != nil {
			return err
		}
	}
	return nil
}

// hangs asks it of each record these rows of an object go with.
func (w *Work) hangs(o *Object, rows ...map[string]any) error {
	for _, f := range o.Fields {
		if f.OnDelete != "cascade" {
			continue
		}
		for _, row := range rows {
			if on := Num(row[f.Name]); on != 0 {
				if err := w.guarded(on); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// spokenOn asks it of the records an activity is on.
func (w *Work) spokenOn(item int64) error {
	records, err := w.IDs(`SELECT l.record_id FROM conversation_link l JOIN item i ON i.conversation_id = l.conversation_id WHERE i.id = ?`, item)
	return CmpErr(err, w.guarded(records...))
}
