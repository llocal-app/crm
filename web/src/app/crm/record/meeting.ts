import { Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import { refusal } from '../../base/api';
import { Dialog } from '../../base/form/form';
import { dayTime, instant } from '../../base/format';
import { t } from '../../base/i18n';
import { Glyph } from '../../base/marks/marks';
import type { Doing } from '../../base/record/kind';
import { HostBooking, MailApi } from '../../mail-api';
import { Toasts } from '../../ui';
import { FreeTimes } from '../free';
import { Sold } from './sold';

@Component({
  selector: 'app-meeting-moves',
  imports: [Dialog, FreeTimes, Glyph],
  host: { style: 'display:contents' },
  template: `
    @if (kind().booking(); as b) {
      <app-dialog [open]="kind().moving()" (closed)="kind().moving.set(false)">
        <h2 head>{{ t('record.booking_move', 'Move the meeting') }}</h2>
        <div class="dialog-body bk-move">
          <p class="meta">{{ b.mailed ? t('record.booking_move_said', '{name} is mailed the new time, with their link to move or cancel it.', { name: name() }) : t('record.booking_move_unmailed', '{name} isn’t mailed: your mail goes to nobody yet.', { name: name() }) }}</p>
          @if (byHand()) {
            <label class="chip pickc"><input type="datetime-local" [attr.aria-label]="t('record.booking_starts', 'Starts')" #mv (change)="to.set(mv.value ? instantOf(mv.value) : '')" /></label>
          } @else {
            <app-free [minutes]="length()" [value]="to()" (picked)="to.set($event)" />
          }
          <button type="button" class="btn quiet sm" (click)="byHand.set(!byHand())">{{ byHand() ? t('record.booking_free', 'Free times') : t('record.booking_other', 'Another time') }}</button>
          @if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
        </div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="kind().moving.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" [disabled]="!to()" (click)="move()">{{ t('record.booking_move_to', 'Move it') }}</button></footer>
      </app-dialog>
      <app-dialog [open]="kind().cancelling()" (closed)="kind().cancelling.set(false)">
        <h2 head>{{ t('record.booking_cancel_q', 'Cancel this meeting?') }}</h2>
        <div class="dialog-body"><p>{{ b.mailed ? t('record.booking_cancel_said', '{name} is mailed that it is cancelled, with a link to book another time. It leaves your calendar, and the event goes to the Recycle Bin.', { name: name() }) : t('record.booking_cancel_unmailed', 'It leaves your calendar, and the event goes to the Recycle Bin. {name} isn’t mailed: your mail goes to nobody yet.', { name: name() }) }}</p></div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="kind().cancelling.set(false)">{{ t('record.booking_keep', 'Keep it') }}</button><button type="button" class="btn primary" (click)="cancel()">{{ t('record.booking_cancel', 'Cancel the meeting') }}</button></footer>
      </app-dialog>
    }
  `,
})
class Moves {
  readonly kind = input.required<Meeting>();
  private readonly mail = inject(MailApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly to = signal('');
  protected readonly byHand = signal(false);
  protected readonly error = signal('');
  protected readonly instantOf = (local: string) => instant(new Date(local));
  private readonly rec = computed(() => this.kind().page.rec()!);
  protected readonly name = computed(() => String(this.rec()['who_id.name'] ?? this.kind().page.title()));
  protected readonly length = computed(() => { const { start_at, end_at } = this.rec(); return start_at && end_at ? Math.round((Date.parse(end_at) - Date.parse(start_at)) / 60_000) : 30; });

  protected async move() {
    const { page, booking, moving } = this.kind(), when = dayTime(this.to(), true);
    this.error.set('');
    try {
      await this.mail.moveBooking(this.rec()['id'], this.to());
      moving.set(false);
      this.toasts.show(booking()?.mailed ? t('record.booking_moved', 'Moved to {when}. {name} is told.', { when, name: this.name() }) : t('record.booking_moved_only', 'Moved to {when}.', { when }));
      this.mail.work();
      page.wrote();
    } catch (e) {
      this.error.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async cancel() {
    const { booking, cancelling, talk } = this.kind();
    try {
      await this.mail.cancelBooking(this.rec()['id']);
      cancelling.set(false);
      this.toasts.show(booking()?.mailed ? t('record.booking_cancelled', 'Cancelled. {name} is told.', { name: this.name() }) : t('record.booking_cancelled_only', 'Cancelled.'));
      this.mail.work();
      this.router.navigate(['/calendar']);
    } catch (e) { talk.refused(e); }
  }
}

export class Meeting extends Sold {
  private readonly mail = inject(MailApi);
  override readonly foot = Moves;
  readonly booking = signal<HostBooking | null>(null);
  readonly moving = signal(false);
  readonly cancelling = signal(false);

  override async load() {
    this.mail.eventBooking(this.page.rec()!['id']).then(b => this.booking.set(b), () => this.booking.set(null));
  }
  override menu(): Doing[] {
    const b = this.booking(), start = this.page.rec()?.['start_at'];
    return [
      ...(b?.may && !(start && Date.parse(start) < Date.now()) ? [
        { glyph: 'event' as const, word: t('record.booking_move', 'Move the meeting'), at: 'first' as const, run: () => this.moving.set(true) },
        { glyph: 'remove' as const, word: t('record.booking_cancel', 'Cancel the meeting'), at: 'first' as const, run: () => this.cancelling.set(true) },
      ] : []),
      ...(b?.url ? [{ glyph: 'out' as const, word: t('record.booking_page', 'Their page for this meeting'), at: 'first' as const, href: b.url }] : []),
    ];
  }
}
