import { Component, computed, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field, Rec } from '../api';
import { Same, SameFound, SameMatch } from './api';
import { t } from '../i18n';
import { called } from '../format';
import { Glyph, Tile } from '../marks/marks';

/** What a form asks the rules about as a person types: every short value they have typed. */
export function typed(fields: Field[], draft: Rec): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of fields) {
    const v = draft[f.name];
    if (v != null && v !== '' && typeof v !== 'object' && !['long_text', 'rich_text', 'checkbox'].includes(f.type)) out[f.name] = String(v);
  }
  return out;
}

/** The records already here that what is typed looks like, asked of the rules a moment after typing stops. */
export function watchSame(same: Same, said: (found: SameFound | undefined) => void) {
  let asked = 0;
  return (object: string, values: Record<string, string>, except?: number) => {
    const mine = ++asked;
    setTimeout(async () => {
      if (mine !== asked) return;
      const found = Object.keys(values).length ? await same.check(object, values, except).catch(() => undefined) : undefined;
      if (mine === asked) said(found);
    }, 250);
  };
}

/**
 * Under a field of a form: each record already here that the rules say this one is, by the
 * field that revealed it, in amber with Open; a rule that blocks says so with its own glyph,
 * since the save will be refused. Under the address of a new contact, the account whose
 * domain it is, offered in one press.
 *
 *   <app-same-warn [object]="o.name" [field]="f.name" [shown]="names" [found]="found()" [draft]="draft()" (opened)="go($event)" (account)="set($event)" />
 */
@Component({
  selector: 'app-same-warn',
  imports: [Glyph, RouterLink, Tile],
  host: { style: 'display:contents' },
  styles: `.dupe{display:grid;grid-template-columns:auto minmax(0,1fr);align-items:baseline;gap:6px;margin-top:6px;color:var(--warn);font-size:var(--m);font-weight:var(--weight-medium)}
.dupe b{color:var(--ink);font-weight:var(--weight-strong)}
.dupe.blocks{color:var(--ink)}
.dupe.blocks app-i{color:var(--ink)}
.dupe button{min-height:24px;color:var(--accent-ink);font-weight:var(--weight-strong);cursor:pointer}
.dupe.acct{grid-template-columns:auto minmax(0,1fr) auto;color:var(--ink-soft);align-items:center}
.dupe>app-i{align-self:center}
.dupe-c{grid-column:2/-1;display:flex;align-items:center;gap:10px;min-width:0;padding:6px 6px 6px 10px;border-radius:12px;background:var(--warn-wash);color:var(--ink)}
.dupe.blocks .dupe-c{background:var(--wash)}
.dupe-c>span{display:grid;flex:1;min-width:0}
.dupe-c b,.dupe-c small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.dupe-c small{color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-medium)}
.dupe-r{grid-column:2/-1;color:var(--ink-mute)}.dupe-r a{color:var(--accent-ink)}
@media (pointer:coarse){.dupe button{min-height:var(--tap);padding-inline:6px}}`,
  template: `
    @for (m of mine(); track m.id) {
      <p class="dupe" [class.blocks]="m.action === 'block'" [attr.id]="m.action === 'block' ? 'blocked-' + object() : null" [attr.role]="m.action === 'block' ? 'alert' : null">
        <app-i [m]="m.action === 'block' ? 'blocks' : 'warns'" [s]="14" [b]="true" />
        <span>{{ says(m) }}</span>
        <span class="dupe-c"><app-tile [object]="m.object" size="sm" /><span><b>{{ called(m.name) }}</b>@if (m.account) {<small>{{ m.account }}</small>}@if (value(m); as v) {<small>{{ v }}</small>}</span><button type="button" (click)="opened.emit(m)">Open</button></span>
        @if (m.action === 'block') {<small class="dupe-r">@if (api.admin()) {<a routerLink="/setup/duplicates">{{ byRule(m) }}</a>} @else {{{ byRule(m) }}}</small>}
      </p>
    }
    @if (account(); as a) {
      <p class="dupe acct"><app-tile object="account" size="xs" /><span>{{ atWords(a.name) }}</span><button type="button" (click)="use.emit({ account_id: a.id, 'account_id.name': a.name, 'account_id.object': 'account' })">Use it</button></p>
    }
  `,
})
export class SameWarn {
  readonly object = input.required<string>();
  readonly field = input.required<string>();
  /** The fields the form shows now: a match is said under the first of its fields among them. */
  readonly shown = input.required<string[]>();
  readonly found = input<SameFound | undefined>();
  readonly draft = input.required<Rec>();
  readonly opened = output<SameMatch>();
  readonly use = output<Rec>();
  protected readonly api = inject(Api);

  /** Where a match is said: a name worked out from parts is said under its last part. */
  private slot(m: SameMatch) {
    const o = this.api.object(this.object())!;
    const named = (f: string) => (f === o.name_field && !this.shown().includes(f) ? 'last_name' : f);
    return m.fields.map(named).find(f => this.shown().includes(f) && this.draft()[f] != null && this.draft()[f] !== '') ?? m.fields.map(named).find(f => this.shown().includes(f));
  }
  protected readonly mine = computed(() => (this.found()?.matches ?? []).filter(m => this.slot(m) === this.field()).slice(0, 2));
  protected readonly account = computed(() => {
    const a = this.found()?.account;
    return a && this.field() === 'email' && this.shown().includes('account_id') && this.draft()['account_id'] == null ? a : undefined;
  });

  protected says(m: SameMatch) {
    const name = called(m.name), kind = this.api.object(m.object)?.label.toLowerCase() ?? '';
    if (m.action === 'block') return t('same.blocked', '{name} has this {field, lower}. {plural} can’t share one.', { field: this.api.field(this.object(), this.field())?.label ?? '', name, plural: this.api.object(this.object())?.plural_label ?? '' });
    if (m.action === 'merge' && m.object === this.object()) return `${name} is already here: saving merges this into it.`;
    return m.object === this.object() ? `${name} is already here.` : `${name} is already a ${kind}.`;
  }
  protected atWords(name: string) { return `Works at ${name}?`; }
  /** Which rule stops the save, so it can be found where the rules are. */
  protected byRule(m: SameMatch) { return t('same.by_rule', 'By the rule “{rule}”', { rule: m.rule }); }
  protected readonly called = called;
  /** The value the match was found by, when that is not its name. */
  protected value(m: SameMatch) {
    const f = this.field(), d = this.draft();
    return [this.api.object(this.object())!.name_field, 'first_name', 'last_name'].includes(f) ? '' : String(d[f + '.name'] ?? d[f] ?? '');
  }
}
