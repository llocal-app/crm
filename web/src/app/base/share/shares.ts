import { Component, ViewEncapsulation, computed, effect, inject, input, model, signal } from '@angular/core';
import { Api, Share } from '../api';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Offers, SharingApi } from './api';

@Component({
  selector: 'app-shares',
  styleUrl: './share.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Pop],
  host: { role: 'group', '[attr.aria-label]': "t('share.with', 'Shared with')" },
  template: `
    @if (!shares().length) {<span class="chip sh-one"><app-i m="internal" [s]="16" />{{ t('list.only_me', 'Only me') }}</span>}
    @for (s of shares(); track s.with + s.whom) {
      <span class="chip sh-one" [class.shut]="!!s.shut">
        @switch (s.with) {@case ('everyone') {<app-i m="everyone" [s]="16" />} @case ('user') {<app-face [name]="name(s)" size="sm" />} @default {<app-face [name]="name(s)" size="sm" [team]="true" />}}
        <span>{{ name(s) }}</span>
        <button type="button" class="sh-pen" [attr.aria-pressed]="!!s.edit" [attr.aria-label]="t('share.may_change', '{who} may change it', { who: name(s) })" [title]="s.edit ? t('share.changes', 'May change it') : t('share.opens', 'May only open it')" (click)="edit(s)"><app-i m="edit" [s]="14" [b]="true" /></button>
        <button type="button" class="sh-x" [attr.aria-label]="t('share.stop', 'Stop sharing with {who}', { who: name(s) })" [title]="t('common.remove', 'Remove')" (click)="drop(s)"><app-i m="remove" [s]="12" [b]="true" /></button>
      </span>
    }
    <button type="button" class="chipadd" #ab [attr.aria-label]="t('share.add', 'Share with someone')" [title]="t('share.add', 'Share with someone')" aria-haspopup="dialog" (click)="find.set(''); pop.toggle(ab)"><app-i m="add" [s]="14" [b]="true" /></button>
    <app-pop #pop look="pop" role="dialog" [label]="t('share.add', 'Share with someone')">
      <div class="fadd sh-add">
        <input class="in fadd-q" autofocus [placeholder]="t('share.find', 'Find a person or a team')" [attr.aria-label]="t('share.find', 'Find a person or a team')" [value]="find()" #q (input)="find.set(q.value)" (keydown.enter)="$event.preventDefault(); first(pop)" />
        <div class="fadd-list tall">
          @for (g of found(); track g.label) {
            @if (g.label) {<p class="fadd-hd">{{ g.label }}</p>}
            @for (s of g.who; track s.with + s.whom) {
              <button type="button" class="fadd-opt" [class.hot]="s === hot()" (click)="put(s); pop.close()">
                @switch (s.with) {@case ('everyone') {<app-i m="everyone" [s]="20" />} @case ('user') {<app-face [name]="s.name" size="sm" />} @default {<app-face [name]="s.name" size="sm" [team]="true" />}}{{ s.name }}
              </button>
            }
          }
          @if (!offers()) {<p class="meta sh-none">{{ t('common.loading', 'Loading') }}</p>}
          @else if (!found().length) {<p class="meta sh-none">{{ t('input.none', 'No match') }}</p>}
        </div>
      </div>
    </app-pop>
    @for (s of shares(); track s.with + s.whom) {@if (s.shut) {<p class="sh-out"><app-i m="late" [s]="16" />{{ s.with === 'user' ? t('share.shut', '{who} can’t open {of}', { who: name(s), of: of() }) : t('share.shut_some', '{who}: {n, plural, one {# person can’t open {of}} other {# people can’t open {of}}}', { who: name(s), n: s.shut, of: of() }) }}</p>}}
  `,
})
export class Shares {
  readonly kind = input.required<string>();
  /** What the thing is part of, which some it is shared with can't open. */
  readonly of = input('');
  readonly shares = model.required<Share[]>();
  protected readonly t = t;
  private readonly api = inject(Api);
  protected readonly find = signal('');
  protected readonly offers = signal<Offers | undefined>(undefined);

  constructor() {
    const sharing = inject(SharingApi);
    effect(() => { sharing.offers(this.kind()).then(o => this.offers.set(o)); });
  }

  protected name(s: Share): string {
    if (s.with === 'everyone') return t('list.everyone', 'Everyone');
    const offer = this.offers()?.audiences.find(a => a.with === s.with);
    return s.name || offer?.who.find(w => w.whom === s.whom)?.name || offer?.label || '…';
  }
  protected readonly found = computed(() => {
    const q = this.find().trim().toLowerCase(), held = new Set(this.shares().map(s => s.with + ':' + (s.whom ?? ''))), me = String(this.api.me()?.id), o = this.offers();
    if (!o) return [];
    const everyone: Share[] = o.to_all ? [{ with: 'everyone', whom: '', name: t('list.everyone', 'Everyone') }] : [];
    return [{ label: '', who: everyone }, ...o.audiences.map(a => ({ label: a.label, who: a.who.map((w): Share => ({ with: a.with, ...w })) }))]
      .map(g => ({ ...g, who: g.who.filter(s => !held.has(s.with + ':' + (s.whom ?? '')) && !(s.with === 'user' && s.whom === me) && s.name!.toLowerCase().includes(q)).slice(0, 50) })).filter(g => g.who.length);
  });
  protected readonly hot = computed(() => (this.find().trim() ? this.found()[0]?.who[0] : undefined));
  protected first(pop: Pop) { const s = this.hot(); if (s) { this.put(s); pop.close(); } }
  protected put(s: Share) { this.shares.update(all => [...all, s]); }
  protected edit(s: Share) { this.shares.update(all => all.map(x => (x === s ? { ...x, edit: !x.edit } : x))); }
  protected drop(s: Share) { this.shares.update(all => all.filter(x => x !== s)); }
}
