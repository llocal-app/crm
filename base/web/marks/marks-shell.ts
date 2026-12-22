import { Component, computed, input } from '@angular/core';
import { Manifest, app } from '../manifest';

// The dictionary's glyph table, and the marks the shell itself draws (a glyph, an object's
// tile, a face, a count, a key): apart from marks.ts, so the first load carries these alone.
// A screen asks for them from marks.ts, like every other mark.

// [drawing, name, the meanings a screen may ask for]
export const glyphs = [
  ['alert', ['late', 'failed']],
  ['check', ['done', 'met', 'yes']],
  ['pause', ['held']],
  ['rule', ['blocks', 'rules']],
  ['prio-urgent', ['urgent']],
  ['prio-high', ['high']],
  ['prio-low', ['low']],
  ['moon', ['away']],
  ['badge', ['skill']],
  ['lock', ['internal']],
  ['shield', ['plan', 'promise']],
  ['smile', ['rating']],
  ['frown', ['unhappy']],
  ['eye-off', ['hidden']],
  ['sparkf', ['agent']],
  ['pointer', ['by-hand']],
  ['user', ['person', 'owner']],
  ['users', ['people', 'everyone']],
  ['building', ['company']],
  ['file', ['doc']],
  ['book', ['knowledge']],
  ['chart', ['report']],
  ['dashboard', ['dashboard']],
  ['table', ['custom']],
  ['stack', ['objects']],
  ['records', ['records']],
  ['note', ['note']],
  ['mail', ['mail']],
  ['phone', ['call']],
  ['task', ['task']],
  ['calendar', ['event', 'date', 'calendar']],
  ['video', ['meeting']],
  ['chat', ['chat']],
  ['globe', ['web']],
  ['reply', ['reply']],
  ['send', ['send', 'tell']],
  ['bolt', ['flow', 'when']],
  ['branch', ['if']],
  ['hourglass', ['wait']],
  ['gauge', ['slow']],
  ['assign', ['assign']],
  ['merge', ['merge']],
  ['split', ['apart']],
  ['scissors', ['split-off']],
  ['field-warn', ['warns']],
  ['ask', ['ask']],
  ['cycle', ['in-turn']],
  ['repeat', ['repeats']],
  ['search', ['search']],
  ['plus', ['add', 'new']],
  ['more', ['more']],
  ['edit', ['edit']],
  ['close', ['close', 'remove']],
  ['chevron-down', ['opens']],
  ['chevron-up', ['folds']],
  ['chevron-right', ['go']],
  ['chevron-left', ['back']],
  ['arrow-right', ['then']],
  ['arrow-up', ['sorted-up']],
  ['arrow-down', ['sorted-down']],
  ['external', ['out']],
  ['bell', ['bell', 'follow']],
  ['gear', ['setup']],
  ['home', ['home']],
  ['trash', ['delete', 'bin']],
  ['copy', ['copy']],
  ['download', ['export']],
  ['undo', ['undo']],
  ['refresh', ['refresh']],
  ['clip', ['attach']],
  ['link', ['link', 'lookup']],
  ['list', ['bullets']],
  ['filter', ['filters']],
  ['sliders', ['adjust']],
  ['columns', ['columns']],
  ['rows', ['as-list']],
  ['board', ['as-board']],
  ['grip', ['drag']],
  ['info', ['info']],
  ['picklist', ['picklist']],
  ['checkbox', ['checkbox']],
  ['history', ['history']],
  ['chart-h', ['chart-bars']],
  ['chart-stack', ['chart-columns']],
  ['chart-hstack', ['chart-stacked']],
  ['chart-line', ['chart-line']],
  ['chart-ring', ['chart-share']],
  ['chart-funnel', ['chart-funnel']],
  ['hash', ['chart-number']],
  ['chart-table', ['chart-table']],
  ['key', ['access']],
] as const;

export interface AppMeanings {}
export type Meaning = (typeof glyphs)[number][1][number] | keyof AppMeanings;
const drawings = (table: Manifest['glyphs']): Record<string, string> => Object.fromEntries(table.flatMap(([d, as]) => as.map(a => [a, d])));
const shared = drawings(glyphs);
let own: Record<string, string> | undefined;
export const drawing = (m: string): string | undefined => shared[m] ?? (own ??= drawings(app.glyphs))[m];

/** A glyph, asked for by what it means: <app-i m="search" />. It takes the text's colour. The shell's draws from glyphs-shell.css alone. */
@Component({ selector: 'app-i', template: '', host: { '[class]': 'cls()', 'aria-hidden': 'true' } })
export class Glyph {
  readonly m = input.required<Meaning>();
  readonly s = input<12 | 14 | 16 | 18 | 20 | 24 | 28 | 32>(20);
  readonly b = input(false);
  protected readonly cls = computed(() => `i i-${drawing(this.m())}${this.s() === 20 ? '' : ' s' + this.s()}${this.b() ? ' b' : ''}`);
}

// Each mark's element is the mark: its component gives it the class, so a screen never does.

const bares: Record<string, Meaning> = { user: 'person', team: 'people', activity: 'chat' };

export const hueOf = (object: string | undefined) => (object ? app.objects[object]?.hue : undefined);

/** The glyph an object is known by, whichever way it is drawn. */
export const glyphFor = (object: string): Meaning => app.objects[object]?.glyph ?? bares[object] ?? 'custom';

/** An object's mark: its glyph on a tile of its own hue, or bare. <app-tile object="project" size="lg" /> */
@Component({
  selector: 'app-tile',
  imports: [Glyph],
  host: { '[class]': '(hue() == null ? "bare " : "tile ") + size()', '[style.--h]': 'hue()' },
  template: `<app-i [m]="glyph()" [s]="hue() != null ? 20 : size() === 'lg' ? 24 : 18" />`,
})
export class Tile {
  readonly object = input.required<string>();
  readonly size = input<'' | 'xs' | 'sm' | 'lg'>('');
  protected readonly hue = computed(() => hueOf(this.object()));
  protected readonly glyph = computed(() => glyphFor(this.object()));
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
