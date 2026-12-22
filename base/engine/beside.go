package engine

import (
	"fmt"
	"strings"
)

var (
	followersCount = &Field{Name: "count", Label: "Followers", Type: "number"}
	filesCount     = &Field{Name: "count", Label: "Files", Type: "number"}
	viewedField    = &Field{Name: "viewed_at", Label: "Viewed", Type: "datetime"}
)

// beside reads what is kept beside a record as a field of it, unless its object has a field of that name.
func (s *Select) beside(rec, path string) (*Field, string) {
	if of, blank := strings.CutSuffix(path, ".blank"); blank {
		if f, x := s.beside(rec, of); f != nil {
			return blankField, "(" + x + " IS NULL)"
		}
		return nil, ""
	}
	switch path {
	case "followers", "followers.name":
		f := &Field{Name: "followers", Label: "Followers", Type: "multi_lookup", Lookup: "user", Of: s.c.ByName["user"]}
		x := fmt.Sprintf("(SELECT group_concat(user_id, ';') FROM (SELECT f.user_id FROM follower f WHERE f.record_id = %s.id%s ORDER BY 1))", rec, s.following())
		if path != f.Name {
			return namesField, s.names(x, f)
		}
		return f, x
	case "followers.count":
		return followersCount, fmt.Sprintf("(SELECT count(*) FROM follower f WHERE f.record_id = %s.id%s)", rec, s.following())
	case "files.count":
		return filesCount, fmt.Sprintf("(SELECT count(*) FROM file f WHERE f.record_id = %s.id AND f.is_draft = 0 AND %s)", rec, s.ofFile())
	case "viewed_at":
		return viewedField, fmt.Sprintf("(SELECT viewed_at FROM recent_view WHERE record_id = %s.id AND user_id = %d)", rec, s.v.Self())
	}
	return nil, ""
}

// following keeps the followers f read to those the reader may see follow it.
func (s *Select) following() string {
	if s.free {
		return ""
	}
	return s.e.scopedRows("follower", "f", s.v)
}

// touched is what someone made, changed or spoke on, as far as the reader may see that they did.
func (s *Select) touched(f Filter) (string, error) {
	when, _ := f.Value.(map[string]any)
	since, until, err := s.window(when)
	if err != nil {
		return "", err
	}
	by := ""
	if raw, given := when["by"]; given {
		ids, err := s.ids(&Field{Label: "By"}, "user", raw)
		if err != nil {
			return "", err
		}
		by = " IN (" + ids + ")"
	}
	at := func(who, column string) string {
		cond := who + " IS NOT NULL"
		if by != "" {
			cond = who + by
		}
		if since != "" {
			cond += " AND " + column + " >= " + since
		}
		if until != "" {
			cond += " AND " + column + " < " + until
		}
		return cond
	}
	var seen []int64
	for _, x := range s.root.o.Fields {
		if x.ID != 0 && (s.free || s.e.Access.Field(s.v, x) != "hidden") {
			seen = append(seen, x.ID)
		}
	}
	return fmt.Sprintf(`(%s OR r.id IN (SELECT h.record_id FROM field_history h WHERE h.field_id IN (%s) AND %s%s
		UNION SELECT cl.record_id FROM item i JOIN conversation c ON c.id = i.conversation_id JOIN conversation_link cl ON cl.conversation_id = c.id WHERE %s AND (%s) IS 1))`,
		at("r.created_by", "r.created_at"), Ints(seen), at("h.changed_by", "h.changed_at"), s.e.present(s.c, s.root.o, "h.record_id", "h.field_id"), at("i.created_by", "i.occurred_at"), s.heard("c", "i")), nil
}
