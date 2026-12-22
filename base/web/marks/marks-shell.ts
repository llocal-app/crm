import { Component, computed, input } from '@angular/core';
import { t } from '../i18n';
import { Manifest, app } from '../manifest';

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
  ['smile', ['rating', 'emoji']],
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
  ['table', ['custom', 'table']],
  ['stack', ['objects']],
  ['records', ['records']],
  ['note', ['note']],
  ['mail', ['mail']],
  ['phone', ['call']],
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
  ['chart-burn', ['chart-burn']],
  ['chart-bands', ['chart-bands']],
  ['chart-dots', ['chart-dots']],
  ['chart-pairs', ['chart-pairs']],
  ['chart-heat', ['chart-heat']],
  ['chart-road', ['chart-road']],
  ['star', ['star']],
  ['star-on', ['starred']],
  ['expand', ['wall']],
  ['nest', ['nested']],
  ['key', ['access']],
  ['heading', ['heading']],
  ['quotes', ['quoted']],
  ['code', ['code']],
  ['image', ['picture']],
  ['numbers', ['numbered']],
  ['ticks', ['checklist']],
  ['panel', ['panel']],
  ['fold', ['folded']],
  ['line', ['line']],
  ['at', ['mention']],
  ['lozenge', ['status-mark']],
  ['letter', ['colour']],
  ['triangle', ['warning']],
  ['diamond', ['decision']],
] as const;

export interface OwnMeanings {}
export type Meaning = (typeof glyphs)[number][1][number] | keyof OwnMeanings;
const drawings = (table: Manifest['glyphs']): Record<string, string> => Object.fromEntries(table.flatMap(([d, as]) => as.map(a => [a, d])));
const shared = drawings(glyphs);
let own: Record<string, string> | undefined;
export const drawing = (m: string): string | undefined => shared[m] ?? (own ??= drawings(app.glyphs))[m];

@Component({ selector: 'app-i', template: '', host: { '[class]': 'cls()', 'aria-hidden': 'true' } })
export class Glyph {
  readonly m = input.required<Meaning>();
  readonly s = input<12 | 14 | 16 | 18 | 20 | 24 | 28 | 32>(20);
  readonly b = input(false);
  protected readonly cls = computed(() => `i i-${drawing(this.m())}${this.s() === 20 ? '' : ' s' + this.s()}${this.b() ? ' b' : ''}`);
}

const bares: Record<string, Meaning> = { user: 'person', team: 'people', activity: 'chat' };

export const hueOf = (object: string | undefined) => (object ? app.objects[object]?.hue : undefined);

export const glyphFor = (object: string): Meaning => app.objects[object]?.glyph ?? bares[object] ?? 'custom';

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

export const initials = (name: string) => {
  const words = name.split(/\s+/).filter(Boolean), said = words.filter(w => /^[\p{L}\p{N}]/u.test(w));
  return (said.length ? said : words).slice(0, 2).map(w => w[0].toUpperCase()).join('');
};

@Component({
  selector: 'app-face',
  imports: [Glyph],
  host: { role: 'img', '[class]': 'cls()', '[title]': 'said()', '[attr.aria-label]': 'said()' },
  template: `@if (name()) {{{ letters() }}} @else {<app-i m="person" [s]="12" />}`,
})
export class Face {
  readonly name = input.required<string | null | undefined>();
  readonly size = input<'' | 'sm' | 'lg'>('');
  readonly team = input(false);
  readonly yours = input(false);
  protected readonly said = computed(() => this.name() || t('marks.nobody', 'Nobody yet'));
  protected readonly letters = computed(() => initials(this.name() ?? ''));
  protected readonly cls = computed(() => (this.yours() ? 'yours' : `av ${this.size()}${!this.name() ? ' none' : this.team() ? ' team' : ''}`));
}

@Component({ selector: 'app-count', host: { '[class]': '"count " + tone()' }, template: `{{ n() }}` })
export class Count {
  readonly n = input.required<number | string>();
  readonly tone = input<'' | 'new' | 'soon' | 'over'>('');
}

@Component({ selector: 'app-key', template: `<kbd><ng-content /></kbd>` })
export class Key {}
