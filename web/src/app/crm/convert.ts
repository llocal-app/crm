import { Component, computed, effect, inject, input, signal, untracked, ViewEncapsulation } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Hit, refusal } from '../base/api';
import { Day } from '../base/form/day';
import { Dialog } from '../base/form/form';
import { ConvertOffer, Match, SalesApi } from '../sales-api';
import { Lookup } from '../base/form/input';
import { t } from '../base/i18n';
import { Glyph, Info, Tile } from '../base/marks/marks';
import type { Lead } from './record/lead';

const why: Record<string, string> = { domain: 'same domain', name: 'same name', email: 'same email', contact: 'named on the lead' };
type Made = Record<'account' | 'contact' | 'opportunity', { id: number; name: string } | null>;

/**
 * Convert a lead, in three parts down a rail: the account (one it looks like, a new one, or
 * another found by search), the contact (new, or one who is already here) and the
 * opportunity, or none. Convert is the one filled button; afterwards the dialog is the
 * records it made.
 *
 *   <app-convert [lead]="rec" [(open)]="converting" />
 */
@Component({
  selector: 'app-convert',
  encapsulation: ViewEncapsulation.None,
  styles: `
.cv-one{display:flex;align-items:center;gap:10px;min-height:42px;padding:6px 12px}
.cv-one>app-i{color:var(--accent-ink)}
.cv{display:grid;gap:var(--space-5)}
.cv-row{position:relative;display:grid;grid-template-columns:28px minmax(0,1fr);gap:var(--space-4)}
.cv-row::before{content:"";position:absolute;left:13.5px;top:34px;bottom:calc(-1 * var(--space-5) + 2px);width:1.5px;background:var(--rule-strong)}
.cv-row:last-child::before{display:none}
.cv-b{display:grid;gap:var(--space-2);min-width:0}
.cv-b h3{display:flex;align-items:center;gap:6px;min-height:28px}
.cv-b h3 .sw{margin-left:auto}
.cv-t{display:grid;flex:1;min-width:0}
.cv-find{padding:0;box-shadow:none}
.cv-find app-lookup{flex:1}
.cv-find .lk input{width:100%;min-height:42px;padding:8px 12px 8px 38px;border:1px solid var(--rule-strong);border-radius:var(--radius);background:var(--surface);font:inherit}
.cv-deal{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:8px}
.cv-deal .field:first-child{grid-column:1/-1}
.cv-made .rel-row:first-child{border-top:0}
.cv-made .rel-row{padding-inline:0}
.cv-ok{display:grid;place-items:center;width:28px;height:28px;border-radius:9px;background:var(--good);color:var(--surface)}
.cv-made .rel-row{animation:cv-land 360ms var(--ease-out) both;animation-delay:calc(var(--i) * 120ms)}
.cv-made .rel-row>div{display:grid}
.cv-tw{position:relative;display:block;flex:none;width:28px;height:28px}
.cv-tick{position:absolute;right:-5px;bottom:-5px;display:grid;place-items:center;width:16px;height:16px;border-radius:50%;background:var(--good);box-shadow:0 0 0 2px var(--surface);color:var(--surface);animation:cv-tick 240ms var(--ease-out) both;animation-delay:calc(var(--i) * 120ms + 220ms)}
.cv-tick .i{width:10px;height:10px}
/* One that was already here was joined, not made: the link in ink on grey, never the green tick. */
.cv-tick.old{background:var(--wash-strong);color:var(--ink-soft)}
@keyframes cv-land{from{opacity:0;translate:-24px 0}}
@keyframes cv-tick{from{scale:0}}
@media (prefers-reduced-motion:reduce){.cv-made .rel-row,.cv-tick{animation:none}}`,
  imports: [Day, Dialog, Glyph, Info, Lookup, RouterLink, Tile],
  template: `
    <!-- Converted, the form gives way to what it made: the dialog is as tall as that, never the form's height left blank. -->
    <app-dialog [open]="open()" [held]="!made()" (closed)="close()">
      <ng-container head>@if (made()) {<span class="cv-ok"><app-i m="done" [s]="16" [b]="true" /></span>} @else {<app-tile object="lead" />}<h2>{{ made() ? firstName() + ' is a contact now' : 'Convert ' + lead()['name'] }}</h2></ng-container>
      @if (made(); as m) {
        <div class="dialog-body cv-made">
          @for (k of kinds; track k; let i = $index) {
            @if (m[k]; as r) {
              @let old = joined(k);
              <a class="rel-row" [style.--i]="i" [routerLink]="['/o', k, r.id]" (click)="leave()"><span class="cv-tw"><app-tile [object]="k" /><i class="cv-tick" [class.old]="old"><app-i [m]="old ? 'link' : 'done'" [s]="12" [b]="true" /></i></span><div><span class="t">{{ r.name }}</span><span class="meta">{{ old ? t('convert.existing', 'Existing {object, lower}', { object: api.object(k)?.label }) : api.object(k)?.label }}</span></div><app-i m="go" [s]="14" [b]="true" /></a>
            }
          }
        </div>
        <footer class="dialog-foot"><a class="btn primary" [routerLink]="['/o', m.opportunity ? 'opportunity' : 'contact', (m.opportunity ?? m.contact)!.id]" (click)="leave()">Open the {{ m.opportunity ? 'opportunity' : 'contact' }}</a></footer>
      } @else if (offer(); as o) {
        <form class="dialog-form" (submit)="$event.preventDefault(); convert()">
          <div class="dialog-body cv">
            @if (error()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ error() }}</p>}
            <section class="cv-row" aria-labelledby="cv-a">
              <app-tile object="account" />
              <div class="cv-b">
                <h3 id="cv-a">Account</h3>
                <div class="cv-opts" role="radiogroup" aria-labelledby="cv-a">
                  @for (a of accounts(); track a.id) {
                    <label class="cv-opt" [class.on]="account() === a.id"><input type="radio" class="sr-only" name="account" [attr.aria-label]="a.name + ', Existing · ' + said(a)" [checked]="account() === a.id" (change)="account.set(a.id)" /><span class="radio" [class.on]="account() === a.id"></span><span class="cv-t"><b>{{ a.name }}</b><span class="meta">Existing · {{ said(a) }}</span></span></label>
                  }
                  <label class="cv-opt" [class.on]="account() === 0"><input type="radio" class="sr-only" name="account" [attr.aria-label]="o.account['name'] + ', New account'" [checked]="account() === 0" (change)="account.set(0)" /><span class="radio" [class.on]="account() === 0"></span><span class="cv-t"><b>{{ o.account['name'] }}</b><span class="meta">New account</span></span></label>
                  <div class="cv-opt cv-find"><app-lookup object="account" [id]="null" [name]="''" for="cv-other" (picked)="another($event)" /></div>
                </div>
              </div>
            </section>
            <section class="cv-row" aria-labelledby="cv-c">
              <app-tile object="contact" />
              <div class="cv-b">
                <h3 id="cv-c">Contact<app-info text="Either way, what was said and done with this lead goes with the contact." /></h3>
                @if (o.contacts.length) {
                  <div class="cv-opts" role="radiogroup" aria-labelledby="cv-c">
                    <label class="cv-opt" [class.on]="contact() === 0"><input type="radio" class="sr-only" name="contact" [attr.aria-label]="o.lead['name'] + ', New contact'" [checked]="contact() === 0" (change)="contact.set(0)" /><span class="radio" [class.on]="contact() === 0"></span><span class="cv-t"><b>{{ o.lead['name'] }}</b><span class="meta">New contact</span></span></label>
                    @for (c of o.contacts; track c.id) {
                      <label class="cv-opt" [class.on]="contact() === c.id"><input type="radio" class="sr-only" name="contact" [attr.aria-label]="c.name + ', Existing · ' + said(c)" [checked]="contact() === c.id" (change)="contact.set(c.id)" /><span class="radio" [class.on]="contact() === c.id"></span><span class="cv-t"><b>{{ c.name }}</b><span class="meta">Existing · {{ said(c) }}</span></span></label>
                    }
                  </div>
                } @else {
                  <p class="cv-one"><app-i m="done" [s]="18" [b]="true" /><span class="cv-t"><b>{{ o.lead['name'] }}</b><span class="meta">New contact</span></span></p>
                }
              </div>
            </section>
            @if (deals()) {
              <section class="cv-row" aria-labelledby="cv-o">
                <app-tile object="opportunity" />
                <div class="cv-b">
                  <h3 id="cv-o">Opportunity<button type="button" role="switch" class="sw" [class.on]="deal()" [attr.aria-checked]="deal()" aria-label="Make an opportunity" (click)="deal.set(!deal())"></button></h3>
                  @if (deal()) {
                    <div class="cv-deal">
                      <div class="field"><label for="cv-n">Name</label><input id="cv-n" [value]="name()" #n (input)="name.set(n.value)" [class.invalid]="!!errors()['name']" /></div>
                      <div class="field"><label for="cv-m">{{ t('convert.amount_in', 'Amount ({symbol})', { symbol }) }}</label><input id="cv-m" inputmode="decimal" [placeholder]="symbol" [value]="amount()" #m (input)="amount.set(m.value)" /></div>
                      <div class="field"><label for="cv-d">Close</label><app-day for="cv-d" [value]="closes()" (changed)="closes.set($event ?? '')" /></div>
                    </div>
                    @if (errors()['name'] || errors()['amount'] || errors()['close_date']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
                  }
                </div>
              </section>
            }
          </div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="kind().converting.set(false)">Cancel</button><button class="btn primary" [disabled]="busy()">Convert</button></footer>
        </form>
      } @else {
        <div class="dialog-body cv" role="status" aria-label="Loading">
          @for (w of [70, 55, 62]; track w) {<div class="cv-row"><span class="skel sq round"></span><div class="cv-b"><span class="skel" [style.width.%]="30"></span><span class="skel tall" [style.width.%]="w"></span></div></div>}
        </div>
      }
    </app-dialog>
  `,
})
export class Convert {
  readonly kind = input.required<Lead>();
  protected readonly lead = computed(() => this.kind().page.rec()!);
  protected readonly open = computed(() => this.kind().converting());
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  private readonly router = inject(Router);
  private left = false;
  protected readonly kinds = ['account', 'contact', 'opportunity'] as const;
  protected readonly t = t;
  protected readonly firstName = computed(() => String(this.lead()['first_name'] ?? this.lead()['name'] ?? '').split(' ')[0]);
  protected readonly symbol = this.api.money(0).replace(/[\d.,\s]/g, '');

  protected readonly offer = signal<ConvertOffer | undefined>(undefined);
  protected readonly made = signal<Made | undefined>(undefined);
  /** The account it joins: one already here by its id, or 0 for a new one. */
  protected readonly account = signal(0);
  protected readonly contact = signal(0);
  protected readonly deal = signal(true);
  protected readonly name = signal('');
  protected readonly amount = signal('');
  protected readonly closes = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly errors = signal<Record<string, string>>({});
  private readonly found = signal<Match[]>([]);
  protected readonly accounts = computed(() => [...(this.offer()?.accounts ?? []), ...this.found()]);
  protected readonly deals = computed(() => !!this.api.object('opportunity')?.may.create);

  constructor() {
    effect(() => {
      if (!this.open()) return;
      const id = this.lead()['id'] as number;
      untracked(async () => {
        this.left = false;
        this.offer.set(undefined); this.made.set(undefined); this.found.set([]); this.error.set(''); this.errors.set({});
        const o = await this.sales.convertOffer(id);
        this.offer.set(o);
        this.account.set(o.accounts[0]?.id ?? 0);
        this.contact.set(0);
        this.deal.set(this.deals());
        this.name.set(String(o.opportunity['name'] ?? '').replace(/: $/, ''));
        this.amount.set('');
        this.closes.set(o.opportunity['close_date'] ?? '');
      });
    });
  }

  protected said(m: Match) { return why[m.why] ?? m.why; }
  /** Whether the record the lead went to was already here: picked, not made. */
  protected joined(k: (typeof this.kinds)[number]) { return k === 'account' ? this.account() !== 0 : k === 'contact' && this.contact() !== 0; }

  protected another(hit: Hit | null) {
    if (!hit) return;
    if (!this.accounts().some(a => a.id === hit.id)) this.found.update(all => [...all, { id: hit.id, object: 'account', name: hit.name, why: 'found by search' }]);
    this.account.set(hit.id);
  }

  protected leave() {
    this.left = true;
    this.kind().converting.set(false);
  }

  /** Put away once converted, it leaves for the contact the lead became: the lead's own page is no more. */
  protected close() {
    const contact = this.made()?.contact;
    this.kind().converting.set(false);
    if (contact && !this.left) this.router.navigate(['/o', 'contact', contact.id], { replaceUrl: true });
  }

  protected async convert() {
    const typed = this.amount().trim(), amount = Number(typed.replace(/[^\d.-]/g, ''));
    this.busy.set(true);
    this.error.set(''); this.errors.set({});
    try {
      this.made.set(await this.sales.convert(this.lead()['id'], {
        ...(this.account() ? { account_id: this.account() } : {}),
        ...(this.contact() ? { contact_id: this.contact() } : {}),
        ...(this.deal() && this.deals() ? { opportunity: { name: this.name().trim(), ...(typed && !Number.isNaN(amount) ? { amount: this.api.toMinor(amount) } : {}), ...(this.closes() ? { close_date: this.closes() } : {}) } } : {}),
      }));
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) errors[line.field] = errors[line.field] ? `${errors[line.field]} ${line.text}` : line.text;
      this.errors.set(errors);
      this.error.set(Object.entries(errors).filter(([k]) => !['name', 'amount', 'close_date'].includes(k)).map(([, v]) => v).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
