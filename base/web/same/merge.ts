import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Hit, Rec, refusal } from '../api';
import { MergePlan, Same } from './api';
import { Toasts, quote } from '../../ui';
import { t } from '../i18n';
import { called } from '../format';
import { Dialog } from '../form/form';
import { Glyph, Info, Tile } from '../marks/marks';
import { SamePair, chosen, planned } from './pair';

/** What an undo puts back and what it cannot, said before it is pressed. */
export const undoSays = 'Both come back as they were. Anything added since stays on the one that stayed.';

/** A merge done: one toast, whose Undo takes it apart again. */
export function mergedToast(toasts: Toasts, same: Same, merge: number, kept: string) {
  toasts.show(`Merged into ${quote(kept)}`, {
    undo: () => same.undo(merge).then(() => toasts.show('Merge undone: both are back'), e => toasts.show(refusal(e).lines.map(l => l.text).join(' '))),
  });
}

/** The fields worth asking the rules about, of a record already here: who and where it is. */
const asked = ['email', 'phone', 'mobile', 'first_name', 'last_name', 'name', 'company', 'account_id', 'website'];

/**
 * Merging two records a person picks themselves, from a record's "…" or two ticked rows:
 * first the other one (the records the rules say look like it are offered before anything is
 * typed), then the picture of what will be, each differing value a press to flip, and Merge.
 *
 *   <app-same-merge object="contact" [from]="rec" [other]="id" (merged)="go($event)" (closed)="merging.set(false)" />
 */
@Component({
  selector: 'app-same-merge',
  imports: [Dialog, Glyph, Info, SamePair, Tile],
  encapsulation: ViewEncapsulation.None,
  styles: `.smg-find{display:grid;gap:8px}
.smg-list{display:grid;gap:1px;max-height:320px;overflow:auto}
.smg-opt{display:flex;align-items:center;gap:10px;width:100%;min-height:44px;padding:6px 8px;border-radius:10px;text-align:start;cursor:pointer}
.smg-opt:hover,.smg-opt:focus-visible{outline:0;background:var(--wash)}
.smg-opt>span{display:grid;flex:1;min-width:0}
.smg-opt b{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:var(--weight-strong)}
.smg-k{padding:10px 8px 2px;color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-strong)}
.smg-none{padding:14px 8px;color:var(--ink-mute)}
.smg-undo{display:flex;align-items:center;gap:6px;color:var(--ink-mute);font-size:var(--m)}
.smg-body{display:grid;gap:12px}
.smg-bone{display:grid;gap:10px;padding:8px 0}
.dialog-foot>.btn.quiet.smg-again.smg-again{display:inline-flex}`,
  template: `
    <app-dialog [open]="true" [wide]="true" (closed)="closed.emit()">
      <ng-container head><app-i m="merge" /><h2>{{ title() }}</h2></ng-container>
      <div class="dialog-body smg-body">
        @if (!otherId()) {
          <div class="smg-find">
            <input class="in" type="search" autofocus [attr.aria-label]="'Find the other ' + label()" [placeholder]="'The other ' + label() + '’s name'" [value]="q()" #box (input)="seek(box.value)" />
            <div class="smg-list" role="listbox" [attr.aria-label]="plural()">
              @if (!q().trim() && likely().length) {<p class="smg-k">Looks the same</p>}
              @for (h of shown(); track h.id) {
                <button type="button" class="smg-opt" role="option" aria-selected="false" (click)="otherId.set(h.id)"><app-tile [object]="object()" size="sm" /><span><b>{{ called(h.name) }}</b></span></button>
              } @empty {
                <p class="smg-none">{{ q().trim() ? 'Nothing by that name' : 'Type a name to find it' }}</p>
              }
            </div>
          </div>
        } @else {
          @if (wrong()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ wrong() }}</p>}
          @if (plan(); as p) {
            <app-same-pair [object]="object()" [recs]="recs()" [plan]="p" [(keep)]="keep" [(picks)]="picks" />
            <p class="smg-undo"><app-i m="undo" [s]="14" />Undo for 30 days<app-info [text]="undoSays" /></p>
          } @else if (!wrong()) {
            <div class="smg-bone" role="status" aria-label="Loading">@for (w of [70, 90, 60, 80]; track $index) {<span class="skel" [style.width.%]="w"></span>}</div>
          }
        }
      </div>
      <footer class="dialog-foot">
        @if (otherId() && !other()) {<button type="button" class="btn quiet smg-again" (click)="again()">Pick another</button>}
        <span class="grow"></span>
        @if (asking()) {
          <button type="button" class="btn quiet" (click)="asking.set(false)">{{ t('same.back', 'Back') }}</button>
          <button type="button" class="btn primary" [disabled]="busy()" (click)="merge()"><app-i m="merge" [s]="18" />{{ t('same.confirm', 'Keep {kept}, merge {gone} into it', { kept: called(stays()?.['name']), gone: called(goes()?.['name']) }) }}</button>
        } @else {
          <button type="button" class="btn quiet" (click)="closed.emit()">Cancel</button>
          <button type="button" class="btn primary" [disabled]="!plan() || busy()" (click)="asking.set(true)"><app-i m="merge" [s]="18" />Merge</button>
        }
      </footer>
    </app-dialog>
  `,
})
export class SameMerge {
  readonly object = input.required<string>();
  readonly from = input.required<Rec>();
  /** The other record, when it is known already: two ticked in a list. */
  readonly other = input<number>();
  /** The merge made: which record stayed. */
  readonly merged = output<{ merge_id: number; keep_id: number }>();
  readonly closed = output();
  protected readonly api = inject(Api);
  private readonly same = inject(Same);
  private readonly toasts = inject(Toasts);
  protected readonly called = called;
  protected readonly undoSays = undoSays;

  protected readonly otherId = signal<number | undefined>(undefined);
  protected readonly q = signal('');
  private readonly found = signal<Hit[]>([]);
  protected readonly likely = signal<Hit[]>([]);
  protected readonly recs = signal<Rec[]>([]);
  protected readonly plan = signal<MergePlan | undefined>(undefined);
  protected readonly keep = signal(0);
  protected readonly picks = signal<Record<string, number>>({});
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  /** Merge pressed once: the last press says which record stays and which goes into it. */
  protected readonly asking = signal(false);
  protected readonly stays = computed(() => this.recs().find(r => r['id'] === this.keep()));
  protected readonly goes = computed(() => this.recs().find(r => r['id'] !== this.keep()));
  protected readonly t = t;
  private seeks = 0;

  protected readonly label = computed(() => (this.api.object(this.object())?.label ?? '').toLowerCase());
  protected readonly plural = computed(() => this.api.object(this.object())?.plural_label ?? '');
  protected readonly title = computed(() => `Merge ${this.plural().toLowerCase()}`);
  protected readonly shown = computed(() => (this.q().trim() ? this.found() : this.likely()).filter(h => h.id !== this.from()['id']));

  constructor() {
    effect(() => {
      const other = this.other();
      untracked(() => (other ? this.otherId.set(other) : this.offer()));
    });
    effect(() => {
      const id = this.otherId();
      if (id) untracked(() => this.load(id));
    });
  }

  /** The records the rules say look like this one, offered before anything is typed. */
  private async offer() {
    const r = this.from(), values: Record<string, string> = {};
    for (const k of asked) if (r[k] != null && r[k] !== '' && this.api.field(this.object(), k)) values[k] = String(r[k]);
    const found = await this.same.check(this.object(), values, r['id']).catch(() => undefined);
    this.likely.set((found?.matches ?? []).filter(m => m.object === this.object()).map(m => ({ id: m.id, object: m.object, name: m.name })));
  }

  protected async seek(q: string) {
    this.q.set(q);
    const mine = ++this.seeks;
    if (!q.trim()) return;
    const got = await this.api.names(this.object(), q.trim());
    if (mine === this.seeks) this.found.set(got);
  }

  protected again() {
    this.asking.set(false);
    this.otherId.set(undefined);
    this.plan.set(undefined);
    this.wrong.set('');
    if (!this.likely().length) this.offer();
  }

  private async load(other: number) {
    this.plan.set(undefined);
    this.wrong.set('');
    try {
      const [plan, a, b] = await Promise.all([this.same.plan(this.object(), this.from()['id'], other), this.api.get(this.object(), this.from()['id']), this.api.get(this.object(), other)]);
      this.recs.set(plan.keep_id === a['id'] ? [a, b] : [b, a]);
      this.keep.set(plan.keep_id);
      this.picks.set(planned(plan));
      this.plan.set(plan);
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async merge() {
    const plan = this.plan()!, keep = this.keep(), lose = this.recs().find(r => r['id'] !== keep)!['id'];
    this.busy.set(true);
    try {
      const done = await this.same.merge(this.object(), keep, lose, chosen(plan, this.recs(), this.picks()));
      mergedToast(this.toasts, this.same, done.merge_id, SamePair.nameAfter(this.recs(), keep, this.picks()));
      this.merged.emit(done);
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
