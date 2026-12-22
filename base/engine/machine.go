package engine

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

func asMachine(kind string, id int64, name, role string, maker int64) *Viewer {
	name = map[string]string{"key": "API: ", "inbound": "Inbound: "}[kind] + name
	v := &Viewer{ID: maker, Name: name, Roles: []string{role}, Admin: role == "admin", Through: name, Machine: fmt.Sprint(kind, ":", id)}
	if kind == "key" {
		v.Key = id
	}
	return v
}

// machine is a key or an address by what a run keeps of it, holding what it holds now.
func (e *Engine) machine(ctx context.Context, q Queryer, named string) (*Viewer, error) {
	kind, number, _ := strings.Cut(named, ":")
	id, _ := strconv.ParseInt(number, 10, 64)
	var name, role string
	var maker int64
	err := q.QueryRowContext(ctx, `SELECT name, role, coalesce(created_by, 0) FROM `+map[string]string{"key": "machine_key WHERE revoked_at IS NULL AND", "inbound": "inbound WHERE"}[kind]+` id = ?`, id).Scan(&name, &role, &maker)
	if err == sql.ErrNoRows {
		return nil, Refusing(400, i18n.T("key.gone", "The key or address it came by is no longer there."))
	}
	return asMachine(kind, id, name, role, maker), err
}

func (e *Engine) whoever(ctx context.Context, q Queryer, person int64, machine string) (*Viewer, error) {
	if machine != "" {
		return e.machine(ctx, q, machine)
	}
	return e.People(ctx, person)
}

// came is the machine that set a run off, where no person did.
type came struct {
	By   string `json:"by,omitempty"`
	Name string `json:"by_name,omitempty"`
}

func (v *Viewer) came() came {
	if v == nil || v.Machine == "" {
		return came{}
	}
	return came{v.Machine, v.Name}
}

func (c came) in(cause map[string]any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, cause)
	if c.By != "" {
		out["by"], out["by_name"] = c.By, c.Name
	}
	return out
}
