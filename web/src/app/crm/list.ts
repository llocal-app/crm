import { Component, ViewEncapsulation, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { Toasts } from '../ui';
import { Api, Rec, refusal } from '../base/api';
import { RecordForm } from '../base/form/form';
import { InputOf } from '../base/form/input';
import { t } from '../base/i18n';
import { BulkAct, Column, ListKind, ListPage } from '../base/list/kind';
import { Pop } from '../base/marks/pop';
import { add } from '../base/parts';

interface Open { sum: number; share: number; deals: { size: number; stale: boolean }[] }

@Component({
  selector: 'app-open-deals',
  encapsulation: ViewEncapsulation.None,
  styles: `
.dt .c-open{white-space:nowrap}
.dt td.c-open{display:table-cell}
.c-open .mix{display:inline-flex;gap:2px;height:12px;margin-right:10px;vertical-align:-1px}
.c-open .mix i{flex:1 1 0;min-width:3px;border-radius:3px;background:color-mix(in oklch,var(--accent-mark) 48%,var(--surface))}
.c-open .mix i.stale{background:var(--chart-warn)}
.c-open b{font-weight:var(--weight-medium);font-variant-numeric:tabular-nums}`,
  template: `@let a = value();<span class="mix" [style.width.px]="8 + a.share * 112" [title]="t('table.open_deals', '{n, plural, one {# open deal} other {# open deals}}', { n: a.deals.length })">@for (d of a.deals; track $index) {<i [class.stale]="d.stale" [style.flex-grow]="d.size"></i>}</span><b>{{ api.object('opportunity')?.hidden?.includes('amount') ? t('table.deals', '{n, plural, one {# deal} other {# deals}}', { n: a.deals.length }) : api.money(a.sum) }}</b>`,
})
class OpenDeals {
  readonly value = input.required<Open>();
  protected readonly api = inject(Api);
  protected readonly t = t;
}

class Accounts extends ListKind {
  private readonly api = inject(Api);
  private readonly open = signal<Map<number, Open> | undefined>(undefined);

  constructor(page: ListPage) {
    super(page);
    effect(() => {
      const ids = page.rows().map(r => r['id']), deal = this.api.object('opportunity'), blind = deal?.hidden.includes('amount');
      if (!deal || !ids.length) return this.open.set(undefined);
      untracked(() => this.api.list('opportunity', { scope: 'all', filters: [{ field: 'account_id', op: 'in', value: ids }, { field: 'is_closed', op: '=', value: false }], fields: ['account_id', 'amount', 'last_activity_at', 'stage_id'], sort: ['-amount'], limit: 500 })).then(({ records }) => {
        const by = new Map<number, Open>();
        for (const d of records) {
          const a = by.get(d['account_id']) ?? { sum: 0, share: 0, deals: [] }, size = blind ? 1 : d['amount'] ?? 0;
          a.sum += size;
          a.deals.push({ size, stale: this.api.stalled(d) });
          by.set(d['account_id'], a);
        }
        const most = Math.max(1, ...[...by.values()].map(a => a.sum));
        for (const a of by.values()) a.share = a.sum / most;
        this.open.set(records.length ? by : undefined);
      }, () => this.open.set(undefined));
    });
  }

  override column(): Column | undefined {
    const of = this.open();
    return of && { word: t('table.open', 'Open'), cell: OpenDeals, of };
  }
}

@Component({
  selector: 'app-to-campaign',
  imports: [InputOf, Pop, RecordForm],
  template: `
    <app-pop #pop look="pop bulkpop">
      <div class="field"><label for="bulkc">{{ t('list.add_to_campaign', 'Add to campaign') }}</label><app-input object="campaign_member" [field]="api.field('campaign_member', 'campaign_id')!" [rec]="held()" for="bulkc" [makes]="true" (changed)="held.set($event)" (make)="pop.close(); making.set($event)" /></div>
      <div class="pop-f"><button type="button" class="btn quiet sm" (click)="pop.close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary sm" [disabled]="held()['campaign_id'] == null" (click)="pop.close(); put()">{{ t('list.add_n', 'Add {n, number}', { n: kind().ids().length }) }}</button></div>
    </app-pop>
    @if (making() != null) {
      <app-record-form object="campaign" [preset]="{ name: making() }" [open]="true" (openChange)="making.set(undefined)" (saved)="held.set({ campaign_id: $event['id'], 'campaign_id.name': $event['name'] }); put()" />
    }
  `,
})
class ToCampaign {
  readonly kind = input.required<People>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly held = signal<Rec>({});
  protected readonly making = signal<string | undefined>(undefined);
  private readonly toasts = inject(Toasts);
  private readonly pop = viewChild.required<Pop>('pop');

  constructor() {
    effect(() => { this.kind().pick = from => { this.held.set({}); this.pop().toggle(from); }; });
  }

  protected async put() {
    const ids = this.kind().ids(), campaign = this.held()['campaign_id'];
    const done = await Promise.allSettled(ids.map(id => this.api.create('campaign_member', { campaign_id: campaign, person_id: id })));
    const failed = done.find((d): d is PromiseRejectedResult => d.status === 'rejected');
    this.toasts.show(failed ? refusal(failed.reason).lines[0].text : t('list.added', 'Added {n, number} to {campaign}', { n: ids.length, campaign: this.held()['campaign_id.name'] }));
    if (!failed) this.kind().done();
  }
}

class People extends ListKind {
  override readonly panel = ToCampaign;
  pick!: (from: HTMLElement) => void;
  protected readonly api = inject(Api);
  private readonly router = inject(Router);

  ids() { return [...this.page.selected()]; }
  done() { this.page.selected.set(new Set()); }

  override acts(): BulkAct[] {
    if (!this.api.field('campaign_member', 'campaign_id') || !this.api.object('campaign_member')?.may.create) return [];
    return [
      { glyph: 'campaign', word: t('list.campaign', 'Campaign'), run: from => this.pick(from) },
      { glyph: 'send', word: t('list.sequence', 'Sequence'), wide: true, run: () => this.router.navigate(['/sequences'], { queryParams: { people: this.ids().join(',') } }) },
    ];
  }
}

class Leads extends People {
  override starts() {
    return this.api.me()?.is_admin ? [{ label: () => t('list.import', 'Import'), link: ['/setup/import'] }, { label: () => t('list.web_forms', 'Web forms'), link: ['/setup/forms'] }] : [];
  }
}

add('list', 'account', Accounts);
add('list', 'contact', People);
add('list', 'lead', Leads);
