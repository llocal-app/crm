import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Api, refusal } from '../api';
import { MergeLine, Same } from './api';
import { Toasts, quote } from '../../ui';
import { t } from '../i18n';
import { called, first, when } from '../format';
import { Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { undoSays } from './merge';

/**
 * On a record that absorbed another: one quiet line, which one and when, and Undo while it is
 * allowed (30 days), which says first what an undo puts back and what it cannot.
 *
 *   <app-same-line object="account" [id]="rec.id" />
 */
@Component({
  selector: 'app-same-line',
  imports: [Glyph, Pop],
  styles: `:host{display:block}
.sml{display:flex;flex-wrap:wrap;align-items:center;gap:4px 8px;margin-top:12px;padding-top:12px;border-top:1px solid var(--rule);color:var(--ink-mute);font-size:var(--m)}
.sml b{color:var(--ink-soft);font-weight:var(--weight-strong)}
.sml>app-i{color:var(--ink-mute)}
.sml-u{display:grid;gap:12px;max-width:320px;padding:4px}
.sml-u p{color:var(--ink-soft);line-height:1.45}
.sml-u div{display:flex;justify-content:flex-end;gap:8px}
@media (max-width:639.98px){.sml-u{max-width:none}.sml-u div .btn{flex:1;min-height:var(--tap)}}`,
  template: `
    @if (line(); as m) {
      <p class="sml">
        <app-i m="merge" [s]="14" />
        <span>{{ absorbed(m) }}</span>
        @if (more()) {<span>{{ moreWords(more()) }}</span>}
        @if (!copy(m)) {<span>· {{ when(m.merged_at) }}</span>}
        @if ((!copy(m) || m.rule) && who(m); as w) {<span>· {{ w }}</span>}
        @if (m.can_undo) {
          <button type="button" class="btn quiet sm" #ub aria-haspopup="dialog" (click)="ask.toggle(ub)"><app-i m="undo" [s]="14" />Undo</button>
          <app-pop #ask look="pop" label="Undo the merge" align="right">
            <div class="sml-u">
              <p>{{ undoSays }}</p>
              <div><button type="button" class="btn quiet sm" (click)="ask.close()">Cancel</button><button type="button" class="btn primary sm" [disabled]="busy()" (click)="ask.close(); undo(m)">Undo the merge</button></div>
            </div>
          </app-pop>
        }
      </p>
    }
  `,
})
export class SameLine {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  private readonly api = inject(Api);
  private readonly same = inject(Same);
  private readonly toasts = inject(Toasts);
  protected readonly undoSays = undoSays;
  protected readonly when = when;
  private readonly lines = signal<MergeLine[]>([]);
  protected readonly busy = signal(false);
  private readonly kept = computed(() => this.lines().filter(m => m.keep_id === this.id() && !m.undone_at));
  protected readonly line = computed(() => this.kept()[0]);
  protected readonly more = computed(() => this.kept().length - 1);

  constructor() {
    effect(() => {
      const id = this.id();
      untracked(() => this.load(id));
    });
    const stop = this.api.onChange((object, id) => (object === 'same' || object === '*' || (object === this.object() && id === this.id())) && this.load(this.id()));
    effect(onCleanup => onCleanup(() => stop()));
  }

  private load(id: number) { this.same.merges(id).then(l => id === this.id() && this.lines.set(l), () => undefined); }

  /** The record absorbed: by its name, or, where it had the survivor's, as another of that name. */
  protected copy(m: MergeLine) { return called(m.lose_name) === called(m.keep_name); }
  protected absorbed(m: MergeLine) {
    if (!this.copy(m)) return t('same.merged_in', 'Merged in {name}', { name: called(m.lose_name) });
    return t('same.merged_another', 'Merged in another {name}', { name: called(m.lose_name) });
  }
  /** Who merged it: the rule, by its name, or the colleague. */
  protected who(m: MergeLine) { return m.rule ? `Rule: ${m.rule}` : m['merged_by.name'] && !this.api.cat()?.alone ? first(m['merged_by.name']) : ''; }
  protected moreWords(n: number) { return n === 1 ? 'and one more' : `and ${n} more`; }

  protected async undo(m: MergeLine) {
    this.busy.set(true);
    try {
      await this.same.undo(m.id);
      this.toasts.show(`${quote(called(m.lose_name))} is back`);
      this.load(this.id());
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
