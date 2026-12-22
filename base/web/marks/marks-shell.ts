import { Component, computed, input } from '@angular/core';

// The dictionary's glyph table, and the marks the shell itself draws (a glyph, an object's
// tile, a face, a count, a key): apart from marks.ts, so the first load carries these alone.
// A screen asks for them from marks.ts, like every other mark.

// [drawing, name, the meanings a screen may ask for]
export const glyphs = [
  ['alert', 'Overdue or failed', ['late', 'failed']],
  ['check', 'Done', ['done', 'met', 'yes']],
  ['pause', 'Clock stopped', ['held']],
  ['rule', 'Blocks', ['blocks', 'rules']],
  ['prio-urgent', 'Urgent', ['urgent']],
  ['prio-high', 'High', ['high']],
  ['prio-low', 'Low', ['low']],
  ['moon', 'Away', ['away']],
  ['badge', 'Skill', ['skill']],
  ['lock', 'Internal', ['internal']],
  ['shield', 'Promise', ['plan', 'promise']],
  ['smile', 'Rating', ['rating']],
  ['frown', 'Rated bad', ['unhappy']],
  ['eye-off', 'Hidden', ['hidden']],
  ['sparkf', 'Agent', ['agent']],
  ['pointer', 'By hand', ['by-hand']],
  ['user', 'Person', ['person', 'contact', 'owner']],
  ['users', 'People', ['people', 'everyone']],
  ['lead', 'Lead', ['lead']],
  ['account', 'Account', ['account', 'company']],
  ['opp', 'Opportunity', ['opp']],
  ['case', 'Case', ['case']],
  ['campaign', 'Campaign', ['campaign']],
  ['package', 'Product', ['product']],
  ['file', 'Document', ['quote', 'doc']],
  ['book', 'Knowledge', ['knowledge', 'article']],
  ['chart', 'Report', ['report']],
  ['dashboard', 'Dashboard', ['dashboard']],
  ['table', 'Custom object', ['custom']],
  ['stack', 'Objects', ['objects']],
  ['records', 'Records', ['records']],
  ['asterisk', 'This CRM', ['crm']],
  ['note', 'Note', ['note']],
  ['mail', 'Email', ['mail']],
  ['phone', 'Call', ['call']],
  ['task', 'Task', ['task']],
  ['calendar', 'Date', ['event', 'date', 'calendar']],
  ['booking', 'Booking page', ['booking']],
  ['forecast', 'Forecast', ['forecast']],
  ['sequence', 'Sequence', ['sequence']],
  ['video', 'Meeting', ['meeting']],
  ['chat', 'Chat', ['chat']],
  ['globe', 'Web', ['web']],
  ['reply', 'Reply', ['reply']],
  ['send', 'Send', ['send', 'tell']],
  ['saved', 'Saved reply', ['saved']],
  ['bolt', 'Flow', ['flow', 'when']],
  ['branch', 'If', ['if']],
  ['hourglass', 'Wait', ['wait']],
  ['gauge', 'Too slow', ['slow']],
  ['assign', 'Assign', ['assign']],
  ['merge', 'Merge', ['merge']],
  ['split', 'Not the same', ['apart']],
  ['scissors', 'Split off', ['split-off']],
  ['field-warn', 'Warns as typed', ['warns']],
  ['ask', 'Ask', ['ask']],
  ['cycle', 'In turn', ['in-turn']],
  ['repeat', 'Repeats', ['repeats']],
  ['search', 'Search', ['search']],
  ['plus', 'Add', ['add', 'new']],
  ['more', 'More', ['more']],
  ['edit', 'Edit', ['edit']],
  ['close', 'Close', ['close', 'remove']],
  ['chevron-down', 'Opens', ['opens']],
  ['chevron-up', 'Folds', ['folds']],
  ['chevron-right', 'Goes in', ['go']],
  ['chevron-left', 'Back', ['back']],
  ['arrow-right', 'Then', ['then']],
  ['arrow-up', 'Sorted up', ['sorted-up']],
  ['arrow-down', 'Sorted down', ['sorted-down']],
  ['external', 'Leaves the CRM', ['out']],
  ['bell', 'Notifications', ['bell', 'follow']],
  ['gear', 'Setup', ['setup']],
  ['home', 'Home', ['home']],
  ['trash', 'Delete', ['delete', 'bin']],
  ['copy', 'Copy', ['copy']],
  ['download', 'Export', ['export']],
  ['undo', 'Undo', ['undo']],
  ['refresh', 'Refresh', ['refresh']],
  ['clip', 'Attach', ['attach']],
  ['link', 'Link', ['link', 'lookup']],
  ['list', 'List', ['bullets']],
  ['filter', 'Filters', ['filters']],
  ['sliders', 'Adjust', ['adjust']],
  ['columns', 'Columns', ['columns']],
  ['rows', 'As a list', ['as-list']],
  ['board', 'As a board', ['as-board']],
  ['grip', 'Drag', ['drag']],
  ['info', 'More to read', ['info']],
  ['picklist', 'Picklist', ['picklist']],
  ['checkbox', 'Checkbox', ['checkbox']],
  ['history', 'History', ['history']],
  ['chart-h', 'Bars', ['chart-bars']],
  ['chart-stack', 'Columns', ['chart-columns']],
  ['chart-hstack', 'Stacked bars', ['chart-stacked']],
  ['chart-line', 'Line', ['chart-line']],
  ['chart-ring', 'Share', ['chart-share']],
  ['chart-funnel', 'Funnel', ['chart-funnel']],
  ['hash', 'One number', ['chart-number']],
  ['chart-table', 'Table', ['chart-table']],
  ['key', 'Access', ['access']],
] as const;

export type Meaning = (typeof glyphs)[number][2][number];
export const drawing = Object.fromEntries(glyphs.flatMap(([d, , as]) => as.map(a => [a, d]))) as Record<Meaning, string>;

/** A glyph, asked for by what it means: <app-i m="search" />. It takes the text's colour. The shell's draws from glyphs-shell.css alone. */
@Component({ selector: 'app-i', template: '', host: { '[class]': 'cls()', 'aria-hidden': 'true' } })
export class Glyph {
  readonly m = input.required<Meaning>();
  readonly s = input<12 | 14 | 16 | 18 | 20 | 24 | 28 | 32>(20);
  readonly b = input(false);
  protected readonly cls = computed(() => `i i-${drawing[this.m()]}${this.s() === 20 ? '' : ' s' + this.s()}${this.b() ? ' b' : ''}`);
}

// Each mark's element is the mark: its component gives it the class, so a screen never does.

/** Which of the six tiles an object has, or the bare glyph every other object gets. */
const tiles: Record<string, Meaning> = { lead: 'lead', contact: 'contact', account: 'account', opportunity: 'opp', case: 'case', campaign: 'campaign' };
const bares: Record<string, Meaning> = { task: 'task', event: 'event', product: 'product', opportunity_line_item: 'product', quote: 'quote', price_book: 'doc', article: 'knowledge', user: 'person', team: 'people', business_hours: 'date', activity: 'chat' };

/** The class that gives an object's hue to what is drawn in it (`o-account`), for the six that have one. */
export const hueOf = (object: string | undefined) => (object && tiles[object] ? `o-${tiles[object]}` : '');

/** The glyph an object is known by, whichever way it is drawn. */
export const glyphFor = (object: string): Meaning => tiles[object] ?? bares[object] ?? 'custom';

/** An object's mark: one of the six tinted tiles, or its glyph, bare. <app-tile object="opportunity" size="lg" /> */
@Component({
  selector: 'app-tile',
  imports: [Glyph],
  host: { '[class]': 'cls()' },
  template: `<app-i [m]="glyph()" [s]="hue() ? 20 : size() === 'lg' ? 24 : 18" />`,
})
export class Tile {
  readonly object = input.required<string>();
  readonly size = input<'' | 'xs' | 'sm' | 'lg'>('');
  protected readonly hue = computed(() => tiles[this.object()]);
  protected readonly glyph = computed(() => this.hue() ?? bares[this.object()] ?? 'custom');
  protected readonly cls = computed(() => (this.hue() ? `tile ${this.size()} o-${this.hue()}` : `bare ${this.size()}`));
}

/** The first letters of a name's first two words; an "&" between them is no word (Maple & Rye is MR). */
export const initials = (name: string) => {
  const words = name.split(/\s+/).filter(Boolean), said = words.filter(w => /^[\p{L}\p{N}]/u.test(w));
  return (said.length ? said : words).slice(0, 2).map(w => w[0].toUpperCase()).join('');
};

/** A person (grey circle), a team (outlined square), nobody yet (dashed circle), or you when something waits for you. */
@Component({
  selector: 'app-face',
  imports: [Glyph],
  host: { role: 'img', '[class]': 'cls()', '[title]': 'name() || "Nobody yet"', '[attr.aria-label]': 'name() || "Nobody yet"' },
  template: `@if (name()) {{{ letters() }}} @else {<app-i m="person" [s]="12" />}`,
})
export class Face {
  readonly name = input.required<string | null | undefined>();
  readonly size = input<'' | 'sm' | 'lg'>('');
  readonly team = input(false);
  readonly yours = input(false);
  protected readonly letters = computed(() => initials(this.name() ?? ''));
  protected readonly cls = computed(() => (this.yours() ? 'yours' : `av ${this.size()}${!this.name() ? ' none' : this.team() ? ' team' : ''}`));
}

/** How many: on the tab or title it counts. */
@Component({ selector: 'app-count', host: { '[class]': '"count " + tone()' }, template: `{{ n() }}` })
export class Count {
  readonly n = input.required<number | string>();
  readonly tone = input<'' | 'new' | 'soon' | 'over'>('');
}

@Component({ selector: 'app-key', template: `<kbd><ng-content /></kbd>` })
export class Key {}
