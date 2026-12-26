package engine

import (
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

var foundations = strings.Fields(`activity approval bond bond_asked bond_item linked_app bond_news bond_reader card_news card_watch business_hours business_hours_interval company connection conversation conversation_link
	dashboard dashboard_tile delivery draft emoji external_ref field_access field_history field_link field_span file file_link flow flow_line flow_run flow_version folder follower holiday holiday_hours
	import_changed import_made import_mapping import_pull import_run import_set inbound inbound_log integration item item_bin item_file item_mention item_reaction item_revision item_search
	job machine_key mailbox mailbox_address connect_state sync_failure notice_carrier outbox outside_address notification object_access pending_user picture pipeline pipeline_field pin push push_device push_key recent_view recent_work record record_link record_tag report report_share report_schedule
	same_apart same_key same_merge same_moved same_pair search setup_audit share source_owner stage stage_field star tag team team_hours team_object text_start text_stem text_word upload user user_setting view_columns webhook user_seen`)

func TestTheFoundationNamesNothingOfTheCRM(t *testing.T) {
	e := start(t)
	ours := func(query string) string {
		var names []string
		ok(t, base.Each(ctx, e.DB(), query, nil, func(rows *sql.Rows) error {
			var name string
			err := rows.Scan(&name)
			if !slices.Contains(foundations, name) {
				names = append(names, name)
			}
			return err
		}))
		return strings.Join(names, "|")
	}
	objects, tables := ours(`SELECT name FROM _object WHERE name NOT IN ('event', 'person', 'task')`), ours(`SELECT name FROM sqlite_master WHERE type IN ('table', 'view') AND name NOT LIKE '\_%' ESCAPE '\'`)
	named := regexp.MustCompile(`^(` + objects + `)$|\b(FROM|JOIN|INTO|UPDATE)\s+(` + tables + `)\b|\bCRM\b`)
	inScreens := regexp.MustCompile(`['"](` + objects + `)['"]|\bCRM\b`)
	ok(t, filepath.WalkDir("../base", func(path string, d fs.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ".ts" {
			src, err := os.ReadFile(path)
			for _, name := range inScreens.FindAllString(string(src), -1) {
				if strings.Trim(name, `'"`) != "person" { // the mark of anyone, not the object
					t.Errorf("%s names %s: the CRM registers what is its own", path, name)
				}
			}
			return err
		}
		if err != nil || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files := token.NewFileSet()
		f, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
				if s, _ := strconv.Unquote(l.Value); named.MatchString(s) {
					t.Errorf("%s names %q: the CRM registers what is its own", files.Position(l.Pos()), named.FindString(s))
				}
			}
			return true
		})
		return nil
	}))
}
