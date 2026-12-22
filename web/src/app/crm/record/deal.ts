import { Component, ViewEncapsulation, computed, inject, input, signal } from '@angular/core';
import { Api, Rec } from '../../base/api';
import { t } from '../../base/i18n';
import { Face, Glyph } from '../../base/marks/marks';
import type { RelatedList } from '../../base/record/api';
import { List } from '../../base/record/kind';
import { Toasts } from '../../ui';
import { Lines } from '../lines';
import { does } from './rows';
import { Sold } from './sold';
import { Talking } from './talk';

@Component({
  selector: 'app-deal-total',
  encapsulation: ViewEncapsulation.None,
  styles: `
button.hd-amt.from{display:inline-flex;align-items:center;gap:6px;border-radius:10px;padding-inline:4px;color:var(--ink);font-family:inherit;cursor:pointer}
button.hd-amt.from>app-i{color:var(--ink-mute)}
button.hd-amt.from>.meta{align-self:flex-end;margin-block-end:4px;font-weight:var(--weight-medium);letter-spacing:0}`,
  imports: [Glyph],
  host: { style: 'display:contents' },
  template: `<button type="button" class="hd-amt from" [attr.aria-label]="t('record.amount_from', '{amount}, the total of its products', { amount: text() })" [title]="t('record.amount_from_title', 'The total of its products')" (click)="show()"><app-i m="product" [s]="16" />{{ text() }}<span class="meta">{{ t('record.from_products', 'from products') }}</span></button>`,
})
class Total {
  readonly kind = input.required<Deal>();
  readonly text = input.required<string>();
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected show() {
    this.toasts.show(t('record.amount_why', 'The amount is the total of its products. Change them to change it.'));
    this.kind().page.details();
    setTimeout(() => document.querySelector<HTMLElement>('section.ln')?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  }
}

@Component({
  selector: 'app-deal-offers',
  encapsulation: ViewEncapsulation.None,
  styles: `
.rel-row.offer{flex-wrap:wrap}
.rel-row>.rel-roles{display:flex;flex:1 0 100%;flex-wrap:wrap;gap:6px;padding:2px 0 6px}
.rel-roles .chip{cursor:pointer}
@media (hover:hover){.rel-roles .chip:hover{box-shadow:inset 0 0 0 1.5px var(--accent-ink);color:var(--accent-ink)}}
@media (pointer:coarse){.rel-roles .chip{block-size:36px;padding-inline:14px}}`,
  imports: [Face, Glyph],
  host: { style: 'display:contents' },
  template: `
    @for (p of kind().offered(); track p.id) {
      <div class="rel-row offer"><app-face [name]="p.name" /><div><span class="t">{{ p.name }}</span><span class="m">{{ t('about.in_mails', '{n, plural, one {In # mail here} other {In # mails here}}', { n: p.mails }) }}</span></div>
        <button type="button" class="btn sm" [attr.aria-expanded]="picking() === p.id" [attr.aria-label]="t('about.add_person', 'Add {name} to its people', { name: p.name })" (click)="picking.set(picking() === p.id ? 0 : p.id)"><app-i [m]="picking() === p.id ? 'close' : 'add'" [s]="16" />@if (picking() !== p.id) {{{ t('about.add_to_deal', 'Add to deal') }}}</button>
        @if (picking() === p.id) {<div class="rel-roles" role="group" [attr.aria-label]="t('about.add_as', '{name} in this deal', { name: p.name })">@for (v of roles(); track v.value) {<button type="button" class="chip" (click)="join(p, v.value)">{{ does(v.value) }}</button>}</div>}
      </div>
    }
  `,
})
class Offers {
  readonly kind = input.required<Deal>();
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly does = does;
  protected readonly picking = signal(0);
  protected readonly roles = computed(() => (this.api.field('opportunity_contact_role', 'role')?.values ?? []).filter(v => v.is_active));

  protected async join(p: Talking, role: string) {
    const { page, landed, talk } = this.kind();
    try {
      await this.api.create('opportunity_contact_role', { opportunity_id: page.rec()!['id'], contact_id: p.id, role });
      landed.set(p.id);
      this.picking.set(0);
      page.load();
    } catch (e) { talk.refused(e); }
  }
}

export class Deal extends Sold {
  override readonly leads = false;
  override readonly total = Total;
  readonly landed = signal(0);
  readonly offered = computed(() => {
    const people = this.page.related()?.find(l => l.object === 'opportunity_contact_role');
    if (!people || !this.page.may() || !this.api.object('opportunity_contact_role')?.may.create) return [];
    return this.talk.talking().filter(p => !people.records.some(c => c['contact_id'] === p.id)).slice(0, 3);
  });

  override list(l: RelatedList) {
    const list = super.list(l);
    if (list && l.object === 'opportunity_contact_role') return { ...list, foot: this.offered().length ? Offers : undefined };
    return list && l.object === 'opportunity_line_item' ? { ...list, part: Lines } : list;
  }
  override row(l: List, c: Rec) { return { ...super.row(l, c), lit: l.object === 'opportunity_contact_role' && c['contact_id'] === this.landed() }; }
  override async add(l: List) {
    if (l.object !== 'quote') return super.add(l);
    await this.sales.makeQuote(this.page.rec()!['id']);
    return this.page.load();
  }
}
