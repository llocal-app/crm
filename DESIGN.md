# Design

This app's look is a small design system. Read this page before you make or change a screen,
and build every screen out of what it names, so the app looks finished and every screen
looks like the others. You make no design decisions: this page has made them. Where a table
says "first match", go down it and take the first row that fits.

The system has three parts:

- `web/src/styles/tokens.css`: every colour, size, space, corner, shadow and speed, as
  variables. Each colour comes from one `--accent` (set in `web/src/styles.css`).
- `web/src/styles/blocks.css`: the building blocks, as classes (`.page-head`, `.list`,
  `.btn`...). Plain elements (headings, inputs, selects, checkboxes) are already styled.
- `web/src/app/ui/`: the blocks that need code, as components and pipes. Import them from
  `./ui`. `ui/gallery.ts` shows every block with made-up records.

Every snippet below is real code the build compiles, from the sample (`items.ts`, its page
`item.ts` and the dialog both use, `item-dialog.ts`, which an app replaces) and from
`ui/gallery.ts`. Copy them, change the words and the names, and keep the classes.

## The rules

1. **One colour.** The app's colour is `--accent` in `styles.css`; nothing else sets a
   colour. Any rule an app adds uses the variables, never a colour, size, font, shadow or
   corner of its own.
2. **One filled button a view.** `.btn.primary` is the page head's action, or, while a list
   is empty, the empty state's; in a dialog or a page form, the last button of its footer.
3. **The main button is last and on the right.** In a footer: Delete first, on the left;
   Cancel; then the main button. On a phone a dialog's Cancel is its close button.
4. **Every screen starts with a page head**: an `h1`, the screen's title; a lede (a list's
   says what is in it and its order, a record's who added it and when, a form page has none);
   at most one primary action.
5. **Everything that loads has four states**: loading (`ui-skeleton`), failed
   (`ui-problem`), empty (`ui-empty`), and the records.
6. **Phones first.** Every screen works at 390px and 1280px wide, with nothing only on hover
   and everything a person taps 44px or more.
7. **Few words.** Sentence case, short labels, buttons that say what they do, errors that
   say what to do next. Days, times, numbers and money only through the pipes.
8. **Accessible.** Every control has a label; icons sit beside words; headings go in order;
   a button is a `<button>`, a link to a screen an `<a routerLink>`.

## The app's name and its screens

- **The name** is the one the description gives. With none, two or three words for what it
  is for: "Cafe stock", "Dog grooming", "Family expenses". Never the same as a screen's.
  It is `appName` in `app.ts` and `<title>` in `index.html`; the browser's tab shows
  "Screen · Name" by itself.
- **The screens**: one for each kind of record people look through, in the order the
  description names them; first the one people use most often (for an app built on days, the
  agenda). Then, only when the description asks for them, a Dashboard and a Settings screen,
  last.
- **The navigation** lists them (`nav` in `app.ts`): with one screen there is none; five at
  most. A label is the screen's `h1`, one or two words, never the app's name. A record's own
  page (`<kinds>/:id`) is never in it. A screen for one role only has that llocal group in its
  entry (`group: 'managers'`), and the others don't see it there.
- **Roles change words, not layouts.** A lede or an empty state that differs by role is one
  `@if (api.inGroup('managers'))` with a sentence for each; a control a role can't use is not
  shown, and a screen it can only read says so in a `.notice`.

```ts
{ path: '', title: 'Items', loadComponent: () => import('./items').then(m => m.Items) },
{ path: 'items/:id', title: 'Item', loadComponent: () => import('./item').then(m => m.ItemPage) },
```

```ts
protected readonly nav: NavLink[] = [{ path: '/', label: 'Items', icon: 'list' }];
```

The navigation's icon, first match (the first screen's is also the app's mark):

| The screen shows | Icon |
|---|---|
| days, bookings, shifts, a schedule | `calendar` |
| people, clients, staff, members | `users` |
| stock, products, packages | `package` |
| money, sales, expenses, a dashboard | `chart` |
| categories, prices, tags | `tag` |
| places, sites, rooms | `pin` |
| documents, notes | `file` |
| messages | `mail` |
| settings | `settings` |
| anything else | `list` |

## What to use when

First match.

| To show or do | Use |
|---|---|
| Records on days (bookings, shifts, visits) | an agenda: `ui-period` and a `.section` for each day |
| Records compared column by column: 4 or more facts each that are numbers, amounts, days or statuses | a table: `.table`, six columns at most, cards on a phone |
| A dozen or fewer things people pick from, each a name and a fact or two | cards: `.cards` of `a.card` |
| Any other many records | a list: `.list` of `.row` |
| One record with a long text (written in paragraphs) or records of its own | its own page (`<kinds>/:id`) |
| One record with neither | no page: its row opens its dialog |
| Texts people write (comments, reviews) | a `.list` of rows with a `.row-text` |
| A photo of each record, or files people add to one | "Photos and files" below |
| A one-of-a-kind record (the next meeting) | on the first screen, in stat tiles or `.facts`; Edit in the page head's `.actions` opens its dialog |
| Two to four numbers that sum up a screen | stat tiles: `.stats`, between the page head and the toolbar |
| The parts of one record | `.section`s one under another; with four parts or more, `.tabs` |
| Narrowing a list by words | `ui-search` in a `.toolbar` |
| Narrowing a list to one of 2 to 4 groups | `ui-segmented` in the `.toolbar` |
| Narrowing a list to one of 5 or more groups | a `<select aria-label="..">` in the `.toolbar` |
| Moving through days, weeks or months | `ui-period` in the `.toolbar` |
| Adding or editing a record of 6 fields or fewer | a form in a `ui-dialog` |
| Adding or editing a record of more than 6 fields | a form on a page of its own, in `.form-section`s |
| A quick change from a row: a tick, a count, a status | the row's `.check`, `ui-stepper`, or one `.btn.small` |
| Deleting one record | Delete in its dialog's footer, and an Undo toast; no question first |
| Something that can't be undone (deleting many, clearing all) | a confirm dialog whose button is `.btn.danger` |
| Something to know that isn't an error | `.notice` (`.notice.warn` for a caution) |
| A long list | 50 at a time, and "Show more" |
| Settings set once for the whole app (opening hours, a tax rate) | a Settings screen: a page form over a one-of-a-kind record |
| A Dashboard, only when the description says dashboard, summary or report | stat tiles and lists of the top 5, no charts |

A list's order is its read's `ORDER BY`; a sort control only when the description asks (a
`<select aria-label="Sort">` in the toolbar). A field is something a person fills in.

Which control for which value (AGENTS.md says how each is stored):

| The value | The control |
|---|---|
| A short text | `<input>`, `type="email"`, `"tel"` or `"url"` when it is one |
| A long text | `<textarea rows="3">` (it grows as people type) |
| Money | `<input type="number" step="0.01">`, with help "In dollars." |
| A count people change by one or two | `ui-stepper` |
| Any other number (a page, a mileage) | `<input type="number" step="1">`; a measure `step="any"`, the unit in the help |
| A day; a time of day | `<input type="date">`; `<input type="time">` |
| One of a fixed few, or another record | `<select>` with a first `<option value="" disabled>Pick a ..</option>` |
| A rating out of five | `<select>`: "No rating", then "1 of 5" to "5 of 5"; shown as "4 of 5" |
| Several of a fixed few | `ui-choices` |
| Yes or no | a checkbox in a `label.checkbox` |
| A photo; one file, a photo or a document (a receipt) | `ui-upload`; `ui-upload kind="file"` |

## The patterns

### A screen and its list

The page head, then the four states. The page head's button shows once there are records;
until then the empty state carries it:

```html
<header class="page-head">
  <div>
    <h1>Items</h1>
    <p class="lede">What the team needs to do, soonest first.</p>
  </div>
  @if (api.itemList().length) {
    <button type="button" class="btn primary" (click)="adding.set(true)"><ui-icon name="plus" />Add item</button>
  }
</header>
```

```html
@if (api.items.hasValue()) {
  @if (!api.itemList().length) {
    <ui-empty icon="inbox" heading="No items yet">
      <p>Add what the team needs to do. Everyone who opens the app sees it.</p>
      <button type="button" class="btn primary" (click)="adding.set(true)"><ui-icon name="plus" />Add the first item</button>
    </ui-empty>
  } @else {
    <div class="toolbar">
      <ui-search label="Search items" [(value)]="query" />
      <ui-segmented label="Show" [options]="shows" [(value)]="show" />
    </div>
    @if (shown().length) {
      <ul class="list">
        @for (item of shown().slice(0, limit()); track item.id) {
          <li class="row" [class.done]="item.done" animate.enter="enter" animate.leave="leave">
            <button type="button" class="check" role="checkbox" [attr.aria-checked]="item.done" [attr.aria-label]="'Done: ' + item.title" (click)="toggle(item)">
              <ui-icon name="check" />
            </button>
            <a class="row-main" [routerLink]="['/items', item.id]">
              <span class="row-title">{{ item.title }}</span>
              <span class="row-meta">
                @if (item.due) {
                  <span>Due {{ item.due | day: 'mid' }}</span>
                }
                <span>{{ item.by }}</span>
              </span>
            </a>
            <span class="row-end">
              @if (late(item)) {
                <span class="badge bad">Late</span>
              }
              <ui-icon name="chevron-right" />
            </span>
          </li>
        }
      </ul>
      @if (shown().length > limit()) {
        <div class="more">
          <button type="button" class="btn" (click)="limit.set(limit() + 50)">Show more</button>
          <p class="meta">Showing {{ limit() }} of {{ shown().length }}</p>
        </div>
      }
    } @else {
      <ui-empty class="compact" icon="search" heading="No items match">
        <p>Try other words, or show every item.</p>
        <button type="button" class="btn" (click)="query.set(''); show.set('all')">Show all items</button>
      </ui-empty>
    }
  }
} @else if (api.items.error()) {
  <ui-problem heading="The items didn’t load" (retry)="api.items.reload()" />
} @else {
  <ui-skeleton />
}
```

The search and the filter narrow the list in the browser. `query`, `show`, `limit` (50) and
`adding` are signals; `shows` is `[{ value: 'open', label: 'Open' }, ..] as const`:

```ts
protected readonly shown = computed(() => {
  const q = this.query().trim().toLowerCase();
  return this.api.itemList().filter(
    i => (this.show() === 'all' || i.done === (this.show() === 'done')) && (i.title.toLowerCase().includes(q) || i.note.toLowerCase().includes(q)),
  );
});
```

A list without search or filter leaves out the toolbar and uses `api.itemList()` for
`shown()`. A row is `.row`: at most one lead (a `.check`, a `ui-avatar` in a list of people,
a `ui-thumb` in a list of things with photos, or a `.row-time`), its `.row-main` (an `<a routerLink>` to the record's page, a `<button>`
that opens its dialog, or a `<div>` when it does neither) holding `.row-title` and a
`.row-meta` of two or three short facts, then `.row-end`: a badge, a value, one action, and
`<ui-icon name="chevron-right" />` when the row goes to a page. A person in a row is their
name in the meta. On a phone nothing is cut short: the facts wrap, and an action goes under
the row with its badge. The page also ends with room for the floating Add button, so the last
row clears it once scrolled to.

A row whose record has no page opens its dialog: the screen keeps `editing =
signal<Client | undefined>(undefined)` beside `open`, the row's `<button class="row-main">`
does `editing.set(client); open.set(true)`, Add does `editing.set(undefined); open.set(true)`,
and the dialog is `<app-client-dialog [client]="editing()" [(open)]="open" />`.

### The reads and writes in api.ts

Each kind of record has these members. The list leaves out what was deleted a moment ago, so
every screen hides it until its Undo toast goes:

```ts
readonly items = httpResource<Item[]>(() => (this.browser ? '/api/items' : undefined));
/** The items once loaded, less those deleted a moment ago. value() is read only after hasValue(): it throws while the read has failed. */
readonly itemList = computed(() => (this.items.hasValue() ? this.items.value().filter(i => !this.deleting().includes(`items/${i.id}`)) : []));
```

```ts
async addItem(draft: ItemDraft) {
  const item = await firstValueFrom(this.http.post<Item>('/api/items', draft));
  this.items.reload();
  return item;
}

/** The change shows at once; the reload after it confirms it, or puts it back if it failed. */
async updateItem(id: number, change: Partial<ItemDraft & Pick<Item, 'done'>>) {
  this.items.update(items => items?.map(i => (i.id === id ? { ...i, ...change } : i)));
  try {
    return await firstValueFrom(this.http.patch<Item>(`/api/items/${id}`, change));
  } finally {
    this.items.reload();
  }
}

/** Deletes an item once its Undo toast goes; until then every screen leaves it out. */
removeItem(item: Item) {
  this.deleteLater(`items/${item.id}`, item.title, async () => {
    // keepalive: a delete held back by its toast is sent as the page closes, and must arrive.
    await firstValueFrom(this.http.delete(`/api/items/${item.id}`, { keepalive: true }));
    this.items.reload();
  });
}
```

A child's list for its parent's page filters the child's list in a `computed`:
`this.api.dogList().filter(d => d.client_id === this.client()?.id)`.

### Rows with an action

One action a row, beside its badge: a `.btn.small`, or a `ui-stepper` for a count. Each
press is a write, like the tick; any other action is in the record's dialog or page:

```html
<span class="row-end">
  @if (booking.status === 'Booked') {
    <button type="button" class="btn small" (click)="noShow(booking)">No-show</button>
  } @else {
    <span class="badge" [class.good]="booking.status === 'Done'" [class.bad]="booking.status === 'No-show'">{{ booking.status }}</span>
  }
</span>
```

```html
<span class="row-end">
  @if (product.count <= product.reorder) {
    <span class="badge bad">Low</span>
  }
  <ui-stepper [label]="product.name" [value]="product.count" (valueChange)="setCount(product.id, $event)" />
</span>
```

A change with its sign (a history of counts) is `.delta`, `good` when it adds and `bad` when
it takes away:

```html
<span class="row-end"><span class="delta" [class.good]="change.change > 0" [class.bad]="change.change < 0">{{ change.change | signed }}</span></span>
```

A text a person wrote (a comment, a review) is whole in its row, under their name:

```html
<li class="row">
  <ui-avatar [name]="comment.by" />
  <div class="row-main">
    <span class="row-title">{{ comment.by }}</span>
    <p class="row-text">{{ comment.text }}</p>
    <span class="row-meta"><span>{{ comment.rating }} of 5</span><span>{{ comment.at | ago }}</span></span>
  </div>
</li>
```

### A table, cards on a phone

The record's name first, a link to its page (or a `button.cell-link` that opens its dialog);
numbers `.num`; one action at most, in a last `.actions` column. Each cell's `data-label` is
its heading, which labels it on a phone:

```html
<div class="table-wrap">
  <table class="table">
    <thead>
      <tr><th>Customer</th><th class="hide-phone">Order</th><th>Status</th><th>Due</th><th class="num">Total</th><th class="actions"><span class="sr-only">Actions</span></th></tr>
    </thead>
    <tbody>
      @for (order of orders; track order.id) {
        <tr>
          <td data-label="Customer"><a class="cell-link" [routerLink]="['/orders', order.id]">{{ order.customer }}</a></td>
          <td data-label="Order" class="hide-phone">#{{ order.id }}</td>
          <td data-label="Status"><span class="badge" [class]="tone[order.status]">{{ order.status }}</span></td>
          <td data-label="Due">{{ order.due | day }}</td>
          <td data-label="Total" class="num">{{ order.total | money }}</td>
          <td class="actions"><button type="button" class="btn small" (click)="toasts.show('Reminder sent')">Remind</button></td>
        </tr>
      }
    </tbody>
  </table>
</div>
```

It has the four states of a list. On a phone each row is a card of every column: give the
columns a phone can do without `class="hide-phone"` on `th` and `td`, to keep it to four lines.

### Statuses

A status is one of a fixed few, stored as its words (AGENTS.md), one or two words in sentence
case: "Booked", "Paid", "No-show". It shows as a badge whose tone says what it means, mapped
once, in the component that shows it:

```ts
protected readonly tone: Record<Status, string> = { Draft: '', Sent: 'info', Paid: 'good', Late: 'bad' };
```

| Tone | For states like | For levels (urgency, priority) like |
|---|---|---|
| plain | draft, cancelled, archived, closed | low, normal |
| `info` | booked, sent, ordered, in progress | |
| `good` | done, paid, delivered, in stock | |
| `warn` | due soon, low, waiting, on hold | high |
| `bad` | late, failed, declined, no-show, out of stock | urgent, emergency |

A badge is `<span class="badge good">Paid</span>` (`badge` alone is plain). A record with a
state and a level (a request's status and its urgency) shows both, the level first; a plain
level shows none. A status worked out from other values (late: due before today and not
done) is a function in the component, as `late()` in `items.ts`. Only rows that stand out
get a badge.

### Stat tiles

Two or four, worked out in a `computed` from the records the screen has. A value is a number,
an amount (whole: `money: 'USD' : 0`), a day (`day`) or one short word; anything longer (a
place, names) goes in the note, which otherwise says what the value is compared with, `good`
or `bad` when it is better or worse:

```html
<div class="stats">
  <div class="stat"><span class="stat-label">Open orders</span><span class="stat-value">{{ 12 | num }}</span><span class="stat-note">3 due this week</span></div>
  <div class="stat"><span class="stat-label">Paid this month</span><span class="stat-value">{{ 18420 | money: 'USD' : 0 }}</span><span class="stat-note good">Up 12% on last month</span></div>
  <div class="stat"><span class="stat-label">Late</span><span class="stat-value">{{ 2 | num }}</span><span class="stat-note bad">{{ 342.75 | money }} unpaid</span></div>
  <div class="stat"><span class="stat-label">Best customer</span><span class="stat-value">Hillside</span></div>
</div>
```

### An agenda

Records on days: the toolbar steps through the period (`unit` is `day`, `week` or
`month`), and each day that has records is a `.section` of its own, its rows by time:

```ts
protected readonly week = signal(weekStart(today()));
protected readonly days = computed(() => {
  const end = addDays(this.week(), 7);
  const shown = this.bookings()
    .filter(b => b.day >= this.week() && b.day < end)
    .sort((a, b) => (a.day + a.time).localeCompare(b.day + b.time));
  return [...new Set(shown.map(b => b.day))].map(day => ({ day, bookings: shown.filter(b => b.day === day) }));
});
```

```html
<div class="toolbar">
  <ui-period unit="week" [(value)]="week" />
</div>
@for (group of days(); track group.day) {
  <section class="section">
    <div class="section-head">
      <h2>{{ group.day | day }}</h2>
      <span class="meta">{{ group.bookings.length | count: 'booking' }}</span>
    </div>
    <ul class="list">
      @for (booking of group.bookings; track booking.id) {
        <li class="row">
          <span class="row-time">{{ booking.time | clock }}</span>
          <button type="button" class="row-main">
            <span class="row-title">{{ booking.dog }}</span>
            <span class="row-meta"><span>{{ booking.service }}, {{ booking.minutes | duration }}</span><span>{{ booking.client }}</span></span>
          </button>
```

With no record in the period, `@empty` gives a `ui-empty class="compact"`; the toolbar stays.
A month is `unit="month"` and `monthStart(today())`; a day, `unit="day"` and `today()`.

### A record's own page

Its route is `<kinds>/:id`; the router hands it the `:id`. Its primary action is the next
step the person's role may take ("Mark done", "Assign"); with none (a role that only reads,
or after the last step) the page head has no primary. Edit is a `.btn` in the page head's
`.actions`, shown to whoever may edit, and opens the same dialog as the list; Delete is in
that dialog's footer. Below the facts, each part of the record (its note, its payments, its
history) is a `.section`; a part with nothing in it is `<p class="meta">No .. yet.</p>`. A
child is added from its section's head (a `.btn.quiet`, "Add a payment"), with the parent
already set in its dialog.

```ts
/** The :id in items/:id, which the router hands the page. */
readonly id = input.required<string>();
protected readonly api = inject(Api);
protected readonly router = inject(Router);
private readonly toasts = inject(Toasts);
protected readonly item = computed(() => this.api.itemList().find(i => i.id === Number(this.id())));
protected readonly files = computed(() => this.api.itemFileList().filter(f => f.item_id === this.item()?.id));
protected readonly editing = signal(false);
protected readonly addFile = (file: File) => this.api.addItemFile(this.item()!, file);
```

```html
<a class="back" routerLink="/"><ui-icon name="chevron-left" />Items</a>
@if (item(); as item) {
  <header class="page-head">
    <div>
      <h1>{{ item.title }}</h1>
      <p class="lede">Added by {{ item.by }}, {{ item.created_at | ago }}</p>
    </div>
    <div class="actions">
      <button type="button" class="btn" (click)="editing.set(true)"><ui-icon name="edit" />Edit</button>
    </div>
    <button type="button" class="btn primary" (click)="toggle(item)"><ui-icon name="check" />{{ item.done ? 'Mark not done' : 'Mark done' }}</button>
  </header>
  @if (api.itemPhoto(item); as photo) {
    <a class="photo" [href]="photo" target="_blank"><img [src]="photo" [alt]="'Photo of ' + item.title" /></a>
  }
  @let status = statusOf(item);
  <dl class="facts">
    <div><dt>Status</dt><dd><span class="badge" [class]="status.tone">{{ status.label }}</span></dd></div>
    <div><dt>Due</dt><dd>{{ item.due ? (item.due | day) : 'No due date' }}</dd></div>
  </dl>
  <section class="section">
    <div class="section-head"><h2>Note</h2></div>
    @if (item.note) {
      <p class="prose">{{ item.note }}</p>
    } @else {
      <p class="meta">No note yet.</p>
    }
  </section>
  <section class="section">
    <div class="section-head">
      <h2>Files</h2>
      <ui-file-button label="Add a file" [send]="addFile" />
    </div>
    @if (files().length) {
      <ul class="list">
        @for (file of files(); track file.id) {
          <li class="row" animate.enter="enter" animate.leave="leave">
            <ui-thumb [src]="api.itemFileAddress(file)" [name]="file.name" />
            <a class="row-main" [href]="api.itemFileAddress(file)" [attr.download]="file.name">
              <span class="row-title">{{ file.name }}</span>
              <span class="row-meta"><span>{{ file.size | bytes }}</span><span>{{ file.by }}, {{ file.created_at | ago }}</span></span>
            </a>
            <span class="row-end">
              <button type="button" class="btn quiet icon" [attr.aria-label]="'Delete ' + file.name" (click)="api.removeItemFile(file)"><ui-icon name="trash" /></button>
            </span>
          </li>
        }
      </ul>
    } @else {
      <p class="meta">No files yet.</p>
    }
  </section>
  <app-item-dialog [item]="item" [(open)]="editing" (removed)="router.navigate(['/'])" />
} @else if (api.items.hasValue()) {
  <ui-empty icon="search" heading="There’s no such item">
    <p>Someone may have deleted it.</p>
    <a class="btn" routerLink="/">Back to the items</a>
  </ui-empty>
} @else if (api.items.error()) {
  <ui-problem heading="The item didn’t load" (retry)="api.items.reload()" />
} @else {
  <ui-skeleton [rows]="3" />
}
```

A phone number or an email in the facts is a link: `<a href="tel:+15555550147">`, `mailto:`.
The photo and the Files section are there because items have them ("Photos and files"); a
record without them leaves them out.

### Adding and editing: one dialog, for the list and the page

The form is Angular's Signal Forms: a signal holds what the person types, `form()` adds the
rules, and `saving()` (from `./ui`) sends it, shows the server's sentence if it fails, and
takes the person to the first field to fix. Opening the dialog starts its form afresh. The
list opens it with `<app-item-dialog [(open)]="adding" />`; the page with the item, as above.

```ts
readonly item = input<Item>();
readonly open = model(false);
/** After Delete, for a page that showed the item to go back to the list. */
readonly removed = output();
private readonly api = inject(Api);
private readonly toasts = inject(Toasts);

private readonly draft = signal<ItemDraft & { photo: FileValue }>({ title: '', due: '', note: '', photo: null });
protected readonly form = form(
  this.draft,
  item => {
    required(item.title, { message: 'Give the item a title.' });
    maxLength(item.title, 200);
    maxLength(item.note, 2000);
  },
  {
    submission: saving(async () => {
      const { photo, ...fields } = this.draft();
      const editing = this.item();
      const item = editing ? await this.api.updateItem(editing.id, fields) : await this.api.addItem(fields);
      this.open.set(false);
      // The item is saved; a photo that fails says so without undoing it.
      await this.api.setItemPhoto(item, photo).catch(e => this.toasts.show(`Saved ${quote(item.title)}, but not its photo. ${said(e)}`));
    }),
  },
);

constructor() {
  // Opening starts the form afresh: from the item it edits, or empty.
  effect(() => {
    if (!this.open()) return;
    untracked(() => {
      const item = this.item();
      this.form().reset(item ? { title: item.title, due: item.due, note: item.note, photo: this.api.itemPhoto(item) || null } : { title: '', due: '', note: '', photo: null });
    });
  });
}

protected remove(item: Item) {
  this.open.set(false);
  this.api.removeItem(item);
  this.removed.emit();
}
```

```html
<ui-dialog [heading]="item() ? 'Edit item' : 'New item'" [open]="open()" (closed)="open.set(false)">
  <form class="dialog-form" [formRoot]="form">
    <div class="dialog-body">
      <ui-field label="Title"><input [formField]="form.title" autocomplete="off" autofocus /></ui-field>
      <ui-field label="Due" help="The day it needs to be done by."><input type="date" [formField]="form.due" /></ui-field>
      <ui-field label="Note"><textarea [formField]="form.note" rows="3"></textarea></ui-field>
      <ui-field label="Photo"><ui-upload [formField]="form.photo" /></ui-field>
      @for (error of form().errors(); track error) {
        <p class="form-error" role="alert"><ui-icon name="alert" />{{ error.message }}</p>
      }
    </div>
    <footer class="dialog-foot">
      @if (item(); as item) {
        <button type="button" class="btn quiet danger" (click)="remove(item)"><ui-icon name="trash" />Delete</button>
      }
      <button type="button" class="btn quiet" (click)="open.set(false)">Cancel</button>
      <button class="btn primary" [disabled]="form().submitting()">{{ item() ? 'Save' : 'Add item' }}</button>
    </footer>
  </form>
</ui-dialog>
```

The component imports `FormField` and `FormRoot` (from `@angular/forms/signals`), and
`Dialog`, `Field` and, for a photo, `Upload` (from `./ui`). Each control sits in a `ui-field`,
which gives it its label, shows its help, and shows its error once the person leaves it or
tries to save. A text box, text area or photo that isn't required says "optional". A day or a
time shows as the app writes them, or "Pick a day". The first field has `autofocus`.

### Fields and rules

A form on a page of its own is `<form class="form">` in `.form-section`s, ending in
`.form-actions`. Two short fields go side by side in a `.form-row`:

```html
<fieldset class="form-section">
  <legend>Order</legend>
  <ui-field label="Customer">
    <select [formField]="order.customer">
      <option value="" disabled>Pick a customer</option>
      @for (customer of customers; track customer.id) {
        <option [value]="customer.id">{{ customer.name }}</option>
      }
    </select>
  </ui-field>
  <div class="form-row">
    <ui-field label="Day"><input type="date" [formField]="order.day" /></ui-field>
    <ui-field label="Time"><input type="time" [formField]="order.time" /></ui-field>
  </div>
  <div class="form-row">
    <ui-field label="Boxes"><ui-stepper [formField]="order.boxes" /></ui-field>
    <ui-field label="Price" help="In dollars, for each box."><input type="number" step="0.01" [formField]="order.price" /></ui-field>
  </div>
</fieldset>
<fieldset class="form-section">
  <legend>Delivery</legend>
  <ui-field label="Days it can come"><ui-choices [options]="weekdays" [formField]="order.days" /></ui-field>
  <ui-field label="Note"><textarea [formField]="order.note" rows="3"></textarea></ui-field>
  <label class="checkbox"><input type="checkbox" [formField]="order.receipt" />Email a receipt</label>
</fieldset>
```

```html
<div class="form-actions">
  <button type="button" class="btn quiet">Cancel</button>
  <button class="btn primary" [disabled]="order().submitting()">Save order</button>
</div>
```

Its draft and rules. A number a person must fill in starts as `null` (an empty box) and has
`required`; `required` lets 0 through, so "not 0" is a `validate`:

```ts
private readonly draft = signal({ customer: '', day: '', time: '', boxes: 1, price: null as number | null, days: ['Mon'], note: '', receipt: true });
protected readonly order = form(
  this.draft,
  o => {
    required(o.customer, { message: 'Pick the customer.' });
    required(o.day, { message: 'Pick the day it is for.' });
    min(o.boxes, 1);
    required(o.price, { message: 'Give the price of a box.' });
    min(o.price, 0);
    maxLength(o.note, 2000);
  },
  { submission: saving(async () => this.toasts.show('Saved')) },
);
```

```ts
validate(a.change, ({ value }) => (value() === 0 ? { kind: 'zero', message: 'Enter a change other than 0.' } : undefined));
```

The rules: `required`, `min`, `max`, `minLength`, `maxLength`, `email`, `pattern`, and
`validate` for anything else, each with a sentence (`{ message: '..' }`) unless the plain one
fits. A select of other records holds the id as a string; api.ts sends `Number(..)`.

### What happens after a write

| After | The screen |
|---|---|
| Saving in a dialog | the dialog closes; no toast |
| Saving a page form | goes to the record's page, and `toasts.show('Saved')` |
| A tick, a stepper, a row's action | the row changes; no toast |
| Deleting | `api.remove..(record)`: it goes from every screen, and a toast `Deleted “name”` with Undo |
| A write that fails from a row | `toasts.show(said(e))` |
| A file added from a section | it joins the list; no toast (`ui-file-button` shows why one wasn't) |
| A write that fails in a form | the form's error, from `saving()` |

```ts
protected async toggle(item: Item) {
  try {
    await this.api.updateItem(item.id, { done: !item.done });
  } catch (e) {
    this.toasts.show(said(e));
  }
}
```

`said(e)` is the server's own sentence for a 4xx answer (so `api.go` writes sentences a person
can read), and a plain one for anything else.

### Confirming what can't be undone

Only for what Undo can't bring back. The heading asks; the text says what goes; the button
says the action again:

```html
<ui-dialog heading="Clear 3 paid orders?" [open]="confirming()" (closed)="confirming.set(false)">
  <div class="dialog-body">
    <p>They go for everyone, with their payments. This can’t be undone.</p>
  </div>
  <footer class="dialog-foot">
    <button type="button" class="btn quiet" (click)="confirming.set(false)">Cancel</button>
    <button type="button" class="btn danger" (click)="confirming.set(false)">Clear 3 orders</button>
  </footer>
</ui-dialog>
```

### Photos and files

The sample's items have both kinds: a photo, and files people add.

| To keep | Where | The person adds it | It shows |
|---|---|---|---|
| One photo of each record (a dog, a product) | a column, `photo TEXT NOT NULL DEFAULT ''` | `ui-upload` in its dialog | `ui-thumb` leading its rows (unless they lead with a check) and topping its cards; whole under its page head |
| One file of each record, a photo or a document (a receipt) | a column the same way, and `receipt_name` for `f.Original`, the `ServeFile` query's second column | `ui-upload kind="file"` in its dialog | a fact: `ui-thumb`, or a link that downloads it |
| Any number of photos or files of a record | a table as `item_files`, its record's id `ON DELETE CASCADE` | `ui-file-button` in its page's Files section, sent at once | that section's list |

In `api.go` the kit does the risky part. `app.SaveFile(w, r, kit.Photos)` (`kit.Documents`
for any file) reads the file a request sends, knows its kind by its bytes, and stores it under
a name it makes. When it is over the limit (5 MB for a photo, 10 MB for a file), of a kind it
doesn't take, or the app's storage is full, it answers the person itself ("That photo is over
5 MB, the most this app takes. Pick a smaller one.", "That kind of file can’t be added here.
Pick ..", "This app’s storage is full. ..") and gives false. The order is the rule: first the
route looks the record up with the same `WHERE` its write uses (`itemThere`; "their own only"
adds `AND user_id = ?`, a group rule answers 403), so nothing is stored for a record that isn't
there or that the person may not change; then `SaveFile`; then it writes the name (and, in a
row of `item_files`, `f.Original` and `f.Size`) and publishes:

```go
if !itemThere(w, r, app, r.PathValue("id")) {
	return
}
f, ok := app.SaveFile(w, r, kit.Photos)
if !ok {
	return
}
answerItem(w, live, app.DB.QueryRowContext(r.Context(),
	`UPDATE items SET photo = ? WHERE id = ? RETURNING `+itemColumns, f.Name, r.PathValue("id")))
```

`app.ServeFile` sends one, found by a query that reads its record as the record's read does
(with the same `AND user_id = ?`) and checks the name the address ends with. A photo shows
in the page, and the browser keeps it; anything else downloads, named by the query's second
column, and no copy is kept:

```go
app.ServeFile(w, r, `SELECT file, name FROM item_files WHERE id = ? AND file = ?`, r.PathValue("id"), r.PathValue("name"))
```

The routes: `PUT` and `DELETE /api/items/{id}/photo` and `GET /api/items/{id}/photo/{name}`;
`GET /api/item-files`, `POST /api/item-files?item=7&name=quote.pdf` (the body is the file),
`GET /api/item-files/{id}/{name}` and `DELETE /api/item-files/{id}`. No route removes a file:
delete the record or change its column, and the kit removes each file no record names any
more, minutes later. So a delete with Undo works as for any record.

A file only one group may see (a signed form, staff only): its three routes answer 403 to
anyone else, as that group's writes do, and every read gives the others its column as `''`,
so the page shows them neither the file nor that there is one. A download with no name of
its own passes a fixed one as the query's second column (`'Claim form'`); the kit adds the
ending.

`Api` has each one's address (`itemPhoto(item)`, `itemFileAddress(file)`, `''` for none),
`setItemPhoto`, which the dialog calls once the record is saved (it sends a File picked and
deletes a photo removed), and `addItemFile` and `removeItemFile` (Undo, as `removeItem`). A
field's value (`FileValue`) is the address of what the record has, the File picked, or null.
The page draws a photo again before it sends it: at most 1,600 pixels, the right way up,
without where it was taken; one it can't open, or a file over 10 MB, gets its sentence before
anything is sent. `<ui-thumb [src]="api.itemPhoto(item)" />` goes first in a `.row`, before
its `.row-main`, and first in a `.card`; with no photo it is a blank tile.

### Notices

```html
<p class="notice"><ui-icon name="info" />This booking is in the past, so it can’t be moved.</p>
<p class="notice warn"><ui-icon name="alert" />Only managers can change prices.</p>
```

### Cards and tabs

```html
<div class="cards">
  @for (customer of customers; track customer.id) {
    <a class="card" [routerLink]="['/customers', customer.id]">
      <h3>{{ customer.name }}</h3>
      <p>{{ customer.orders | count: 'order' }} this month</p>
      <span class="badge" [class]="tone[customer.status]">{{ customer.status }}</span>
    </a>
  }
</div>
```

Tabs, for a record of four parts or more, each a child route of its page: `<nav
class="tabs" aria-label="Order">` of `<a routerLink=".." routerLinkActive="active"
ariaCurrentWhenActive="page">`.

### Buttons

```html
<button type="button" class="btn primary"><ui-icon name="plus" />New order</button>
<button type="button" class="btn">Export</button>
<button type="button" class="btn quiet">Cancel</button>
<button type="button" class="btn quiet danger"><ui-icon name="trash" />Delete</button>
<button type="button" class="btn danger">Delete 3 orders</button>
<button type="button" class="btn small">Adjust</button>
```

A button that submits its form has no `type`; every other has `type="button"`. An icon goes
only on Add (`plus`), Edit (`edit`), Delete (`trash`), Try again, Undo, Back
(`chevron-left`), a row that opens a page (`chevron-right`) and the navigation. An icon alone
is a `.btn.quiet.icon` with an `aria-label`.

### Days, times, numbers, counts

Always through these pipes, never Angular's `date` or `number` pipes or a format of your own.

| Pipe | Gives |
|---|---|
| `day` | "Today", "Tomorrow", "Thu, Dec 3", "Jan 15, 2027"; after a word, `day: 'mid'`: "Due today" |
| `month` | "November 2026", from any day in it |
| `clock` | a time of day, "14:30", as "2:30 PM"; with its day: `{{ b.day \| day }}, {{ b.time \| clock }}` |
| `duration` | minutes as "45 min", "1 h 30 min" |
| `time` | when the server did something: "2:05 PM", or "Thu, Dec 3, 2:05 PM" |
| `ago` | after a word: "Added just now", "Added 3 hours ago", then the day |
| `num` | "1,284.5" |
| `money` | "$1,284.50"; another currency `money: 'EUR'`; whole, in a stat tile, `money: 'USD' : 0` |
| `signed` | a change: "+4", "−3" |
| `count` | "No orders", "1 order", "12 orders": `count: 'order'`, or `count: 'person': 'people'` |

`ago` is for when something was added or changed, `day` for a day a person chose, `time` for a
moment that matters to the minute. In code: `today()`, `addDays(day, n)`, `weekStart(day)`,
`monthStart(day)`, and `quote(name)` for a name in a sentence.

### Icons, people, layout

The icons: alert, calendar, chart, check, chevron-down, chevron-left, chevron-right, clock,
close, edit, file, filter, grid, home, inbox, info, list, mail, minus, package, phone, pin,
plus, refresh, search, settings, sign-out, tag, trash, undo, user, users. When none fits, use
none: never another icon set, an image, or an emoji.

A person is shown by name; `<ui-avatar [name]="..." />` leads a row only in a list of people.

For what no block covers: `.stack` (one above the other), `.cluster` (in a row that wraps),
`.grid-2` (two columns, one on a phone), `.card`, `.section` and `.section-head` with an
`h2` naming what is in it, `.meta` (small grey text), `.num` (figures that line up). Every
screen is the page's full width, so all its cards share one right edge.

## Words

- Sentence case everywhere: "Add item", "No orders yet", never "Add Item".
- A button is a verb and what it acts on: "Add item", "Save customer", "Clear 3 orders".
  Never "Submit", "OK", "Yes", "Click here".
- A label is one to three words, a noun: "Due", "Credit limit". Help is one short sentence.
- A heading names what is there: "Orders", "Order #1042", "No orders yet", "Payments".
- An empty state says what will be here and how it gets here, in one sentence, then offers
  the one thing to do.
- An error says what happened and what to do next: "Give the item a title.", "The orders
  didn’t load. Check your connection, then try again." Never a code, "Error:", or "Something
  went wrong" alone.
- No "please", no exclamation marks, no "successfully", no "Oops". A toast says what
  happened: "Saved", "Deleted “Order paper”".
- Figures for numbers ("3 orders"); days, times and money through the pipes. Typographers'
  marks in words people read: ’ in "didn’t", “ ” around a name, and a change's minus from
  `signed`.

## Choosing `--accent`

First match on the description's words. A colour the person names is used as written.

| The app is about | `--accent` |
|---|---|
| health, care, a clinic, cleaning, pets, grooming | `#0f766e` teal |
| money, expenses, invoices, sales, stock, a farm, a garden | `#16a34a` green |
| food, a café, a restaurant, a kitchen, catering | `#ca8a04` amber |
| deliveries, repairs, maintenance, field work, vans | `#ea580c` orange |
| a shop, retail, orders | `#e11d48` rose |
| events, classes, a school, music, art | `#7c3aed` violet |
| beauty, a salon, gifts, parties | `#db2777` pink |
| water, travel, logistics | `#0891b2` cyan |
| projects, planning, schedules, shifts, tasks | `#4f46e5` indigo |
| anything else | `#2f5bd3` blue |

## Not supported

Charts, maps, a month grid, selecting many rows, drag and drop, video, editing a photo
(cropping, drawing on it), sending email or texts, taking payments, dark mode. Leave them out,
and say so in your last message.

## Never

- A colour, font, size, shadow, corner or spacing that isn't a variable from `tokens.css`.
- An inline `style`, a component's own `styles`, a CSS framework, a UI library, an icon
  package, a font file, or anything loaded from another site.
- Editing `styles/` or `ui/`. An app adds rules only at the end of `styles.css`: layout, with
  the system's variables.
- A second filled button in a view, or a primary anywhere but the page head, an empty state,
  or the end of a footer.
- An action only on hover, a tooltip with something people need, or a control under 44px.
- `alert()`, `confirm()` or `prompt()`; asking "Are you sure?" before something Undo can
  bring back.
- A blank or bare "Loading..." screen; an error without a way on.
