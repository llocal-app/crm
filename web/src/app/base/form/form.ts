import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, model, output, signal, untracked, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Field, Rec, refusal } from '../api';
import { Toasts, quote } from '../../ui';
import { lower, timeOf } from '../format';
import { InputOf } from './input';
import { Face, Glyph, Info, Late, Req, Tile } from '../marks/marks';
import { followFinger } from '../marks/pop';
import { t } from '../i18n';
import { app } from '../manifest';
import { Same, SameFound, SameMatch } from '../same/api';
import { SameWarn, typed, watchSame } from '../same/warn';

let dialogs = 0;

/**
 * Enter on the desk's forms picks in a list or goes on to the next field, and never saves: a
 * form is saved by its button. A box of many lines keeps its Enter.
 */
export function onward(e: Event, form: HTMLElement) {
  const at = e.target as HTMLElement;
  if (e.defaultPrevented || at.tagName === 'TEXTAREA' || at.tagName === 'BUTTON' || at.isContentEditable) return;
  e.preventDefault();
  const all = [...form.querySelectorAll<HTMLElement>('input:not([type=hidden]), select, textarea, [contenteditable]')];
  all[all.indexOf(at) + 1]?.focus();
}
const needsOne = () => t('form.person_needs_one', 'Add a name or an email.');

/**
 * The kit's dialog (centred on a computer, a sheet on a phone; the browser's own <dialog>, so
 * focus stays inside and comes back) with a head of the CRM's own: whatever is given as
 * [head], before the close button.
 */
@Component({
  selector: 'app-dialog',
  styleUrl: './form.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  template: `
    <dialog #dialog class="dialog" [class.wide]="wide()" [attr.aria-labelledby]="id" (close)="ended(); closed.emit()" (pointerdown)="down = $event.target" (click)="outside($event)">
      <header class="dialog-head">
        <span class="dialog-t" [id]="id"><ng-content select="[head]" /></span>
        <button type="button" class="btn quiet icon" aria-label="Close" (click)="dialog.close()"><app-i m="close" /></button>
      </header>
      <ng-content />
    </dialog>
  `,
})
export class Dialog {
  readonly open = input.required<boolean>();
  readonly wide = input(false);
  /** It never gets shorter while it is held: a form being filled. What a form gave way to (its result) lets it go. */
  readonly held = input(true);
  readonly closed = output();
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  protected readonly id = `app-dialog-${++dialogs}`;
  protected down: EventTarget | null = null;

  /**
   * Nothing a person can press moves as a field fills: open, the dialog keeps its top and never
   * gets shorter, so a list that hung under a field and is gone leaves the rest where it was.
   */
  private holding?: ResizeObserver;

  constructor() {
    afterRenderEffect(() => {
      const d = this.dialog().nativeElement;
      if (this.open() && !d.open) {
        d.showModal();
        if (innerWidth >= 640) d.style.margin = `${Math.max(8, (innerHeight - d.offsetHeight) / 2)}px auto auto`;
        this.holding = new ResizeObserver(() => {
          const h = d.offsetHeight, top = parseFloat(d.style.marginTop);
          d.style.minHeight = this.held() ? `${Math.max(parseFloat(d.style.minHeight) || 0, h)}px` : '';
          // Grown past the window's foot, it moves up only as far as it must.
          if (top + h > innerHeight - 8) d.style.marginTop = `${Math.max(8, innerHeight - 8 - h)}px`;
        });
        this.holding.observe(d);
      }
      if (!this.held()) d.style.minHeight = '';
      if (!this.open() && d.open) d.close();
    });
    afterRenderEffect(onCleanup => {
      const d = this.dialog().nativeElement;
      onCleanup(followFinger(d, () => d.close()));
    });
  }

  protected ended() {
    const d = this.dialog().nativeElement;
    this.holding?.disconnect();
    d.style.minHeight = d.style.margin = '';
  }

  protected outside(e: MouseEvent) {
    const d = this.dialog().nativeElement;
    if (e.target === d && this.down === d) d.close();
  }
}

/**
 * New and edit, for any object, from the catalog's sections: the first section's fields, the
 * rest folded under their names. A refusal is said under the field it is about and counted
 * in the head; a record the duplicate rules say this one is, is said in amber under the field
 * that revealed it, and one a rule blocks holds Save back, saying why.
 * "New" inside a lookup opens this form again for the record looked up to.
 *
 *   <app-record-form object="contact" [(open)]="adding" (saved)="list.reload()" />
 *   <app-record-form object="contact" [rec]="contact" [(open)]="editing" />
 */
@Component({
  selector: 'app-record-form',
  styleUrl: './form.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Face, Glyph, Info, InputOf, Late, NgTemplateOutlet, Req, SameWarn, Tile],
  template: `
    @if (o(); as o) {
      <app-dialog [open]="open()" [wide]="true" (closed)="open.set(false)">
        <ng-container head>
          @if (person()) {
            <!-- Who is being made, as they will be drawn: the dashed circle until they have a name or an address to be known by, which is the one thing a person needs. -->
            <app-face [name]="called() || null" />
            <span class="dialog-who"><h2>{{ rec() ? 'Edit ' + lower(o.label) : 'New ' + lower(o.label) }}</h2>@if (called()) {<span class="meta">{{ called() }}</span>} @else {<span class="meta"><app-req />{{ t('form.person_needs', 'A name or an email') }}</span>}</span>
          } @else {
            <app-tile [object]="o.name" /><h2>{{ rec() ? 'Edit ' + lower(o.label) : 'New ' + lower(o.label) }}</h2>
          }
          @if (wrong(); as n) {
            <button type="button" class="fix" (click)="toFirst()"><app-late>{{ n }} to fix</app-late></button>
          }
        </ng-container>
        <form class="dialog-form" #form (submit)="$event.preventDefault(); save()" (keydown.enter)="onward($event)" novalidate>
          <div class="dialog-body">
            @if (errors()['']; as e) {
              <p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>
            }
            <div class="fgrid">
              @for (f of locked(); track f.name) {
                <!-- A value its lines make is not typed while it has them: it stands here, saying why, where the person looks for it. -->
                <div class="field locked"><span class="flabel">{{ f.label }}</span><p class="lockv"><b>{{ api.money(rec()![f.name]) }}</b><span class="meta"><app-i [m]="total()!.glyph" [s]="14" />{{ total()!.why() }}</span></p></div>
              }
              @for (f of main(); track f.name) {
                <ng-container *ngTemplateOutlet="one; context: { $implicit: f }" />
              }
            </div>
            @if (rest().length) {
              @if (more()) {
                <div class="fgrid">
                  @for (f of rest(); track f.name) {
                    <ng-container *ngTemplateOutlet="one; context: { $implicit: f }" />
                  }
                </div>
              } @else {
                <button type="button" class="morefields" (click)="more.set(true)"><app-i m="opens" [s]="12" [b]="true" />{{ restName() }}</button>
              }
            }
          </div>
          <footer class="dialog-foot">
            <button type="button" class="btn quiet" (click)="open.set(false)">Cancel</button>
            @if (!rec()) {
              <button type="button" class="btn" [disabled]="saving() || !!twins()?.blocked" [title]="twins()?.blocked ? 'One like it is already here' : ''" (click)="save(true)">Save and new</button>
            }
            <!-- A new record's Save is the act that works once something is written: before that nothing is filled. -->
            <button class="btn" [class.primary]="!!rec() || touched()" [disabled]="saving() || !!twins()?.blocked" [title]="twins()?.blocked ? 'One like it is already here' : ''" [attr.aria-describedby]="twins()?.blocked ? 'blocked-' + o.name : null">{{ merges() ? t('form.save_merge', 'Save and merge') : 'Save' }}</button>
          </footer>
        </form>
      </app-dialog>
      <ng-template #one let-f>
        <div class="field" [class.wide]="f.type === 'long_text' || f.type === 'rich_text' || f.type === 'multi_picklist'" [class.tick]="f.type === 'checkbox'">
          <label [for]="uid + f.name">{{ api.kind(f) === 'percent' ? t('form.in_percent', '{label} (%)', { label: f.label }) : f.label }}@if (f.is_required) {<app-req />}@if (f.help) {<app-info [text]="f.help" />}</label>
          <app-input [object]="o.name" [field]="f" [rec]="draft()" [for]="uid + f.name" [invalid]="!!errors()[f.name]" [makes]="true" (changed)="set($event)" (make)="making.set({ field: f, name: $event })" />
          @if (errors()[f.name]; as e) {
            <p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>
          } @else if (f.problem) {
            <p class="field-error"><app-i m="late" [s]="14" [b]="true" />{{ f.problem }}</p>
          }
          @if (f.name === 'end_at' && timed() && !errors()[f.name]) {
            @if (draft()['start_at'] && draft()['end_at'] && draft()['end_at'] <= draft()['start_at']) {
              <p class="clash" role="alert"><app-i m="warns" [s]="14" [b]="true" />{{ t('form.ends_first', 'It ends before it starts') }}</p>
            }
            @for (c of clash(); track c['id']) {
              <p class="clash"><app-i m="event" [s]="14" [b]="true" /><span>{{ t('form.clashes', 'At the same time as {subject} at {time}', { subject: c['subject'], time: timeOf(c['start_at']) }) }}</span></p>
            }
          }
          @if (!errors()[f.name]) {<app-same-warn [object]="o.name" [field]="f.name" [shown]="shownNames()" [found]="twins()" [draft]="draft()" (opened)="openTwin($event)" (use)="set($event)" />}
        </div>
      </ng-template>
      @if (making(); as m) {
        <app-record-form [object]="m.field.lookup!" [preset]="named(m.field.lookup!, m.name)" [open]="true" (openChange)="making.set(undefined)" (saved)="made(m.field, $event)" />
      }
    }
  `,
})
export class RecordForm {
  readonly object = input.required<string>();
  /** The record being edited; none for a new one. */
  readonly rec = input<Rec>();
  /** What a new record starts with (the record it is added from, or the one it is a clone of), or what an edit saves besides what is typed (the stage a card was dropped on). */
  readonly preset = input<Rec>({});
  /** The fields a refusal named: an edit then asks for them alone, with what it presets. */
  readonly need = input<string[]>([]);
  readonly open = model(false);
  readonly saved = output<Rec>();
  protected readonly api = inject(Api);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly form = viewChild<ElementRef<HTMLFormElement>>('form');
  protected readonly lower = lower;
  protected readonly uid = `f${++dialogs}-`;

  protected readonly o = computed(() => this.api.object(this.object()));
  protected readonly draft = signal<Rec>({});
  protected readonly errors = signal<Record<string, string>>({});
  protected readonly more = signal(false);
  protected readonly saving = signal(false);
  /** Something was written since the form opened. */
  protected readonly touched = signal(false);
  protected readonly making = signal<{ field: Field; name: string } | undefined>(undefined);
  /** The records already here that the rules say this one is, as it is typed. */
  protected readonly t = t;
  protected readonly twins = signal<SameFound | undefined>(undefined);
  /** A rule will merge what is typed into a record already here. */
  protected readonly merges = computed(() => !!this.twins()?.matches.some(m => m.action === 'merge' && m.object === this.object()));
  private readonly ask = watchSame(inject(Same), found => this.twins.set(found));
  protected readonly shownNames = computed(() => [...this.main(), ...(this.more() ? this.rest() : [])].map(f => f.name));
  protected readonly wrong = computed(() => Object.keys(this.errors()).filter(k => k).length);
  /** A person is known by a name or, failing one, an address: the one thing they need, said once in the head and never as a row of asterisks. */
  protected readonly person = computed(() => ['first_name', 'last_name', 'email'].every(n => this.o()?.fields.some(f => f.name === n)));
  protected readonly called = computed(() => { const d = this.draft(); return [d['first_name'], d['last_name']].filter(Boolean).join(' ').trim() || String(d['email'] ?? '').trim(); });

  /** The fields a person fills in, section by section: not what the CRM works out, and not the owner of a new record, who is them. */
  private readonly sections = computed(() => {
    const o = this.o()!;
    const fill = (name: string) => {
      const f = o.fields.find(x => x.name === name);
      return f && this.api.editable(o, f, this.rec()) && !(f.name.startsWith('owner_') && !this.rec() && !this.handed()) && !f.name.startsWith('has_manual_') ? [f] : [];
    };
    return (o.sections ?? []).map(s => ({ label: s.label, fields: s.fields.flatMap(fill) })).filter(s => s.fields.length);
  });
  /** An edit that supplies what a refusal named. */
  private readonly mending = computed(() => !!this.rec() && this.need().length > 0);
  /** A new case says whom it goes to, a team and a person, as a desk's new ticket does: the person is whoever makes it until a team is picked. */
  private readonly handed = computed(() => !!this.taken() && !this.api.cat()?.alone);
  /** A case made by hand is mostly a customer on the phone: it says how it came in among its first fields, by phone unless changed. */
  private readonly taken = computed(() => (this.rec() ? undefined : app.objects[this.object()]?.intake));
  /** A new record asks first for what it must have and what its lists lead with; the rest is folded under its sections' names. Whom a case goes to, then ticks, go last. */
  protected readonly main = computed(() => {
    const o = this.o()!, all = this.sections().flatMap(s => s.fields);
    const lead = new Set([...(o.views?.find(v => v.scope === 'all')?.columns ?? []), 'first_name', 'last_name', ...this.need(), ...Object.keys(this.preset()), ...Object.keys(this.taken() ?? {}), ...(this.handed() ? ['owner_team_id', 'owner_id'] : [])]);
    const picked = this.mending() ? [...all.filter(f => this.need().includes(f.name)), ...all.filter(f => f.name in this.preset())] : this.rec() ? this.sections()[0]?.fields ?? [] : all.filter(f => f.is_required || f.is_name || lead.has(f.name));
    const fields = [...new Set(picked)], last = (f: Field) => (f.type === 'checkbox' ? 2 : this.handed() && f.name.startsWith('owner_') ? 1 : 0);
    return [0, 1, 2].flatMap(n => fields.filter(f => last(f) === n));
  });
  protected readonly rest = computed(() => {
    if (this.mending()) return [];
    const fields = this.sections().flatMap(s => s.fields).filter(f => !this.main().includes(f));
    return [...fields.filter(f => f.type !== 'checkbox'), ...fields.filter(f => f.type === 'checkbox')];
  });
  protected readonly restName = computed(() => {
    const names = this.sections().slice(1).filter(s => s.fields.some(f => this.rest().includes(f))).map(s => s.label);
    const said = names.slice(0, 2).map((n, i) => (i ? lower(n) : n)).join(', ');
    return !names.length ? 'More' : names.length > 2 || this.sections()[0]?.fields.some(f => this.rest().includes(f)) ? `${said} and more` : said.replace(', ', ' and ');
  });

  constructor() {
    // Opening starts the form afresh: from the record it edits, or from the defaults and what was preset.
    effect(() => {
      if (!this.open() || !this.o()) return;
      untracked(() => {
        const o = this.o()!, start: Rec = {};
        if (!this.rec()) {
          for (const f of o.fields) {
            const d = f.values?.find(v => v.is_default)?.value ?? f.default_value;
            if (d != null && f.type === 'picklist') start[f.name] = d;
            if (f.type === 'stage') start[f.name] = this.api.pipeline(o.name)?.stages.find(s => s.is_active)?.id;
          }
        }
        for (const [name, value] of Object.entries(this.taken() ?? {})) {
          const held = o.fields.find(f => f.name === name)?.values?.find(v => v.is_active && v.value.toLowerCase() === value);
          if (held) start[name] = held.value;
        }
        // A new case is the maker's and with their team, so it stands in that team's queue: both are shown, and changed here.
        const team = this.handed() ? this.api.me()!.teams?.find(x => o.teams?.includes(x)) : undefined;
        if (this.handed()) Object.assign(start, { owner_id: this.api.me()!.id, 'owner_id.name': this.api.me()!.name, ...(team != null ? { owner_team_id: team } : {}) });
        if (team != null) this.api.get('team', team, ['name']).then(x => this.draft()['owner_team_id'] === team && this.draft.update(d => ({ ...d, 'owner_team_id.name': x['name'] })), () => undefined);
        const d = { ...start, ...(this.rec() ?? {}), ...this.preset() };
        if (this.timed() && d['start_at'] && !d['end_at']) d['end_at'] = new Date(Date.parse(d['start_at']) + 3_600_000).toISOString().slice(0, 19) + 'Z';
        this.draft.set(d);
        this.touched.set(false);
        this.clash.set([]);
        if (this.timed()) this.clashes();
        this.errors.set({});
        this.twins.set(undefined);
        this.more.set(false);
      });
    });
  }

  protected set(change: Rec) {
    // A team picked for a new case gives it to the team, nobody on it yet: a person is picked after, if anyone.
    if (this.handed() && change['owner_team_id'] && !('owner_id' in change)) change = { ...change, owner_id: null, 'owner_id.name': null };
    // A choice its controlling field no longer allows is let go with the change that ruled it out.
    for (const f of this.o()!.fields) {
      const held = this.draft()[f.name], by = f.controlling_field;
      const when = by && by in change && held != null ? f.values?.find(v => v.value === held)?.when : undefined;
      if (when?.length && !when.includes(change[by!])) change = { ...change, [f.name]: null };
    }
    // Something that starts later ends later by as much: it keeps its length, an hour unless it had one.
    const d = this.draft();
    if (this.timed() && change['start_at'] && !('end_at' in change)) {
      const was = Date.parse(d['end_at']) - Date.parse(d['start_at']), length = was > 0 ? was : 3_600_000;
      change = { ...change, end_at: new Date(Date.parse(change['start_at']) + length).toISOString().slice(0, 19) + 'Z' };
    }
    this.draft.update(d => ({ ...d, ...change }));
    this.touched.set(true);
    // A contact picked brings their account, where none is named yet.
    for (const [from, to] of Object.entries(app.brings)) {
      const picked = change[from], by = this.o()!.fields.find(f => f.name === from)?.lookup;
      if (!picked || !by || this.draft()[to] || !this.o()!.fields.some(f => f.name === to)) continue;
      this.api.get(by, picked, [to]).then(r => r[to] && !this.draft()[to] && this.draft()[from] === picked && this.set({ [to]: r[to], [to + '.name']: r[to + '.name'] }), () => undefined);
    }
    if (this.timed() && ('start_at' in change || 'end_at' in change)) this.clashes();
    // A person named, or given an address, has the one thing that was asked for.
    const fixed = [...Object.keys(change), ...(this.called() && this.errors()['first_name'] === needsOne() ? ['first_name'] : [])].filter(k => this.errors()[k]);
    if (fixed.length) this.errors.update(e => Object.fromEntries(Object.entries(e).filter(([k]) => !fixed.includes(k))));
    this.ask(this.object(), typed([...this.main(), ...this.rest()], this.draft()), this.rec()?.['id']);
  }

  protected readonly total = computed(() => app.objects[this.object()]?.total);
  /** An opportunity's amount while its products make it: shown, not typed. */
  protected readonly locked = computed(() => { const r = this.rec(), total = this.total()?.field; return r && total && !this.mending() ? (this.o()?.fields ?? []).filter(f => f.name === total && r['has_manual_' + total] === false && r[total] != null) : []; });
  /** An object with a start and an end: an event. */
  protected readonly timed = computed(() => ['start_at', 'end_at'].every(n => this.o()?.fields.some(f => f.name === n && f.type === 'datetime')));
  /** The person's own events at the same time, said under the end before it is saved. */
  protected readonly clash = signal<Rec[]>([]);
  private asks = 0;
  private async clashes() {
    const d = this.draft(), mine = ++this.asks;
    if (!d['start_at'] || !d['end_at'] || d['end_at'] <= d['start_at']) return this.clash.set([]);
    const filters = [{ field: 'start_at', op: '<', value: d['end_at'] }, { field: 'end_at', op: '>', value: d['start_at'] }, ...(this.rec() ? [{ field: 'id', op: '!=', value: this.rec()!['id'] }] : [])];
    const found = await this.api.list(this.object(), { scope: 'mine', filters, fields: ['subject', 'start_at'], sort: ['start_at'], limit: 3 }).catch(() => ({ records: [] }));
    if (mine === this.asks) this.clash.set(found.records);
  }
  protected readonly timeOf = timeOf;

  protected openTwin(m: SameMatch) {
    this.open.set(false);
    this.router.navigate(['/o', m.object, m.id]);
  }

  protected named(object: string, name: string): Rec {
    const o = this.api.object(object)!;
    const field = o.fields.find(f => f.name === o.name_field);
    if (field && this.api.editable(o, field)) return { [field.name]: name };
    const [firstName, ...last] = name.split(' ');
    return last.length ? { first_name: firstName, last_name: last.join(' ') } : { last_name: name };
  }

  protected made(field: Field, rec: Rec) {
    this.making.set(undefined);
    this.set({ [field.name]: rec['id'], [field.name + '.name']: rec[this.api.object(field.lookup!)!.name_field ?? 'name'], [field.name + '.object']: field.lookup });
  }

  protected toFirst() {
    this.form()?.nativeElement.querySelector<HTMLElement>('[aria-invalid=true], .invalid')?.focus();
  }

  /**
   * A new case is often written while its customer is on the phone: there Enter goes on to the
   * next field, or picks in the one that offers a list, and only Save saves.
   */
  protected onward(e: Event) {
    if (this.taken()) onward(e, this.form()!.nativeElement);
  }

  protected async save(again = false) {
    const o = this.o()!, d = this.draft(), was = this.rec();
    const shown = [...this.main(), ...this.rest()];
    const missing = shown.filter(f => f.is_required && (d[f.name] == null || d[f.name] === ''));
    if (missing.length || (this.person() && !this.called())) {
      this.errors.set({ ...Object.fromEntries(missing.map(f => [f.name, `Add the ${lower(f.label)}.`])), ...(this.person() && !this.called() ? { first_name: needsOne() } : {}) });
      if (missing.some(f => this.rest().includes(f))) this.more.set(true);
      return void setTimeout(() => this.toFirst());
    }
    const values: Rec = {}, seen: Rec = {};
    for (const f of shown) {
      const now = d[f.name] ?? null;
      if (was ? JSON.stringify(now) !== JSON.stringify(was[f.name] ?? null) : now != null && now !== '' && !(Array.isArray(now) && !now.length)) {
        values[f.name] = now;
        if (was) seen[f.name] = was[f.name] ?? null;
      }
    }
    for (const [k, v] of Object.entries(this.preset())) {
      if (k.includes('.') || values[k] !== undefined) continue;
      if (!was) values[k] = v;
      // An edit saves what it presets as a change, unless the form shows that field: then it saves as it was left there.
      else if (!shown.some(f => f.name === k) && JSON.stringify(v) !== JSON.stringify(was[k] ?? null)) [values[k], seen[k]] = [v, was[k] ?? null];
    }
    if (this.handed() && d['owner_id'] == null) values['owner_id'] = null;
    if (this.handed() && d['owner_team_id'] == null) values['owner_team_id'] = null;
    this.saving.set(true);
    try {
      const rec = was ? (Object.keys(values).length ? await this.api.change(o.name, was['id'], values, seen) : was) : await this.api.create(o.name, values);
      this.saved.emit(rec);
      if (again) {
        this.toasts.show(`Saved ${quote(String(rec[o.name_field ?? 'name'] ?? o.label))}`);
        this.open.set(false);
        setTimeout(() => this.open.set(true));
      } else {
        this.open.set(false);
      }
    } catch (e) {
      const said = refusal(e), errors: Record<string, string> = {};
      for (const line of said.lines) {
        const key = shown.some(f => f.name === line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
      if (Object.keys(errors).some(k => this.rest().some(f => f.name === k))) this.more.set(true);
      setTimeout(() => this.toFirst());
    } finally {
      this.saving.set(false);
    }
  }
}
