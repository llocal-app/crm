import { Component, ViewEncapsulation, ElementRef, Injector, afterNextRender, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec } from '../../base/api';
import { num, since } from '../../base/format';
import { parts, slot, t } from '../../base/i18n';
import { Add, Count, Face, Glyph, Hidden, Info, Tile } from '../../base/marks/marks';
import type { RelatedList } from '../../base/record/api';
import type { Doing, List } from '../../base/record/kind';
import { Offer } from '../../mail-api';
import { AccountSummary, Listed, SalesApi } from '../../sales-api';
import { Filled } from './enrich';
import { Sold } from './sold';
import { SalesTalk } from './talk';

const open = (account: unknown, op: string, name?: unknown) => ({ scope: 'all', f: JSON.stringify([{ field: 'account_id', op, value: account, ...(name ? { name } : {}) }, { field: 'is_closed', op: '=', value: false }]) });

@Component({
  selector: 'app-account-sums',
  imports: [Hidden, RouterLink, Tile],
  host: { style: 'display:contents' },
  template: `
    @if (sums(); as s) {
      @if (s.hidden) {<app-hidden>{{ t('record.amounts', 'Amounts') }}</app-hidden>} @else if (s.open) {<a class="fx" [routerLink]="['/o', 'opportunity']" [queryParams]="s.query"><app-tile object="opportunity" size="xs" />{{ api.money(s.open) }}<span class="meta">{{ t('table.open_sum', 'open') }}</span></a>}
      @if (s.cases) {<a class="fx" [routerLink]="['/o', 'case']" [queryParams]="s.query"><app-tile object="case" size="xs" />@for (p of cases(s.cases); track $index) {@if (p.slot) {{{ num(s.cases) }}} @else {<span class="meta">{{ p.text }}</span>}}</a>}
    }
  `,
})
class Sums {
  readonly kind = input.required<Account>();
  readonly mini = input(false);
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly cases = (n: number) => parts('record.open_cases', '{n, plural, one {{count} open case} other {{count} open cases}}', { n, count: slot('count') });
  protected readonly num = num;
  protected readonly sums = computed(() => {
    const a = this.kind().sum();
    return a && { open: a.opportunities?.sums?.['amount'] ?? 0, hidden: a.hidden.includes('amount') && !!a.opportunities?.count, cases: a.cases?.count ?? 0, query: open(a.account['id'], '=', a.account['name']) };
  });
}

@Component({
  selector: 'app-account-domains',
  encapsulation: ViewEncapsulation.None,
  styles: `
.ab-dm .tagc button{width:28px;height:28px;margin-block:-6px;margin-inline-end:-6px}
.ab-dm{display:flex;flex-wrap:wrap;align-items:center;gap:8px;margin-top:var(--space-3)}
.ab-dm .chip .i{color:var(--ink-mute)}
.ab-dma{display:inline-flex;align-items:center;gap:8px;white-space:nowrap}`,
  imports: [Add, Glyph, Info],
  host: { style: 'display:contents' },
  template: `
    @let may = kind().page.may();
    @if (domains(); as ds) {
      <div class="ab-dm" role="group" [attr.aria-label]="t('account.domains', 'Domains')">
        @for (d of ds; track d) {<span class="chip tagc"><app-i m="web" [s]="14" />{{ d }}@if (may) {<button type="button" [attr.aria-label]="t('account.remove_domain', 'Remove the domain {domain}', { domain: d })" (click)="set(ds, d)"><app-i m="remove" [s]="12" [b]="true" /></button>}</span>}
        @if (may && adding()) {
          <input class="chip chipin" #dm [attr.aria-label]="t('account.domain', 'Domain')" [placeholder]="'acme.com'" autocomplete="off" (keydown.enter)="set(ds, '', dm.value); dm.value = ''" (keydown.escape)="$event.stopPropagation(); adding.set(false)" (blur)="set(ds, '', dm.value); adding.set(false)" />
        } @else {
          <span class="ab-dma">@if (may) {<button type="button" class="addb" (click)="start()"><app-add>{{ t('account.domain', 'Domain') }}</app-add></button>}<app-info [text]="t('account.domains_why', 'Mail from these domains is matched to this account, a lead at one is offered it on Convert, and the duplicate check reads them.')" /></span>
        }
      </div>
    }
  `,
})
class Domains {
  readonly kind = input.required<Account>();
  private readonly sales = inject(SalesApi);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  protected readonly t = t;
  protected readonly adding = signal(false);
  private readonly said = signal<string[] | undefined>(undefined);
  protected readonly domains = computed(() => this.said() ?? this.kind().sum()?.domains);
  private asks = 0;

  protected start() {
    this.adding.set(true);
    afterNextRender(() => this.host.nativeElement.querySelector('input')?.focus(), { injector: this.injector });
  }
  protected async set(was: string[], drop: string, add = '') {
    const typed = add.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/^www\./, '').replace(/\/.*$/, '');
    if (!drop && (!typed || was.includes(typed))) return;
    const mine = ++this.asks, now = drop ? was.filter(d => d !== drop) : [...was, typed];
    this.said.set(now);
    try {
      const { domains } = await this.sales.setDomains(this.kind().page.rec()!['id'], now);
      if (mine === this.asks) this.said.set(domains);
    } catch (e) {
      if (mine === this.asks) this.said.set(was);
      this.kind().talk.refused(e);
    }
  }
}

@Component({
  selector: 'app-account-family',
  encapsulation: ViewEncapsulation.None,
  styles: `
.fam-t{margin:0;padding:0 0 10px;list-style:none}
.fam-t li{position:relative;padding-inline-start:calc(var(--pad) + var(--d) * 22px)}
.fam-t li.sub::before{content:"";position:absolute;inset-inline-start:calc(var(--pad) + var(--d) * 22px - 13px);top:0;height:22px;width:9px;border-inline-start:1.5px solid var(--rule-strong,#c9ced6);border-bottom:1.5px solid var(--rule-strong,#c9ced6);border-end-start-radius:6px}
.fam-n{display:flex;align-items:center;gap:8px;min-height:44px;min-width:0;padding-inline-end:var(--pad);color:var(--ink);font-weight:var(--weight-medium)}
.fam-n{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.fam-t .here .fam-n{font-weight:var(--weight-heavy);color:var(--accent-ink)}
a.rel-sum{display:inline-flex;align-items:baseline;gap:6px;color:var(--ink)}
a.rel-sum .meta{font-weight:var(--weight-medium)}
.fam .card-h{padding-inline-end:var(--pad)}`,
  imports: [Count, Hidden, RouterLink, Tile],
  host: { style: 'display:contents' },
  template: `
    @let here = kind().page.rec()!['id'];
    <section class="card fam" [attr.aria-label]="t('account.family', 'Family')">
      <div class="card-h"><h2>{{ t('account.family', 'Family') }}<app-count [n]="kind().family().length" /></h2>@if (open(); as o) {<a class="rel-sum" [routerLink]="['/o', 'opportunity']" [queryParams]="o.query" [title]="t('account.family_open', 'Open across the family')">@if (o.amount == null) {<app-hidden />} @else {{{ api.money(o.amount) }}}<span class="meta">{{ t('table.open_sum', 'open') }}</span></a>}</div>
      <ul class="fam-t">
        @for (n of kind().family(); track n.id) {
          <li [style.--d]="n.depth" [class.sub]="n.depth > 0" [class.here]="n.id === here">@if (n.id === here) {<span class="fam-n" aria-current="page"><app-tile object="account" size="xs" />{{ n.name }}</span>} @else {<a class="fam-n" [routerLink]="['/o', 'account', n.id]"><app-tile object="account" size="xs" />{{ n.name }}</a>}</li>
        }
      </ul>
    </section>
  `,
})
class Family {
  readonly kind = input.required<Account>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly open = computed(() => {
    const all = this.kind().sum()?.family?.open, own = this.kind().sum()?.opportunities, amount = all?.sums?.['amount'];
    return !all?.count || (all.count === own?.count && amount === own?.sums?.['amount']) ? undefined : { amount, query: open(this.kind().family().map(a => a.id), 'in') };
  });
}

@Component({
  selector: 'app-account-strangers',
  imports: [Face, Glyph, RouterLink],
  host: { style: 'display:contents' },
  template: `
    <ul class="tl of" [attr.aria-label]="t('timeline.not_contacts', 'Not contacts yet')">
      @for (o of kind().talk.strangers(); track o.id) {
        @let made = kind().talk.made().get(o.id);
        <li class="tl-i end">
          <span class="tl-n plain"><app-face [name]="made ? o.name || o.address : null" size="sm" /></span>
          <div class="tl-t"><span class="x"><b>{{ o.name || o.address }}</b></span>
            @if (made) {<a class="of-made" [routerLink]="['/o', 'contact', made]"><app-i m="done" [s]="14" [b]="true" />{{ t('timeline.contact_made', 'Contact made') }}</a>}
            @else if (api.object('contact')?.may?.create) {<button type="button" class="btn sm" (click)="kind().talk.take(o)"><app-i m="add" [s]="16" />{{ t('about.add_contact', 'Add contact') }}</button><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('timeline.not_contact_named', 'Not a contact: {name}', { name: o.name || o.address })" [title]="t('timeline.not_contact', 'Not a contact')" (click)="kind().talk.wave(o)"><app-i m="close" [s]="14" [b]="true" /></button>}
          </div>
          <div class="tl-m"><span>{{ t('timeline.offer_wrote', 'Wrote {when} · {address}', { when: since(o.seen_at), address: o.address }) }}</span></div>
        </li>
      }
    </ul>
  `,
})
class Strangers {
  readonly kind = input.required<Account>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly since = since;
}

class AccountTalk extends SalesTalk {
  readonly strangers = signal<Offer[]>([]);
  readonly made = signal(new Map<number, number>());

  override narrow() { return { glyph: 'company' as const, word: t('timeline.own', 'This account only') }; }
  override offers() { return this.strangers().length ? Strangers : undefined; }
  override async reads(past: Rec[]) {
    const id = this.page.rec()!['id'];
    this.mail.offers().then(all => this.strangers.set(all.filter(o => o.account_id === id || this.made().has(o.id))), () => this.strangers.set([]));
    await super.reads(past);
  }
  async take(o: Offer) {
    try {
      const got = await this.mail.answerOffer(o.id, true);
      this.made.update(m => new Map(m).set(o.id, got.contact_id));
      this.page.load();
    } catch (e) { this.refused(e); }
  }
  async wave(o: Offer) {
    this.strangers.update(all => all.filter(x => x.id !== o.id));
    await this.mail.answerOffer(o.id, false).catch(() => undefined);
  }
}

export class Account extends Sold {
  override readonly talk: AccountTalk = new AccountTalk(this.page, this);
  override readonly leads = false;
  override readonly head = Sums;
  override readonly facts = Domains;
  readonly filled = new Filled(this.page, () => this.page.title());
  readonly sum = signal<AccountSummary | undefined>(undefined);
  readonly family = computed(() => {
    const all = this.sum()?.family?.accounts ?? [], out: { id: number; name: string; depth: number }[] = [];
    const walk = (parent: number | null, depth: number) => all.filter(a => a.parent_id === parent).forEach(a => { out.push({ ...a, depth }); walk(a.id, depth + 1); });
    walk(null, 0);
    return out;
  });

  override async read(id: number) {
    const sum = await this.sales.account(id);
    this.sum.set(sum);
    return sum.account;
  }
  override quiet() {
    const place = this.saying(['billing_city', 'billing_state']).join(', ');
    return { fields: ['industry', 'billing_city', 'billing_state'], text: [...this.saying(['industry']), ...(place ? [place] : [])].join(' · ') };
  }
  override people() { return (this.sum()?.people?.records ?? []).map(p => ({ id: p['id'], name: p['name'] })); }
  override reached() { return [...super.reached(), ...(this.sum()?.people?.records ?? [])]; }
  override reach() {
    const line = t('record.main_line', 'Main line'), call = t('record.call_word', 'Call'), busy = this.page.acts().some(a => a.glyph === 'call');
    return this.ways(String(this.page.rec()!['name'] ?? '')).map(w => (w.glyph === 'call' ? { ...w, word: busy ? line : call, long: call, short: line } : w));
  }
  override spark(field: string) { return this.filled.spark(field); }
  override menu(): Doing[] { return this.page.may() ? [this.filled.doing()] : []; }

  override lists(related: RelatedList[]): List[] {
    const sum = this.sum(), many = (object: string) => this.api.object(object)?.plural_label ?? object;
    const all = (object: string, l: Listed | undefined, label: string, more: Partial<List> = {}): List[] => (l ? [{ key: object, object, field: 'account_id', label, count: l.count, records: l.records.slice(0, 5), all: true, ...more }] : []);
    const closed = sum?.closed, own = [
      ...all('contact', sum?.people, t('about.people', 'People'), { none: { word: t('about.no_contacts', 'No contacts yet'), act: t('about.add_contact', 'Add contact') } }),
      ...all('opportunity', sum?.opportunities && { ...sum.opportunities, count: sum.opportunities.count + (closed?.count ?? 0) }, many('opportunity'), closed?.count ? { fold: { word: t('about.won_lost', 'Won and lost'), count: closed.count, records: closed.records.slice(0, 5) } } : {}),
      ...all('case', sum?.cases, t('about.open_of', 'Open {plural, lower}', { plural: many('case') }), { add: many('case') }),
    ];
    return [...own, ...super.lists(related.filter(l => !own.some(x => x.object === l.object) && !(l.object === 'account' && this.family().length))),
      ...(this.family().length ? [{ key: 'family', object: 'account', field: 'parent_id', label: '', count: 0, records: [], part: Family }] : [])];
  }
  override list(l: RelatedList) {
    const list = super.list(l);
    return list && l.object === 'account_person' ? { ...list, label: t('about.from_others', 'People from other accounts') } : list;
  }
}
