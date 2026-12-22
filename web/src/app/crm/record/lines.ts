import { Component, DestroyRef, afterNextRender, computed, inject, input, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { t } from '../../base/i18n';
import { Glyph } from '../../base/marks/marks';
import type { Item } from '../../base/talk/kind';
import { linked } from '../../base/talk/linked';
import { Enrolment, MailApi, Never, Who } from '../../mail-api';
import { since } from '../../base/format';
import { Toasts } from '../../ui';
import { NotSales, goneSaid } from '../capture';
import { Came, Guests, Msg, Thread, ThreadView } from '../thread';
import type { Person } from './person';
import type { Sold } from './sold';

@Component({
  selector: 'li[app-mail-thread]',
  imports: [Thread],
  host: { class: 'tl-i th', '[class.end]': 'last()', '[class.fresh]': 'item().fresh' },
  template: `@let page = kind().page;<app-thread [thread]="thread()" [object]="page.object()" [id]="page.rec()!['id']" [may]="page.may()" (changed)="page.wrote()" (writing)="page.replying.set($event)" />`,
})
export class Conversation {
  readonly item = input.required<Item>();
  readonly kind = input.required<Sold>();
  readonly last = input(false);
  protected readonly thread = computed(() => this.item().of as ThreadView);
  private readonly drawn = viewChild.required(Thread);

  constructor() {
    const gone = inject(DestroyRef);
    afterNextRender(() => {
      const threads = this.kind().talk.threads, mine = this.drawn();
      threads.update(all => [...all, mine]);
      gone.onDestroy(() => threads.update(all => all.filter(x => x !== mine)));
    });
  }
}

@Component({
  selector: 'li[app-mail-later]',
  imports: [Glyph],
  host: { class: 'tl-i goes', '[class.end]': 'last()', '[class.fresh]': 'item().fresh' },
  template: `
    @let i = item();
    @let m = msg();
    <span class="tl-n"><app-i [m]="i.glyph" /></span>
    <div class="tl-t"><span class="x"><b>{{ i.title }}</b></span><span class="meta tl-to">{{ i.tail }}</span><time class="tl-goes"><app-i m="date" [s]="14" />{{ i.time }}</time></div>
    <div class="tl-m">
      @if (m.mail.is_private) {<span class="who"><app-i m="internal" [s]="14" />{{ t('mail.only_you_read', 'Only you read it') }}</span>}
      @for (f of m.mail.files; track f.id) {<span>{{ f.name }}</span>}
      @if (m.mail.is_mine && kind().page.may()) {<button type="button" class="undo" (click)="takeBack()"><app-i m="undo" [s]="14" />{{ t('mail.take_back', 'Take back') }}</button>}
    </div>
    <div class="tl-b later"><span class="tl-x" [class.open]="open()" (click)="open.set(true)">@for (p of linked(m.body); track $index) {@if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</span></div>
  `,
})
export class Later {
  readonly item = input.required<Item>();
  readonly kind = input.required<Sold>();
  readonly last = input(false);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly linked = linked;
  protected readonly msg = computed(() => this.item().of as Msg);
  protected readonly open = signal(false);

  protected async takeBack() {
    const { mail } = this.msg(), at = mail.send_at!, { page, talk } = this.kind();
    try {
      const d = await this.mail.takeBack(this.item().id), here = d.reply_to ? page.rec()!['id'] : d.record_id;
      this.mail.giveBack(d, [...mail.to, ...mail.cc].filter(w => w.name).map(w => [w.address, w.name] as [string, string]), here, at);
      page.wrote();
      if (!matchMedia('(max-width: 639.98px)').matches) this.toasts.show(t('mail.taken_back', 'Taken back'), { undo: () => this.mail.sendAgain(d, at, here).then(() => page.wrote(), e => talk.refused(e)) });
    } catch (e) { talk.refused(e); }
  }
}

@Component({
  selector: 'li[app-in-sequence]',
  imports: [Glyph, RouterLink],
  host: { class: 'tl-i', '[class.end]': 'last()' },
  template: `
    @let n = at();
    <span class="tl-n"><app-i m="send" /></span>
    <div class="tl-t"><a class="x" routerLink="/sequences"><b>{{ n.sequence }}</b></a>@if (n.next_at) {<time>{{ t('timeline.next_step', 'next step {when}', { when: since(n.next_at) }) }}</time>}</div>
    <div class="tl-m"><span>{{ t('timeline.sequence_stops', 'Stops when they reply') }}</span>@if (kind().page.may()) {<button type="button" class="undo" (click)="kind().stop(n, t('timeline.taken_out', 'Taken out of {sequence}', { sequence: n.sequence }))">{{ t('record.sequence_stop', 'Stop') }}</button>}</div>
  `,
})
export class Running {
  readonly item = input.required<Item>();
  readonly kind = input.required<Person>();
  readonly last = input(false);
  protected readonly t = t;
  protected readonly since = since;
  protected readonly at = computed(() => this.item().of as Enrolment);
}

@Component({
  selector: 'app-line-beside',
  imports: [Came, Glyph, Guests],
  host: { style: 'display:contents' },
  template: `
    @let i = item();
    @let of = said();
    @if (of.slack) {<a class="tl-out" [href]="of.slack" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" />{{ t('timeline.open_slack', 'Open in Slack') }}</a>}
    @if (of.event) {<app-guests [event]="i.id" [url]="of.event.url" [past]="past()" />}
    @if (of.came) {<app-came [who]="of.came" [item]="i.id" (changed)="kind().page.wrote()" />}
  `,
})
export class Beside {
  readonly item = input.required<Item>();
  readonly kind = input.required<Sold>();
  readonly past = input(false);
  protected readonly t = t;
  protected readonly said = computed(() => this.item().of as { slack?: string; event?: { url: string | null }; came?: Who[] });
}

@Component({
  selector: 'app-line-unsold',
  imports: [Glyph, NotSales],
  host: { style: 'display:contents' },
  template: `<button type="button" class="tl-more" #b aria-haspopup="menu" [attr.aria-label]="t('capture.not_sales', 'Not sales')" [title]="t('capture.not_sales', 'Not sales')" (click)="menu.open(b)"><app-i m="more" [s]="16" /></button><app-not-sales #menu style="position:absolute" [address]="outside()?.address ?? ''" [free]="!!outside()?.free" (chose)="chose($event)" />`,
})
export class Unsold {
  readonly item = input.required<Item>();
  readonly kind = input.required<Sold>();
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly outside = computed(() => (this.item().of as { outside?: Who }).outside);

  protected async chose(never: Never) {
    const { id } = this.item(), { talk, page } = this.kind(), address = this.outside()?.address ?? '';
    talk.past.update(all => all?.filter(r => r['id'] !== id || r['kind'] !== this.item().kind));
    try {
      await this.mail.notSales(id, never);
      this.toasts.show(goneSaid(never, address));
    } catch (e) { talk.refused(e); }
    page.wrote();
  }
}
