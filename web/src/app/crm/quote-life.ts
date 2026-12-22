import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Api, Rec, refusal } from '../base/api';
import { QuoteLife as Life, SalesApi } from '../sales-api';
import { t } from '../base/i18n';
import { Toasts } from '../ui';
import { daysTo, today, when } from '../base/format';
import { MailComposer } from './mail';
import { Glyph, Info, Meaning } from '../base/marks/marks';
import { Pop } from '../base/marks/pop';

/** The one act a quote offers now, for the record's head and a phone's pinned bar. */
export interface QuoteAct { key: string; word: string; glyph?: Meaning; run: (from: HTMLElement) => void; filled: boolean }

interface Step { key: string; name: string; at?: string; state: 'done' | 'now' | 'next'; end?: 'good' | 'bad' | 'ran' }

/**
 * A quote's life, in its record's head: Draft, Sent, Viewed, then Accepted, Declined or
 * Expired, each step with its day; what the customer did said once under it; and the one act
 * that moves it on, which the head draws: Send while a draft (or changed since it was sent),
 * the link once sent, Mark won once accepted. Send opens the mail that carries it, with the link
 * to copy beside it; the link's own panel copies it, withdraws it, or mails it again.
 *
 *   <app-quote-life [rec]="r" [may]="mayChange()" [tick]="tick()" (act)="quoteAct.set($event)" (lines)="tab.set('details')" />
 */
@Component({
  selector: 'app-quote-life',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, MailComposer, NgTemplateOutlet, Pop],
  styleUrl: './quote-life.css',
  template: `
    <div class="ql">
      <ol class="pth" [attr.aria-label]="t('quote_life.life', 'Where the quote is')">
        @for (s of steps(); track s.key) {
          <li class="ps" [class.done]="s.state === 'done'" [class.now]="s.state === 'now' && !s.end" [class.good]="s.end === 'good' && s.state === 'now'" [class.bad]="s.end === 'bad' && s.state === 'now'" [class.ran]="s.end === 'ran' && s.state === 'now'" [attr.aria-current]="s.state === 'now' ? 'step' : null">
            <b>@if (s.state === 'done' || s.end === 'good' && s.state === 'now') {<app-i m="done" [s]="14" [b]="true" />}{{ s.name }}</b>@if (s.at) {<small>{{ s.at }}</small>}
          </li>
        }
      </ol>
      @if (answer(); as a) {
        @if (a.answer === 'accepted') {
          <div class="ql-note good" role="status"><app-i m="done" [s]="18" /><span class="grow">{{ t('quote_life.accepted_by_on', 'Accepted by {name}, {when}', { name: a.answered_by ?? '', when: when(a.answered_at) }) }}</span>
            @if (a.answered_from) {<app-info [text]="t('quote_life.accepted_from', 'Typed their name and accepted on the quote’s page, from {address}.', { address: a.answered_from })" />}
          </div>
        } @else {
          <div class="ql-note" role="status"><app-i m="close" [s]="18" /><span class="grow">{{ t('quote_life.declined_when', 'Declined {when}', { when: when(a.answered_at) }) }}</span>@if (a.reason) {<app-info [text]="a.reason" />}</div>
        }
      } @else if (life()?.changed && sent()) {
        <div class="ql-note warn" role="status"><app-i m="edit" [s]="18" /><span class="grow">{{ t('quote_life.changed', 'Changed since it was sent. Send it again so it can be accepted.') }}</span></div>
      } @else if (sent()?.withdrawn_at) {
        <div class="ql-note" role="status"><app-i m="undo" [s]="18" /><span class="grow">{{ t('quote_life.withdrawn_when', 'Withdrawn {when}', { when: when(sent()!.withdrawn_at) }) }}</span></div>
      }
      @if (sent(); as v) {
        @if (v.views || v.questions || (life()?.versions?.length ?? 0) > 1) {
          <p class="ql-facts">
            @if (v.views) {<span><app-i m="web" [s]="14" />@if (v.viewed_at) {{{ t('quote_life.views', '{n, plural, one {Opened once} other {Opened # times}}', { n: v.views }) }}} @else {{{ t('quote_life.views_late', '{n, plural, one {Opened once, after it ran out} other {Opened # times, after it ran out}}', { n: v.views }) }}}</span>}
            @if (v.questions) {<span><app-i m="ask" [s]="14" />{{ t('quote_life.questions', '{n, plural, one {# question} other {# questions}}', { n: v.questions }) }}</span>}
            @if ((life()?.versions?.length ?? 0) > 1) {<span><app-i m="history" [s]="14" />{{ t('quote_life.version', 'Version {n}', { n: v.n }) }}</span>}
          </p>
        }
      }
      @if (gap(); as g) {
        <div class="ql-note" role="status"><app-i m="doc" [s]="18" /><span class="grow">{{ t('quote_life.deal_differs', 'The deal says {deal}; this quote comes to {quote} before tax and shipping, which is what a deal’s amount counts.', { deal: api.money(g.deal), quote: api.money(g.quote) }) }}</span>
          @if (g.may) {<button type="button" class="btn sm" (click)="match(g.quote)">{{ t('quote_life.deal_match', 'Make the deal {amount}', { amount: api.money(g.quote) }) }}</button>}
        </div>
      }
      @if (sent() && !sent()!.withdrawn_at && !life()?.changed) {<p class="ql-see"><button type="button" class="btn quiet sm" (click)="see()"><app-i m="out" [s]="16" />{{ t('quote_life.see_as_customer', 'See it as the customer') }}</button></p>}
      @if (inline()) {<div class="ql-inline"><ng-container *ngTemplateOutlet="sendT" /></div>}
      <button type="button" class="ql-sum" (click)="lines.emit()"><span>{{ t('quote_life.lines_count', '{n, plural, one {# line} other {# lines}}', { n: count() }) }}</span><span class="grow"></span>@if (total() != null) {<b>{{ api.money(total()!, true) }}</b>}<app-i m="go" [s]="14" [b]="true" /></button>
    </div>
    <app-pop #sender look="pop" align="right" [label]="t('quote_life.send', 'Send')">
      @if (sender.open()) {<ng-container *ngTemplateOutlet="sendT" />}
    </app-pop>
    <ng-template #sendT>
      @if (writing()) {
        <!-- Send writes the mail that carries the quote: on its opportunity, to its contact, its PDF attached and its link put in as it goes. -->
        <div class="ql-send ql-mail">
          <div class="cmpf cmpf-mail"><app-mail [object]="on().object" [id]="on().id" [people]="people()" [quote]="rec()['id']" (done)="mailed()" (closed)="shut()" /></div>
          <p class="ql-or"><button type="button" class="btn quiet sm" (click)="copy()"><app-i m="link" [s]="16" />{{ t('quote_life.copy_instead', 'Copy the customer’s link instead') }}</button></p>
        </div>
      } @else {
        <div class="ql-send">
          <div class="to"><span class="meta">{{ t('quote_life.to', 'To') }}</span><b>{{ rec()['contact_id.name'] ?? rec()['billing_name'] ?? '' }}</b>@if (rec()['email']) {<small>{{ rec()['email'] }}</small>} @else if (!rec()['contact_id']) {<small>{{ t('quote_life.no_contact', 'No contact named: whoever has the link can answer') }}</small>}</div>
          <p class="meta">{{ t('quote_life.send_how', 'Copy the link into your mail. They open it, ask, and accept or decline there.') }}</p>
          <div class="row">
            @if (sent() && !sent()!.withdrawn_at && !answer()) {<button type="button" class="btn quiet sm" (click)="withdraw()">{{ t('quote_life.withdraw', 'Withdraw') }}</button>}
            <button type="button" class="btn sm" (click)="writing.set(true)"><app-i m="mail" [s]="16" />{{ t('quote_life.mail_again', 'Email it again') }}</button>
            <button type="button" class="btn primary sm" (click)="copy()"><app-i m="link" [s]="16" />{{ t('quote_life.copy_link', 'Copy the customer’s link') }}</button>
          </div>
        </div>
      }
    </ng-template>
  `,
})
export class QuoteLifeOf {
  readonly rec = input.required<Rec>();
  readonly may = input(false);
  readonly tick = input(0);
  /** The act the quote offers now; undefined when it waits on nothing the person can do. */
  readonly act = output<QuoteAct | undefined>();
  /** The phone's line of lines and total was pressed: its lines are in Details. */
  readonly lines = output();
  /** The quote itself changed here (a new Good until): the record is read again. */
  readonly changed = output();
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly when = when;
  private readonly sender = viewChild.required<Pop>('sender');
  /** On a computer, Send opens under the path, never over it; on a phone, a sheet. */
  protected readonly inline = signal(false);
  private readonly phone = this.api.browser && matchMedia('(max-width: 639.98px)').matches;
  /** The mail is being written: Send's own panel, or "Email it again" pressed in the link's. */
  protected readonly writing = signal(false);
  private open(from: HTMLElement, write: boolean) {
    this.writing.set(write);
    if (this.phone) this.sender().toggle(from);
    else this.inline.update(v => !v);
  }
  protected shut() {
    this.sender().close();
    this.inline.set(false);
  }
  /** Where the mail is written: the quote's opportunity, or the quote when it has none; and to whom, its contact. */
  protected readonly on = computed(() => {
    const deal = this.rec()['opportunity_id'] as number | null;
    return deal ? { object: 'opportunity', id: deal } : { object: 'quote', id: this.rec()['id'] as number };
  });
  protected readonly people = computed(() => (this.rec()['contact_id'] ? [{ id: this.rec()['contact_id'] as number, name: (this.rec()['contact_id.name'] as string) ?? '' }] : []));
  /** The mail is written, and with it the quote shared: it is read again, Sent. The composer says when the mail goes. */
  protected async mailed() {
    this.shut();
    await this.load(this.rec()['id'] as number);
  }

  protected readonly life = signal<Life | undefined>(undefined);
  protected readonly count = signal(0);
  private readonly deal = signal<Rec | undefined>(undefined);
  /** The newest version shared, if any. */
  protected readonly sent = computed(() => this.life()?.versions[0]);
  protected readonly answer = computed(() => this.life()?.versions.find(v => v.answer));
  protected readonly total = computed(() => {
    const r = this.rec();
    return r['total'] == null ? null : (r['total'] as number) + ((r['tax'] as number) ?? 0) + ((r['shipping'] as number) ?? 0);
  });
  /**
   * Once sent, a quote whose amount before tax is not its open deal's says so beside the two,
   * with the deal brought in line in one press where its amount is typed, not its products' sum.
   */
  protected readonly gap = computed(() => {
    const d = this.deal(), q = this.rec()['total'] as number | null, o = this.api.object('opportunity');
    if (!d || d['is_closed'] || q == null || !this.sent() || d['amount'] === q) return undefined;
    return { deal: (d['amount'] as number) ?? 0, quote: q, may: !!o && this.api.editable(o, this.api.field('opportunity', 'amount')!, d) };
  });
  private readonly expired = computed(() => !!this.rec()['expiration_date'] && daysTo(this.rec()['expiration_date']) < 0);

  protected readonly steps = computed<Step[]>(() => {
    const r = this.rec(), v = this.sent(), a = this.answer(), status = r['status'] as string;
    const draft = !v || !!v.withdrawn_at;
    const end: Step = a?.answer === 'accepted' ? { key: 'end', name: t('quote_life.accepted', 'Accepted'), at: when(a.answered_at), state: 'now', end: 'good' }
      : a ? { key: 'end', name: t('quote_life.declined', 'Declined'), at: when(a.answered_at), state: 'now', end: 'bad' }
      : this.expired() && !draft ? { key: 'end', name: t('quote_life.expired', 'Expired'), at: when(r['expiration_date']), state: 'now', end: 'ran' }
      : { key: 'end', name: t('quote_life.accepted', 'Accepted'), state: 'next' };
    const at = draft ? 0 : a || end.state === 'now' ? 3 : v!.viewed_at ? 2 : 1;
    const steps: Step[] = [
      { key: 'draft', name: t('quote_life.draft', 'Draft'), at: when(r['created_at']), state: at === 0 ? 'now' : 'done' },
      { key: 'sent', name: t('quote_life.sent', 'Sent'), at: v && !draft ? when(v.sent_at) : undefined, state: at === 1 ? 'now' : at > 1 ? 'done' : 'next' },
      { key: 'viewed', name: t('quote_life.viewed', 'Viewed'), at: v?.viewed_at && !draft ? when(v.viewed_at) : undefined, state: at === 2 ? 'now' : at > 2 ? (v?.viewed_at ? 'done' : 'next') : 'next' },
      end,
    ];
    return status ? steps : [];
  });

  constructor() {
    effect(() => {
      const id = this.rec()['id'] as number;
      this.tick();
      untracked(() => this.load(id));
    });
    effect(() => this.act.emit(this.next()));
  }

  private async load(id: number) {
    try {
      const [life, lines] = await Promise.all([this.sales.quoteLife(id), this.api.list('quote_line_item', { filters: [{ field: 'quote_id', op: '=', value: id }], fields: ['id'], limit: 200 })]);
      this.life.set(life);
      this.count.set(lines.records.length);
      const a = life.versions.find(v => v.answer === 'accepted');
      if ((a || life.versions.length) && this.rec()['opportunity_id'] != null) this.deal.set(await this.api.get('opportunity', this.rec()['opportunity_id'], ['stage_id', 'is_closed', 'amount', 'has_manual_amount']));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** Send while a draft or changed; the link while it waits; Mark won once accepted and the deal is open. */
  private readonly next = computed<QuoteAct | undefined>(() => {
    const life = this.life(), v = this.sent(), a = this.answer();
    if (!this.may() || !life) return undefined;
    if (a?.answer === 'accepted') {
      const deal = this.deal();
      return deal && !deal['is_closed'] ? { key: 'won', word: t('quote_life.mark_won', 'Mark the deal won'), glyph: 'done', filled: true, run: () => this.won() } : undefined;
    }
    if (a) return undefined;
    if (!v || v.withdrawn_at || life.changed) return { key: 'send', word: v && !v.withdrawn_at ? t('quote_life.send_again', 'Send again') : t('quote_life.send_quote', 'Send the quote'), glyph: 'send', filled: !this.inline(), run: from => this.open(from, true) };
    if (this.expired()) return { key: 'extend', word: t('quote_life.extend', 'Good for 30 more days'), glyph: 'date', filled: true, run: () => this.extend() };
    return { key: 'link', word: t('quote_life.link', 'Link'), glyph: 'link', filled: !this.inline(), run: from => this.open(from, false) };
  });

  protected async copy() {
    const id = this.rec()['id'] as number;
    this.shut();
    try {
      const link = await this.sales.quoteLink(id);
      await navigator.clipboard.writeText(link.url).catch(() => undefined);
      this.toasts.show(link.expiration_date ? t('quote_life.copied_until', 'Copied the link. It works until {day}.', { day: when(link.expiration_date) }) : t('quote_life.copied', 'Copied the link.'));
      await this.load(id);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected async match(amount: number) {
    const d = this.deal()!;
    try {
      this.deal.set(await this.api.change('opportunity', d['id'] as number, { amount }, { amount: d['amount'] }));
      this.toasts.show(t('quote_life.deal_matched', 'The deal is {amount} now.', { amount: this.api.money(amount) }));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** The customer's page, opened beside: what they read, as they read it. A colleague's look counts as no view. */
  protected async see() {
    const tab = window.open('', '_blank');
    try {
      const link = await this.sales.quoteLink(this.rec()['id'] as number);
      if (tab) tab.location.href = link.url;
      else location.href = link.url;
    } catch (e) {
      tab?.close();
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** An expired quote made good again from today: changed since it was sent, it is sent again from here. */
  private async extend() {
    const r = this.rec(), day = today(30);
    try {
      await this.api.change('quote', r['id'] as number, { expiration_date: day }, { expiration_date: r['expiration_date'] });
      this.toasts.show(t('quote_life.extended', 'Good until {day}. Send it again so it can be accepted.', { day: when(day) }));
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async withdraw() {
    const id = this.rec()['id'] as number;
    this.shut();
    try {
      await this.sales.withdrawQuote(id);
      this.toasts.show(t('quote_life.withdrawn_toast', 'Withdrawn. Its link no longer takes an acceptance.'));
      await this.load(id);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** The deal takes the accepted quote's lines and moves to its won stage; what the move needs is said if it can't. */
  private async won() {
    try {
      const got = await this.sales.quoteWon(this.rec()['id'] as number);
      if (!got.moved) return this.toasts.show((got.needs ?? []).map(n => n.text).join(' '));
      this.deal.set(got.record);
      this.toasts.show(t('quote_life.won', 'The deal is won at {amount}.', { amount: got.record!['amount'] != null ? this.api.money(got.record!['amount'] as number) : '' }));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
