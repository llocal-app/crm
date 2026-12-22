import { Component, ViewEncapsulation, computed, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { Same } from './api';
import { Toasts } from '../../ui';
import { Glyph } from '../marks/marks';
import { t } from '../i18n';

/**
 * The bell's line for the duplicates that wait for the person, at the top of its panel: a
 * press opens the queue. Nothing is drawn while none wait.
 */
@Component({
  selector: 'app-same-bell',
  imports: [Glyph, RouterLink],
  host: { style: 'display:contents' },
  styles: `.bp-dup{display:flex;align-items:center;gap:12px;margin:6px 6px 0;min-height:48px;padding:8px 12px;border-radius:12px;background:var(--warn-wash);color:var(--ink);font-weight:var(--weight-medium)}
.bp-dup>app-i:first-child{color:var(--warn)}
.bp-dup span{flex:1}
@media (hover:hover){.bp-dup:hover{background:color-mix(in oklch,var(--warn-wash) 70%,var(--warn) 8%)}}`,
  template: `@if (decides() && waiting(); as n) {<a class="bp-dup" routerLink="/duplicates" (click)="went.emit()"><app-i m="merge" [s]="18" /><span>{{ t('same.bell_check', '{n, plural, one {A possible duplicate to check} other {# possible duplicates to check}}', { n }) }}</span><app-i m="go" [s]="14" [b]="true" /></a>}`,
})
export class SameBell {
  protected readonly t = t;
  readonly went = output();
  protected readonly waiting = signal(0);
  private readonly api = inject(Api);
  /** Only someone who makes records is asked to merge or keep them: a role that only reads is never asked. */
  protected readonly decides = computed(() => !!this.api.cat()?.objects.some(o => o.kind === 'record' && o.may.create));
  constructor() {
    inject(Same).figures().then(f => this.waiting.set(f.waiting), () => undefined);
  }
}

/** Undo on the bell's line of a merge a rule made by itself. */
@Component({
  selector: 'app-same-undo',
  imports: [Glyph],
  encapsulation: ViewEncapsulation.None,
  styles: `app-same-undo{position:absolute;inset-inline-end:10px;bottom:8px}
li:has(>app-same-undo){position:relative}
li:has(>app-same-undo) .bp-n{padding-bottom:46px}`,
  template: `<button type="button" class="btn quiet sm" [disabled]="busy()" (click)="undo()"><app-i m="undo" [s]="14" />{{ t('common.undo', 'Undo') }}</button>`,
})
export class SameUndo {
  readonly merge = input.required<number>();
  protected readonly t = t;
  readonly undone = output();
  private readonly same = inject(Same);
  private readonly toasts = inject(Toasts);
  protected readonly busy = signal(false);

  protected async undo() {
    this.busy.set(true);
    try {
      await this.same.undo(this.merge());
      this.toasts.show(t('same.undone', 'Merge undone: both are back'));
      this.undone.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
