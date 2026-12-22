import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../base/api';
import { SalesApi } from '../sales-api';
import { t } from '../base/i18n';
import { Toasts, quote } from '../ui';
import { num } from '../base/format';
import { Add, Count, Glyph, Hidden } from '../base/marks/marks';
import { Pop } from '../base/marks/pop';
import { Shell } from '../base/shell/shell';

/** A line as it is being typed: what the person has in its boxes, before it is saved. */
interface Typed { quantity?: string; discount?: string }

/**
 * An opportunity's products, or a quote's lines: each line's quantity and discount typed where
 * it stands, its total and the sum kept right with every key, saved when the box is left.
 * Add products picks from the price book the deal is priced from (the standard one until it
 * has one), each at the book's price; a line typed by hand is the last choice.
 *
 *   <app-lines object="opportunity" [id]="rec['id']" [book]="rec['price_book_id']" [may]="true" (changed)="reload()" />
 */
@Component({
  selector: 'app-lines',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Count, Glyph, Hidden, Pop, RouterLink],
  styles: `
.ln-r{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:center;gap:4px 10px;padding:10px var(--pad);border-top:1px solid var(--rule)}
.ln-r .t{min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:var(--weight-strong);color:var(--ink)}
.ln-r .sum{font-variant-numeric:tabular-nums;font-weight:var(--weight-strong);text-align:end}
.ln-r .sum s{display:block;color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-medium)}
.ln-q{grid-column:1 / -1;display:flex;align-items:center;flex-wrap:wrap;gap:6px 8px;color:var(--ink-soft);font-size:var(--m);font-variant-numeric:tabular-nums}
.ln-q input{width:64px;min-height:36px;padding:0 8px;border:1px solid var(--rule-strong,var(--rule));border-radius:10px;background:var(--surface);font:inherit;font-size:var(--b, 14px);text-align:end;color:var(--ink)}
.ln-q input.pc{width:52px}
.ln-q label{display:inline-flex;align-items:center;gap:6px}
.ln-q .grow{flex:1}
.ln-x{width:36px;height:36px;display:grid;place-items:center;border-radius:10px;color:var(--ink-mute)}
@media (hover:hover){.ln-x{opacity:0}.ln-r:hover .ln-x,.ln-x:focus-visible{opacity:1}.ln-x:hover{background:var(--wash);color:var(--ink)}}
.ln-f{display:flex;align-items:center;justify-content:space-between;gap:10px;min-height:48px;padding:0 var(--pad);border-top:1px solid var(--rule);font-weight:var(--weight-strong);background:var(--surface);border-end-start-radius:inherit;border-end-end-radius:inherit}
.ln-f b{font-variant-numeric:tabular-nums;font-size:var(--h3,17px)}
.ln-s{display:grid;grid-template-columns:1fr auto;gap:4px 10px;padding:10px var(--pad) 6px;border-top:1px solid var(--rule);color:var(--ink-soft);font-variant-numeric:tabular-nums}
.ln-s dt,.ln-s dd{margin:0}.ln-s dd{text-align:end}
.ln-s+.ln-f{border-top:1px solid var(--rule)}
.ln-off{min-height:36px;padding:0 10px;border-radius:10px;color:var(--ink-mute);font-size:var(--m)}
.ln-disc{display:inline-flex;align-items:center;gap:4px;border:1px dashed var(--rule-strong)}
.ln-tax{display:inline-flex;align-items:center;gap:4px;border:1px solid var(--rule-strong)}
@media (hover:hover){.ln-off:hover{background:var(--wash);color:var(--ink)}}
.ln-d{color:var(--good)}
.ln-off.on{opacity:1;color:var(--ink);background:var(--wash)}
/* At rest a line reads as a receipt does: 1 × $39,800, with where its discount goes. Its boxes show their edges under the pointer or the caret. */
@media (hover:hover){
  .ln-q input{field-sizing:content;min-width:2ch;width:auto;border-color:transparent;background:none;padding-inline:0;text-align:start}
  .ln-r:hover .ln-q input,.ln-q input:focus{width:64px;padding-inline:8px;border-color:var(--rule-strong);background:var(--surface);text-align:end}
  .ln-r:hover .ln-q input.pc,.ln-q input.pc:focus{width:52px}
  .ln-off:not(.ln-disc):not(.ln-tax){opacity:0}.ln-r:hover .ln-off,.ln-off:focus-visible{opacity:1}
}
.ln-terms{border-top:1px solid var(--rule);padding:0 10px 0 var(--pad)}
.ln-terms summary{display:flex;align-items:center;gap:8px;min-height:44px;cursor:pointer;list-style:none;color:var(--ink-soft);font-weight:var(--weight-strong)}
.ln-terms summary::-webkit-details-marker{display:none}
.ln-terms p{margin:0 0 12px;white-space:pre-wrap;color:var(--ink-soft);font-size:var(--m);line-height:1.55}

.ln-none{display:flex;padding:6px var(--pad) 14px}
.ln-pick{display:grid;gap:8px;width:min(340px,100%)}
.ln-pick input[type=search]{width:100%}
.ln-pick ul{display:grid;max-height:320px;overflow:auto;margin:0;padding:0;list-style:none}
.ln-pick li button{display:flex;align-items:center;gap:10px;width:100%;min-height:44px;padding:0 10px;border-radius:10px;text-align:start}
.ln-pick li button:hover,.ln-pick li button:focus-visible{background:var(--wash)}
.ln-pick li .t{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.ln-pick li .p{color:var(--ink-soft);font-variant-numeric:tabular-nums}
.ln-pick .meta{padding:4px 10px}
`,
  template: `
    <section class="card ln" [attr.aria-label]="title()">
      <div class="card-h"><h2>{{ title() }}@if (lines().length) {<app-count [n]="lines().length" />}</h2>
        @if (can() && lines().length) {<button type="button" class="btn quiet sm icon" #ab [attr.aria-label]="'Add products'" title="Add products" aria-haspopup="dialog" (click)="pick(ab)"><app-i m="add" /></button>}
      </div>
      @if (state() === 'loading') {
        <div class="ln-r" role="status" aria-label="Loading"><span class="skel" style="width:60%"></span><span class="skel" style="width:48px"></span></div>
      } @else if (state() === 'failed') {
        <div class="ln-none"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />The lines didn’t load. Try again</button></div>
      } @else {
        @for (l of lines(); track l['id']) {
          @let t = typed()[l['id']];
          <div class="ln-r">
            <a class="t" [routerLink]="['/o', lineObject(), l['id']]" [title]="l['name']">{{ l['name'] }}</a>
            <span class="sum">@if (hidden()) {<app-hidden />} @else {@if (cut(l)) {<s>{{ money(subtotal(l)) }}</s>}{{ money(total(l)) }}}</span>
            <div class="ln-q">
              @if (can()) {
                <label><input inputmode="decimal" [value]="t?.quantity ?? num(l['quantity'])" [attr.aria-label]="'Quantity of ' + l['name']" (input)="type(l, 'quantity', $any($event.target).value)" (keydown.enter)="$any($event.target).blur()" (blur)="save(l)" /></label>
              } @else {<span>{{ num(l['quantity']) }}</span>}
              @if (!hidden()) {<span>× {{ money(l['unit_price']) }}</span>}
              <span class="grow"></span>
              @if (can()) {
                @if (l['discount_percent'] || t?.discount !== undefined) {
                  <label class="ln-d"><input class="pc" inputmode="decimal" [value]="t?.discount ?? num(l['discount_percent'] ?? 0)" [attr.aria-label]="tr('lines.discount_on', 'Discount on {name}, in percent', { name: l['name'] })" (input)="type(l, 'discount', $any($event.target).value)" (keydown.enter)="$any($event.target).blur()" (blur)="save(l)" />{{ tr('lines.pct_off', '% off') }}</label>
                } @else {
                  <button type="button" class="ln-off ln-disc" [attr.aria-label]="tr('lines.add_discount', 'Add a discount to {name}', { name: l['name'] })" (click)="offer(l, $event)">{{ tr('lines.pct_off', '% off') }}</button>
                }
                @if (rate() && !exempt()) {
                  <!-- What the line is, in words: taxed, or not; a press turns it the other way. -->
                  <button type="button" class="ln-off ln-tax" [class.on]="l['is_tax_exempt']" [attr.aria-pressed]="!l['is_tax_exempt']" [attr.aria-label]="tr('lines.taxed_on', 'Tax on {name}', { name: l['name'] })" [title]="l['is_tax_exempt'] ? tr('lines.tax_it', 'Press to tax this line') : tr('lines.untax_it', 'Press to take this line out of the tax')" (click)="untax(l)"><app-i [m]="l['is_tax_exempt'] ? 'checkbox' : 'done'" [s]="14" />{{ l['is_tax_exempt'] ? tr('lines.not_taxed', 'Not taxed') : tr('lines.taxed', 'Taxed') }}</button>
                }
                <button type="button" class="ln-x" [attr.aria-label]="'Remove ' + l['name']" (click)="remove(l)"><app-i m="remove" [s]="14" [b]="true" /></button>
              } @else {
                @if (l['discount_percent']) {<span class="ln-d">{{ tr('lines.off', '{p}% off', { p: num(l['discount_percent']) }) }}</span>}
                @if (rate() && !exempt() && l['is_tax_exempt']) {<span class="ln-off on">{{ tr('lines.not_taxed', 'Not taxed') }}</span>}
              }
            </div>
          </div>
        } @empty {
          <div class="ln-none">@if (can()) {<button type="button" class="addb" #eb aria-haspopup="dialog" (click)="pick(eb)"><app-add>Add products</app-add></button>} @else {<span class="meta">No products yet</span>}</div>
        }
        @if (lines().length && !hidden()) {
          @if (object() === 'quote' && (rate() || extra()['tax'] || extra()['shipping'])) {
            <dl class="ln-s"><dt>{{ tr('lines.subtotal', 'Subtotal') }}</dt><dd>{{ money(sum()) }}</dd>
              @if (exempt()) {<dt>{{ tr('lines.tax', 'Tax') }}</dt><dd>{{ tr('lines.exempt', 'Exempt') }}</dd>}
              @else if (rate()) {<dt>{{ tr('lines.tax_at', 'Tax at {p}%', { p: num(extra()['tax_rate'] || rate()) }) }}</dt><dd>{{ money(extra()['tax']) }}</dd>}
              @else if (extra()['tax']) {<dt>{{ tr('lines.tax', 'Tax') }}</dt><dd>{{ money(extra()['tax']) }}</dd>}
              @if (extra()['shipping']) {<dt>{{ tr('lines.shipping', 'Shipping') }}</dt><dd>{{ money(extra()['shipping']) }}</dd>}
            </dl>
          }
          <div class="ln-f"><span>{{ tr('lines.total', 'Total') }}</span><b>{{ money(sum() + (extra()['tax'] ?? 0) + (extra()['shipping'] ?? 0)) }}</b></div>
        }
        @if (extra()['terms']) {<details class="ln-terms"><summary><app-i m="note" [s]="16" />{{ tr('lines.terms', 'Terms') }}<app-i m="opens" [s]="12" [b]="true" /></summary><p>{{ extra()['terms'] }}</p></details>}
      }
    </section>
    <app-pop #picker look="pop" [label]="'Add products'">
      @if (picker.open()) {
        <div class="ln-pick">
          <input type="search" placeholder="Find a product" aria-label="Find a product" autofocus (input)="find.set($any($event.target).value)" />
          @if (entries() === undefined) {
            <p class="meta" role="status">Loading the price book…</p>
          } @else {
            <ul>
              @for (e of found(); track e['id']) {
                <li><button type="button" (click)="add(e)"><app-i m="product" [s]="16" /><span class="t">{{ e['product_id.name'] }}</span>@if (!hidden()) {<span class="p">{{ money(e['unit_price']) }}</span>}</button></li>
              } @empty {
                <li class="meta">{{ entries()!.length ? 'Nothing by that name in ' + bookName() : bookName() + ' has no products yet' }}</li>
              }
              <li><button type="button" (click)="byHand()"><app-i m="edit" [s]="16" /><span class="t">A line typed by hand</span></button></li>
            </ul>
          }
        </div>
      }
    </app-pop>
  `,
})
export class Lines {
  readonly object = input.required<'opportunity' | 'quote'>();
  readonly id = input.required<number>();
  readonly may = input(false);
  /** Counts up when the record was read again: the lines are read again too. */
  readonly tick = input(0);
  /** A line was added, changed or removed: what follows them (an amount, a total) is read again. */
  readonly changed = output();
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  private readonly shell = inject(Shell);
  private readonly toasts = inject(Toasts);
  protected readonly num = num;
  protected readonly tr = t;
  /** A quote's tax, shipping and terms, read beside its lines: what its total adds and what it says. */
  protected readonly extra = signal<Rec>({});
  /** An accepted quote's lines are what was agreed: they are read, not changed. */
  protected readonly can = computed(() => this.may() && this.extra()['status'] !== 'Accepted');
  /** The company's sales tax on a quote, and whether its customer is exempt from it. */
  protected readonly rate = computed(() => (this.object() === 'quote' ? (this.api.cat()?.company.tax_rate ?? 0) : 0));
  protected readonly exempt = computed(() => !!this.rate() && !!this.extra()['opportunity_id.account_id.is_tax_exempt']);
  private readonly picker = viewChild.required<Pop>('picker');
  /** The deal a quote's lines belong to, for a line typed by hand. */
  private deal: Rec = {};

  /** A quote's money is exact, to the cent where it has cents; a deal's products read as money everywhere does. */
  protected money(minor: number) { return this.api.money(minor, this.object() === 'quote'); }
  protected readonly lineObject = computed(() => `${this.object()}_line_item`);
  protected readonly title = computed(() => (this.object() === 'quote' ? 'Lines' : 'Products'));
  protected readonly hidden = computed(() => !!this.api.object(this.lineObject())?.hidden.includes('total'));
  protected readonly state = signal<'loading' | 'failed' | 'ready'>('loading');
  protected readonly lines = signal<Rec[]>([]);
  protected readonly typed = signal<Record<number, Typed>>({});
  protected readonly entries = signal<Rec[] | undefined>(undefined);
  protected readonly bookName = signal('The price book');
  protected readonly find = signal('');
  protected readonly found = computed(() => (this.entries() ?? []).filter(e => String(e['product_id.name'] ?? '').toLowerCase().includes(this.find().trim().toLowerCase())));

  constructor() {
    effect(() => {
      this.object(); this.id(); this.tick();
      untracked(() => this.load());
    });
  }

  protected async load() {
    try {
      const page = await this.api.list(this.lineObject(), { filters: [{ field: this.object() + '_id', op: '=', value: this.id() }], fields: ['name', 'quantity', 'unit_price', 'discount_percent', 'subtotal', 'total', 'is_tax_exempt'], sort: ['position'], limit: 200 });
      if (this.object() === 'quote') this.extra.set(await this.api.get('quote', this.id(), ['tax', 'tax_rate', 'shipping', 'terms', 'status', 'opportunity_id.account_id.is_tax_exempt']));
      this.lines.set(page.records);
      this.state.set('ready');
    } catch {
      if (!this.lines().length) this.state.set('failed');
    }
  }

  /** What a box holds, as a number; what is not one is the line's own value. */
  private value(l: Rec, k: keyof Typed) {
    const t = this.typed()[l['id']]?.[k], n = t === undefined || t.trim() === '' ? NaN : Number(t.replace(',', '.'));
    return Number.isFinite(n) ? n : k === 'quantity' ? l['quantity'] : (l['discount_percent'] ?? 0);
  }
  protected subtotal(l: Rec) { return Math.round(this.value(l, 'quantity') * l['unit_price']); }
  protected total(l: Rec) { return Math.round((this.subtotal(l) * (100 - this.value(l, 'discount'))) / 100); }
  protected cut(l: Rec) { return this.value(l, 'discount') > 0; }
  protected readonly sum = computed(() => (this.typed(), this.lines().reduce((n, l) => n + this.total(l), 0)));
  /** What the lines add up to with every key, once there are any: a deal's head shows the same figure as its Products card, always. */
  readonly total$ = output<number | undefined>({ alias: 'total' });
  private readonly told = effect(() => { const n = this.state() === 'ready' && this.lines().length ? this.sum() : undefined; untracked(() => this.total$.emit(n)); });

  /** A discount is offered as a press until there is one: its box opens there, ready to type. */
  protected offer(l: Rec, e: Event) {
    this.type(l, 'discount', '');
    const row = (e.currentTarget as HTMLElement).closest('.ln-q');
    setTimeout(() => row?.querySelector<HTMLInputElement>('input.pc')?.focus());
  }

  protected type(l: Rec, k: keyof Typed, v: string) {
    this.typed.update(t => ({ ...t, [l['id']]: { ...t[l['id']], [k]: v } }));
  }

  protected async save(l: Rec) {
    const t = this.typed()[l['id']];
    if (!t) return;
    const quantity = this.value(l, 'quantity'), discount = this.value(l, 'discount'), values: Rec = {}, was: Rec = {};
    if (quantity !== l['quantity']) { values['quantity'] = quantity; was['quantity'] = l['quantity']; }
    if (discount !== (l['discount_percent'] ?? 0)) { values['discount_percent'] = discount; was['discount_percent'] = l['discount_percent']; }
    if (!Object.keys(values).length) return this.forget(l, t);
    try {
      const saved = await this.api.change(this.lineObject(), l['id'], values, was);
      this.lines.update(all => all.map(x => (x['id'] === l['id'] ? { ...x, ...saved } : x)));
      this.forget(l, t);
      this.changed.emit();
    } catch (e) {
      this.forget(l, t);
      this.toasts.show(refusal(e).lines.map(x => x.text).join(' '));
    }
  }
  /** What was typed is forgotten once saved, unless more was typed meanwhile. */
  private forget(l: Rec, sent: Typed) {
    this.typed.update(t => {
      const now = { ...t[l['id']] };
      for (const k of ['quantity', 'discount'] as const) if (now[k] === sent[k]) delete now[k];
      return { ...t, [l['id']]: now };
    });
  }

  /** A line taxed, or not: the quote's tax follows on the server, and is read again. */
  protected async untax(l: Rec) {
    try {
      await this.api.change(this.lineObject(), l['id'], { is_tax_exempt: !l['is_tax_exempt'] }, { is_tax_exempt: l['is_tax_exempt'] });
      await this.load();
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(x => x.text).join(' '));
    }
  }

  protected remove(l: Rec) {
    this.lines.update(all => all.filter(x => x['id'] !== l['id']));
    this.toasts.show(`Removed ${quote(l['name'])}`, {
      undo: () => this.load(),
      commit: async () => {
        try { await this.api.remove(this.lineObject(), l['id']); this.changed.emit(); } catch (e) { this.toasts.show(refusal(e).lines[0].text); this.load(); }
      },
    });
  }

  /** The price book's products, read when the picker opens: the deal's own book, or the standard one. */
  protected async pick(from: HTMLElement) {
    const pop = this.picker();
    this.find.set('');
    pop.toggle(from);
    if (this.entries()) return;
    try {
      const deal = (this.deal = this.object() === 'quote' ? await this.api.get('quote', this.id(), ['opportunity_id', 'opportunity_id.price_book_id', 'opportunity_id.price_book_id.name']) : await this.api.get('opportunity', this.id(), ['price_book_id']));
      let book = (this.object() === 'quote' ? deal['opportunity_id.price_book_id'] : deal['price_book_id']) as number | null, name = (this.object() === 'quote' ? deal['opportunity_id.price_book_id.name'] : deal['price_book_id.name']) as string | null;
      if (book == null) {
        const standard = (await this.api.list('price_book', { filters: [{ field: 'is_standard', op: '=', value: true }], fields: ['name'], limit: 1 })).records[0];
        book = standard?.['id'] ?? null;
        name = standard?.['name'] ?? null;
      }
      if (name) this.bookName.set(name);
      this.entries.set(book == null ? [] : (await this.api.list('price_book_entry', { filters: [{ field: 'price_book_id', op: '=', value: book }, { field: 'is_active', op: '=', value: true }], fields: ['product_id', 'unit_price'], limit: 200 })).records);
    } catch (e) {
      pop.close();
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected async add(e: Rec) {
    this.picker().close();
    try {
      // A deal's first product makes its amount: what it was is said beside what it is now, and Undo puts it back.
      const typed = this.object() === 'opportunity' && !this.lines().length ? (await this.api.get('opportunity', this.id(), ['amount']))['amount'] as number | null : null;
      const had = new Set(this.lines().map(l => l['id']));
      await this.sales.addLines(this.object(), this.id(), [{ entry_id: e['id'] }]);
      await this.load();
      this.changed.emit();
      if (typed != null && typed !== this.sum()) {
        const added = this.lines().filter(l => !had.has(l['id'])).map(l => l['id'] as number);
        this.toasts.show(t('lines.amount_now', 'The amount is now {now}, the total of its products. It was {was}.', { now: this.money(this.sum()), was: this.money(typed) }), {
          undo: async () => {
            try {
              await Promise.all(added.map(id => this.api.remove(this.lineObject(), id)));
              await this.api.change('opportunity', this.id(), { amount: typed }, {});
            } catch (e) {
              this.toasts.show(refusal(e).lines.map(x => x.text).join(' '));
            }
            await this.load();
            this.changed.emit();
          },
        });
      }
    } catch (err) {
      this.toasts.show(refusal(err).lines.map(x => x.text).join(' '));
    }
  }

  protected byHand() {
    this.picker().close();
    const deal = this.object() === 'quote' ? { opportunity_id: this.deal['opportunity_id'], 'opportunity_id.name': this.deal['opportunity_id.name'], 'opportunity_id.object': 'opportunity', quote_id: this.id() } : { opportunity_id: this.id() };
    this.shell.new(this.lineObject(), deal, true);
  }
}
