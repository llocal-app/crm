package engine

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/rich"
)

// Knowledge: articles are records, edited as a draft and published as numbered versions.
// Readers outside the company see only an article's published version, and only of an
// article that is public and not in the bin: a draft, an internal article and an edit not
// yet published never reach the help center, whichever road is taken to it.

var slugWords = regexp.MustCompile(`[^a-z0-9]+`)

// articleSteps give a new article an address under /help from its title, unused by another.
func (e *Engine) articleSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	slug := strings.Trim(slugWords.ReplaceAllString(strings.ToLower(base.Str(ch.Values["slug"])), "-"), "-")
	if slug == "" && ch.New {
		slug = strings.Trim(slugWords.ReplaceAllString(strings.ToLower(base.Str(ch.Values["title"])), "-"), "-")
	}
	if slug == "" {
		return nil
	}
	slug = base.Cut(slug, 80)
	for n, try := 2, slug; ; n, try = n+1, fmt.Sprintf("%s-%d", slug, n) {
		var taken int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM article WHERE slug = ? AND id <> ?`, try, ch.ID).Scan(&taken); err != nil {
			return err
		}
		if taken == 0 {
			ch.Values["slug"] = try
			return nil
		}
	}
}

// edited says of each published article of a page whether its draft differs from what readers
// see (is_edited), by its words: its title and body against its published version's. Never by
// when each was written: two moments can be one second.
func (e *Engine) edited(ctx context.Context, page *base.Page) error {
	at := map[int64]map[string]any{}
	var ids []string
	for _, r := range page.Records {
		at[r["id"].(int64)] = r
		ids = append(ids, fmt.Sprint(r["id"]))
	}
	if len(ids) == 0 {
		return nil
	}
	return base.Each(ctx, e.DB(), `SELECT a.id, a.title, coalesce(a.body, ''), av.title, av.body FROM article a JOIN article_version av ON av.id = a.published_version_id
		WHERE a.id IN (`+strings.Join(ids, ",")+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var title, body, seenTitle, seenBody string
		err := rows.Scan(&id, &title, &body, &seenTitle, &seenBody)
		at[id]["is_edited"] = title != seenTitle || !sameDraft(body, seenBody)
		return err
	})
}

// Publish makes an article's draft what readers see: a new numbered version of its title and
// body, for someone who may change the article.
func (e *Engine) Publish(ctx context.Context, v *base.Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		_, row, err := w.Mine("article", id)
		if err != nil {
			return err
		}
		if base.Str(row["body"]) == "" || rich.Stored(base.Str(row["body"])).Empty() {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "Write the article before publishing it."}}}
		}
		var version int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO article_version (article_id, number, title, body, created_at, created_by)
			VALUES (?1, (SELECT coalesce(max(number), 0) + 1 FROM article_version WHERE article_id = ?1), ?, ?, ?, ?) RETURNING id`,
			id, base.Str(row["title"]), row["body"], w.Now, w.Me()).Scan(&version); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE article SET published_version_id = ?, published_at = ? WHERE id = ?`, version, w.Now, id); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "article", ID: id})
		return w.Exec(`UPDATE record SET updated_at = ?, updated_by = ? WHERE id = ?`, w.Now, w.Me(), id)
	})
}

// Unpublish takes an article out of readers' sight; its versions are kept.
func (e *Engine) Unpublish(ctx context.Context, v *base.Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine("article", id); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "article", ID: id})
		return w.Exec(`UPDATE article SET published_version_id = NULL, published_at = NULL WHERE id = ?`, id)
	})
}

// Version is one published version of an article.
type Version struct {
	ID        int64  `json:"id"`
	Number    int64  `json:"number"`
	Title     string `json:"title"`
	Body      any    `json:"body"`
	At        string `json:"created_at"`
	By        any    `json:"created_by"`
	ByName    any    `json:"created_by.name"`
	Published bool   `json:"is_published"`
}

// ArticleVersions are an article's versions, newest first, for someone who may read it: its
// title and words blank where those fields are hidden from them.
func (e *Engine) ArticleVersions(ctx context.Context, v *base.Viewer, id int64) ([]Version, error) {
	if _, err := e.Get(ctx, v, "article", id, []string{"id"}); err != nil {
		return nil, err
	}
	seen := e.articleSeen(v)
	out := []Version{}
	err := base.Each(ctx, e.DB(), `SELECT av.id, av.number, av.title, av.body, av.created_at, av.created_by, u.name, a.published_version_id IS av.id FROM article_version av
		JOIN article a ON a.id = av.article_id LEFT JOIN _user u ON u.id = av.created_by WHERE av.article_id = ? ORDER BY av.number DESC LIMIT 100`, []any{id}, func(rows *sql.Rows) error {
		var x Version
		var body string
		err := rows.Scan(&x.ID, &x.Number, &x.Title, &body, &x.At, &x.By, &x.ByName, &x.Published)
		x.Title, x.Body = seen("title", x.Title), seen("body", body)
		out = append(out, x)
		return err
	})
	for i := range out {
		if err == nil && out[i].Body != "" {
			out[i].Body, err = e.RichFor(ctx, v, out[i].Body.(string))
		}
	}
	return out, err
}

// articleSeen blanks what a version says in a field of the article hidden from the viewer.
func (e *Engine) articleSeen(v *base.Viewer) func(field, said string) string {
	o := e.Catalog().ByName["article"]
	return func(field, said string) string {
		if e.Access.Field(v, o.Field(field)) == "hidden" {
			return ""
		}
		return said
	}
}

// SearchArticles are the published articles the viewer may read whose words are found, best
// first, to insert into a reply.
func (e *Engine) SearchArticles(ctx context.Context, v *base.Viewer, words string, limit int) (*base.Page, error) {
	return e.List(ctx, v, base.Query{Object: "article", Words: words, Fields: []string{"title", "slug", "category", "visibility", "published_at"},
		Filters: []base.Filter{{Field: "published_at", Op: "not_blank", Value: nil}}, Limit: limit})
}

// Inserted is an article's published words, as a reply takes them: plain text, and its
// address in the help center where it is public.
type Inserted struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url,omitempty"` // a path at the help center: the CRM's address is put before it when it is shown or sent
}

// InsertArticle is a published article the viewer may read, ready to put in a reply: what of
// it is hidden from them is left out.
func (e *Engine) InsertArticle(ctx context.Context, v *base.Viewer, id int64) (*Inserted, error) {
	if _, err := e.Get(ctx, v, "article", id, []string{"id"}); err != nil {
		return nil, err
	}
	var out Inserted
	var body, slug, visibility string
	err := e.DB().QueryRowContext(ctx, `SELECT av.title, av.body, a.slug, a.visibility FROM article a JOIN article_version av ON av.id = a.published_version_id WHERE a.id = ?`, id).Scan(
		&out.Title, &body, &slug, &visibility)
	if err == sql.ErrNoRows {
		return nil, refuse(409, "This article isn't published yet.")
	} else if err != nil {
		return nil, err
	}
	seen := e.articleSeen(v)
	out.Title, out.Text = seen("title", out.Title), seen("body", plain(body))
	if visibility == "public" && seen("slug", slug) != "" {
		out.URL = "/help/articles/" + slug
	}
	return &out, nil
}

// asPage is an article's draft as its readers get it. A stranger is given no file, so one is only its name.
func asPage(body string) string {
	if body == "" {
		return ""
	}
	return rich.Stored(body).HTML(rich.View{
		Name: func(a rich.Attrs) string { return a.Name }, Day: func(day string) string { return day }, File: func(int64) (string, bool) { return "", false },
	})
}

func sameDraft(a, b string) bool {
	return reflect.DeepEqual(rich.Stored(a), rich.Stored(b))
}

// plain is an article's words: a line for each block.
func plain(body string) string {
	text := rich.Stored(body).Plain(func(a rich.Attrs) string { return a.Name })
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n\n")
}

// The help center, for anyone ---------------------------------------------------------

// HelpArticle is a published, public article as a stranger reads it.
type HelpArticle struct {
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Category  string `json:"category"`
	Body      string `json:"body"` // sanitized rich text
	Snippet   string `json:"snippet"`
	Published string `json:"published_at"`
	words     string // its title and words, in lower case: what search reads
}

// Help is the help center: the company's name, and its categories in the order of the
// category picklist, each with its articles.
type Help struct {
	Company    string         `json:"company"`
	Categories []HelpCategory `json:"categories"`
}

type HelpCategory struct {
	Name     string        `json:"name"` // "" for articles in none
	Articles []HelpArticle `json:"articles"`
}

// published are the articles a stranger may read: public, published, not in the bin. A
// version's body is read from the file only the first time it is asked for.
func (e *Engine) published(ctx context.Context, where string, args ...any) ([]HelpArticle, error) {
	var out []HelpArticle
	var versions, unread []int64
	err := base.Each(ctx, e.DB(), `SELECT av.id, av.title, a.slug, coalesce(a.category, ''), a.published_at FROM article a JOIN record r ON r.id = a.id
		JOIN article_version av ON av.id = a.published_version_id
		WHERE a.visibility = 'public' AND r.deleted_at IS NULL`+where+` ORDER BY av.title COLLATE NOCASE LIMIT 2000`, args, func(rows *sql.Rows) error {
		var x HelpArticle
		var version int64
		if err := rows.Scan(&version, &x.Title, &x.Slug, &x.Category, &x.Published); err != nil {
			return err
		}
		if _, ok := e.read.Load(version); !ok {
			unread = append(unread, version)
		}
		out, versions = append(out, x), append(versions, version)
		return nil
	})
	if err == nil && len(unread) > 0 {
		err = base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT id, title, body FROM article_version WHERE id IN (%s)`, base.Ints(unread)), nil, func(rows *sql.Rows) error {
			var version int64
			var title, body string
			if err := rows.Scan(&version, &title, &body); err != nil {
				return err
			}
			words := plain(body)
			e.read.Store(version, [3]string{asPage(body), strings.ToLower(title + " " + words), wholeWords(words, 160)})
			return nil
		})
	}
	for i, version := range versions {
		read, _ := e.read.Load(version)
		out[i].Body, out[i].words, out[i].Snippet = read.([3]string)[0], read.([3]string)[1], read.([3]string)[2]
	}
	return out, err
}

func (e *Engine) companyName(ctx context.Context) (string, error) {
	var name string
	err := e.DB().QueryRowContext(ctx, `SELECT name FROM company`).Scan(&name)
	return name, err
}

// HelpCenter is the help center's front page: every category with its articles.
func (e *Engine) HelpCenter(ctx context.Context) (*Help, error) {
	all, err := e.published(ctx, "")
	if err != nil {
		return nil, err
	}
	h := &Help{Categories: []HelpCategory{}}
	if h.Company, err = e.companyName(ctx); err != nil {
		return nil, err
	}
	order := []string{}
	for _, value := range e.Catalog().ByName["article"].Field("category").Values {
		if value.Active {
			order = append(order, value.Value)
		}
	}
	by := map[string][]HelpArticle{}
	for _, a := range all {
		if !slices.Contains(order, a.Category) {
			a.Category = ""
		}
		by[a.Category] = append(by[a.Category], a)
	}
	for _, name := range append(order, "") {
		if len(by[name]) > 0 {
			h.Categories = append(h.Categories, HelpCategory{name, by[name]})
		}
	}
	return h, nil
}

// HelpSearch is the published, public articles with every word, those with the words in
// their title first.
func (e *Engine) HelpSearch(ctx context.Context, words string, limit int) ([]HelpArticle, error) {
	terms := strings.Fields(strings.ToLower(words))
	if len(terms) == 0 {
		return []HelpArticle{}, nil
	}
	all, err := e.published(ctx, "")
	if err != nil {
		return nil, err
	}
	var titled, rest []HelpArticle
	for _, a := range all {
		title, text := strings.ToLower(a.Title), a.words
		inTitle, found := true, true
		for _, t := range terms {
			inTitle, found = inTitle && strings.Contains(title, t), found && strings.Contains(text, t)
		}
		switch {
		case inTitle:
			titled = append(titled, a)
		case found:
			rest = append(rest, a)
		}
	}
	out := append(titled, rest...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return append([]HelpArticle{}, out...), nil
}

// HelpArticleBySlug is one published, public article, and others of its category.
func (e *Engine) HelpArticleBySlug(ctx context.Context, slug string) (*HelpArticle, []HelpArticle, error) {
	found, err := e.published(ctx, " AND a.slug = ?", slug)
	if err != nil || len(found) == 0 {
		return nil, nil, base.CmpErr(err, refuse(404, "There's no such article."))
	}
	a := found[0]
	var near []HelpArticle
	if a.Category != "" {
		same, err := e.published(ctx, " AND a.category = ? AND a.slug <> ?", a.Category, slug)
		if err != nil {
			return nil, nil, err
		}
		near = same[:min(len(same), 5)]
	}
	return &a, near, nil
}

// Helpful counts a reader's answer to "Was this helpful?" on a published, public article.
func (e *Engine) Helpful(ctx context.Context, slug string, yes bool) error {
	column := map[bool]string{true: "helpful", false: "unhelpful"}[yes]
	return e.write(ctx, nil, func(w *work) error {
		var id int64
		err := w.Tx.QueryRowContext(w.Ctx, `UPDATE article SET `+column+` = `+column+` + 1 WHERE slug = ? AND visibility = 'public' AND published_version_id IS NOT NULL
			AND id IN (SELECT id FROM record WHERE deleted_at IS NULL) RETURNING id`, slug).Scan(&id)
		if err == sql.ErrNoRows {
			return refuse(404, "There's no such article.")
		}
		return err
	})
}
