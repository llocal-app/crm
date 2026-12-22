import { Component, ViewEncapsulation, computed, effect, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Hit, refusal } from './base/api';
import { t } from './base/i18n';
import { Toasts } from './ui';
import { Decided, MailApi, Never, Outside, Unfiled as Item, ZoomAsk } from './mail-api';
import { NotSales, goneSaid } from './crm/capture';
import { daysTo, dayTime, list, since, span, until, when } from './base/format';
import { Dialog } from './base/form/form';
import { Lookup } from './base/form/input';
import { Count, Face, Glyph, Info } from './base/marks/marks';
import { State } from './base/marks/state';
import { again } from './base/again';

/** What was done to a line here: shown in its place, with the way to it, until the page is left. */
interface Done { key: string; said: string; link?: (string | number)[] }

/**
 * From outside: what was captured for the person with people who aren't in the CRM, on no
 * record yet, newest first, as it arrives. A stranger who wrote first waits here a fortnight;
 * mail with someone the person wrote to or met stays until it is filed. Each line is filed to
 * a record, its sender made a lead, or taken out as not sales. Zoom meetings whose guests are
 * known only by name wait above, to be kept or forgotten.
 */
@Component({
  selector: 'app-unfiled',
  styleUrls: ['./crm/capture.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Dialog, Face, Glyph, Info, Lookup, NotSales, RouterLink, State],
  template: `
    <header class="mp-head"><h1>{{ t('unfiled.title', 'From outside') }}</h1><crm-info [text]="t('unfiled.about', 'Mail and meetings with people who aren’t in the CRM yet, on no record. A stranger’s first mail waits here 14 days, then it is deleted; mail with someone you wrote to or met stays until you file it. Only you see this list.')" /></header>
    @if (failed(); as text) {
      <crm-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
    } @else if (!data()) {
      <ul class="card uf-list" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2]; track b) {<li class="uf-row"><span class="skel circ"></span><span class="uf-main"><span class="skel" [style.width.%]="36 + b * 8"></span><span class="skel" [style.width.%]="60 - b * 6"></span></span></li>}</ul>
    } @else {
      @let d = data()!;
      @if (d.items.length || d.asks.length || done().length) {
        <p class="uf-lead">@if (held(); as n) {<span><crm-i m="wait" [s]="14" />{{ t('unfiled.held_count', '{n, plural, one {# waits 14 days at most} other {# wait 14 days at most}}', { n }) }}</span>}@if (kept(); as n) {<span><crm-i m="done" [s]="14" [b]="true" />{{ t('unfiled.kept_count', '{n, plural, one {# stays until filed} other {# stay until filed}}', { n }) }}</span>}</p>
      }
      @if (d.asks.length) {
        <section class="card uf-sec" [attr.aria-label]="t('unfiled.asks', 'Zoom meetings to keep')">
          <h2 class="uf-h"><crm-i m="meeting" [s]="18" />{{ t('unfiled.asks', 'Zoom meetings to keep') }}<crm-info [text]="t('unfiled.asks_about', 'Zoom knows who came only by name, and no invite says who they were. Keep reads its transcript and puts it here to file; Forget keeps nothing.')" /></h2>
          <ul class="uf-list">
            @for (a of d.asks; track a.id) {
              <li class="uf-row">
                <span class="uf-pic"><span class="uf-g"><crm-i m="meeting" [s]="18" /></span></span>
                <div class="uf-main">
                  <div class="uf-t"><b>{{ a.topic || t('unfiled.zoom_meeting', 'Zoom meeting') }}</b><time>{{ dayTime(a.start_at) }}</time></div>
                  <p class="uf-x">{{ t('unfiled.came', '{who} came · {long}', { who: list(a.guests), long: span(a.minutes) }) }}</p>
                  <p class="uf-k"><span class="uf-held" [class.near]="near(a.asked_until)"><crm-i m="wait" [s]="14" />{{ goes(a.asked_until) }}</span></p>
                </div>
                <div class="uf-acts">
                  <button type="button" class="btn sm" (click)="answer(a, true)"><crm-i m="done" [s]="16" />{{ t('unfiled.keep', 'Keep') }}</button>
                  <button type="button" class="btn quiet sm" (click)="answer(a, false)">{{ t('unfiled.forget', 'Forget') }}</button>
                </div>
              </li>
            }
          </ul>
        </section>
      }
      @if (d.items.length || done().length) {
        <ul class="card uf-list" [attr.aria-label]="t('unfiled.list', 'From outside, not filed')">
          @for (x of done(); track x.key) {
            <li class="uf-row done" role="status"><span class="uf-ok"><crm-i m="done" [s]="18" [b]="true" /></span><span class="uf-main"><span>{{ x.said }}</span>@if (x.link) {<a [routerLink]="x.link">{{ t('unfiled.open', 'Open') }}</a>}</span></li>
          }
          @for (u of d.items; track u.kind + u.id) {
            <li class="uf-row" [attr.aria-label]="u.subject || who(u)">
              <span class="uf-pic">@if (u.kind === 'event' || u.meeting || u.chat) {<span class="uf-g"><crm-i [m]="u.kind === 'event' ? 'event' : u.chat ? 'chat' : 'meeting'" [s]="18" /></span>} @else {<crm-face [name]="who(u)" />}</span>
              <div class="uf-main">
                <div class="uf-t"><b>{{ who(u) }}</b>@if (u.name && u.address) {<span class="meta uf-a">{{ u.address }}</span>}<time>{{ when(u.at) }}</time></div>
                <p class="uf-s"><span class="uf-subj">{{ u.subject || t('mail.no_subject', 'No subject') }}</span>@if (u.count > 1) {<crm-count [n]="u.count" />}</p>
                @if (u.said) {<p class="uf-x">{{ u.said }}</p>}
                <p class="uf-k">
                  @if (u.held_until; as at) {<span class="uf-held" [class.near]="near(at)"><crm-i m="wait" [s]="14" />{{ goes(at) }}</span>}
                  @else {<span class="uf-kept"><crm-i m="internal" [s]="14" />{{ t('unfiled.stays', 'Only you · stays until filed') }}</span>}
                </p>
              </div>
              <div class="uf-acts">
                <button type="button" class="btn sm" (click)="filing.set(u)"><crm-i m="link" [s]="16" />{{ t('unfiled.file', 'File') }}</button>
                @if (u.address) {<button type="button" class="btn sm" (click)="lead(u)"><crm-i m="lead" [s]="16" />{{ t('unfiled.lead', 'Add as a lead') }}</button>}
                <button type="button" class="btn quiet sm" #nb aria-haspopup="menu" (click)="asking.set(u); ns.open(nb)">{{ t('capture.not_sales', 'Not sales') }}</button>
              </div>
            </li>
          }
        </ul>
      }
      @if (!d.items.length && !d.asks.length) {
        <crm-state m="done" [line]="t('unfiled.none', 'Nothing from outside waits to be filed.')" class="uf-none"><a class="btn quiet" routerLink="/connections">{{ t('unfiled.what_is_captured', 'What is captured') }}<crm-i m="go" [s]="14" [b]="true" /></a></crm-state>
      }
    }
    <crm-not-sales #ns [address]="asking()?.address ?? ''" [free]="asking()?.free ?? true" (chose)="notSales($event)" />
    <crm-dialog [open]="!!filing()" (closed)="filing.set(undefined)">
      <h2 head>{{ t('unfiled.file_to', 'File to a record') }}</h2>
      <div class="dialog-body uf-file">
        @if (filing(); as u) {<p class="meta">{{ u.subject || who(u) }}</p>}
        <label class="meta" for="uf-pick">{{ t('unfiled.file_where', 'An account, a contact, a deal or any record') }}</label>
        <crm-lookup object="record" for="uf-pick" (picked)="file($event)" />
      </div>
    </crm-dialog>
  `,
})
export class Unfiled {
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly data = signal<Outside | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly done = signal<Done[]>([]);
  protected readonly filing = signal<Item | undefined>(undefined);
  protected readonly asking = signal<Item | undefined>(undefined);
  protected readonly held = computed(() => (this.data()?.items ?? []).filter(u => u.held_until).length);
  protected readonly kept = computed(() => (this.data()?.items ?? []).filter(u => !u.held_until).length);
  protected readonly when = when;
  protected readonly dayTime = dayTime;
  protected readonly span = span;
  protected readonly list = list;

  constructor() {
    if (!this.api.browser) return;
    this.load();
    // What arrives, and what an agent files meanwhile, comes and goes as it happens.
    const live = again(() => this.load());
    const stop = this.api.onChange(object => (object === 'unfiled' || object === '*') && live());
    effect(onCleanup => onCleanup(stop));
  }

  protected async load() {
    this.failed.set('');
    try {
      this.data.set(await this.mail.unfiled());
    } catch (e) {
      if (!this.data()) this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected who(u: Item) { return u.name || u.address || u.subject; }
  /** When a held line goes, in words: "Goes in 12 days", "Goes tomorrow"; the last two days in amber. */
  protected goes(at: string) { return t('unfiled.goes', 'Goes {when}', { when: until(at) || since(at) }); }
  protected near(at: string) { return daysTo(at) <= 2; }

  /** Takes a line off at once; what the server says, or puts it back with its sentence. */
  private async act(u: Item, work: () => Promise<Decided>, said: (d: Decided) => Done) {
    this.data.update(d => d && { ...d, items: d.items.filter(x => x !== u) });
    try {
      const d = await work();
      this.done.update(all => [said(d), ...all].slice(0, 5));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    this.load();
  }
  protected file(hit: Hit | null) {
    const u = this.filing();
    if (!hit || !u) return;
    this.filing.set(undefined);
    this.act(u, () => this.mail.decide(u, 'file', { record_id: hit.id }), () => ({ key: `f${u.kind}${u.id}`, said: t('unfiled.filed', 'Filed to {name}', { name: hit.name }), link: ['/o', hit.object, hit.id] }));
  }
  protected lead(u: Item) {
    this.act(u, () => this.mail.decide(u, 'lead'), d => ({ key: `l${u.kind}${u.id}`, said: t('unfiled.lead_made', '{name} is a lead now', { name: this.who(u) }), link: ['/o', d.object ?? 'lead', d.record_id!] }));
  }
  protected notSales(never: Never) {
    const u = this.asking();
    if (!u) return;
    this.act(u, () => this.mail.decide(u, 'not_sales', { never }), () => ({ key: `n${u.kind}${u.id}`, said: goneSaid(never, u.address) }));
  }
  protected async answer(a: ZoomAsk, keep: boolean) {
    this.data.update(d => d && { ...d, asks: d.asks.filter(x => x !== a) });
    try {
      await this.mail.answerZoom(a.id, keep);
      this.toasts.show(keep ? t('unfiled.kept_meeting', 'Kept: it is in the list to file') : t('unfiled.forgot_meeting', 'Forgotten'));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    this.load();
  }
}
