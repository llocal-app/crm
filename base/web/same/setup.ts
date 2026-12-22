import { HttpClient } from '@angular/common/http';
import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Field, Obj, refusal } from '../api';
import { brief, num } from '../format';
import { Glyph, Info, Late, Meaning, Phrase, Share, Tile } from '../marks/marks';
import { Does, How, Same, SameFigures, SamePart, SameRule, comparable, does, hows, own } from './api';
import { own as moves } from '../import/vendors';
import { own as core, startOn } from '../setup/kind';
import { Toasts } from '../../ui';
import { bold, parts, slot, t } from '../i18n';
import { Said, app } from '../manifest';

interface Draft { id?: number; object: string; name: string; parts: SamePart[]; action: Does; survivor: 'older' | 'newer'; source: string; is_active: boolean; is_standard?: boolean; sureness?: number; named: boolean }

const glyphOf = Object.fromEntries(does.map(d => [d.value, d.glyph])) as Record<Does, Meaning>;
const saysOf = Object.fromEntries(does.map(d => [d.value, d.says])) as Record<Does, Said>;
const merges = (d: { object: string; parts: SamePart[] }) => own().merges.on.includes(d.object) && d.parts.length === 1 && d.parts[0].how === 'email';

@Component({
  selector: 'app-same-month',
  imports: [Glyph, RouterLink],
  template: `
    @if (f(); as f) {
      <div class="sm-fig" role="img" [attr.aria-label]="t('same.month_aloud', '{rules, number} merged by rules, {people, number} merged by people, {apart, number} kept apart and {waiting, number} waiting this month', { rules: f.merged_by_rules, people: f.merged_by_people, apart: f.kept_apart, waiting: f.waiting })">
        <span class="sm-k">{{ t('same.month', 'This month') }}</span>
        <span class="sm-n rules"><b>{{ num(f.merged_by_rules) }}</b><span><app-i m="merge" [s]="14" [b]="true" />{{ t('same.by_rules', 'by rules') }}</span></span>
        <span class="sm-n people"><b>{{ num(f.merged_by_people) }}</b><span><app-i m="person" [s]="14" [b]="true" />{{ t('same.by_people', 'by people') }}</span></span>
        <span class="sm-n apart"><b>{{ num(f.kept_apart) }}</b><span><app-i m="apart" [s]="14" [b]="true" />{{ t('same.kept_apart', 'kept apart') }}</span></span>
        <a class="sm-n waits" routerLink="/duplicates"><b>{{ num(f.waiting) }}</b><span><app-i m="ask" [s]="14" [b]="true" />{{ t('same.waiting', 'waiting') }}</span></a>
        <span class="sm-bar" aria-hidden="true">
          <i class="rules" [style.flex-grow]="f.merged_by_rules"></i><i class="people" [style.flex-grow]="f.merged_by_people"></i><i class="apart" [style.flex-grow]="f.kept_apart"></i><i class="waits" [style.flex-grow]="f.waiting"></i>
        </span>
      </div>
    }
  `,
})
export class SameMonth {
  readonly f = input<SameFigures>();
  protected readonly num = num;
  protected readonly t = t;
}

@Component({
  selector: 'app-setup-same',
  styleUrl: './setup.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, NgTemplateOutlet, SameMonth, Share, Tile],
  template: `
    <header class="su-head">
      <h1>{{ t('same.rules_link', 'Duplicate rules') }}</h1>
      <app-info [text]="t('same.about', 'A rule says when two records are the same, and what happens when they meet: merged by itself, a person asked, the person typing warned, or the save blocked. A new rule is swept over the records already here.')" />
      @if (!draft()) {<button type="button" class="btn primary" (click)="start()"><app-i m="add" [s]="18" />{{ t('same.new_rule', 'New rule') }}</button>}
    </header>
    <app-same-month [f]="figures()" />
    @if (failed(); as said) {
      <div class="state"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ said }}</h2><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!rules()) {
      <div class="sheet sr-bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2, 3, 4]; track r) {<div><span class="skel sq"></span><span class="skel" [style.width.%]="40 + r * 7"></span><span class="skel" [style.width.%]="12"></span></div>}</div>
    } @else {
      @if (draft() && !draft()!.id) {<ng-container *ngTemplateOutlet="editor" />}
      @for (g of groups(); track g.o.name) {
        <section class="sr-g" [attr.aria-label]="g.o.plural_label">
          <h2><app-tile [object]="g.o.name" size="sm" />{{ g.o.plural_label }}<span class="sr-when">{{ twoWords(g.o) }}</span></h2>
          <ul class="sheet sr-list">
            @for (r of g.rules; track r.id) {
              @if (draft()?.id === r.id) {
                <li class="sr-open"><ng-container *ngTemplateOutlet="editor" /></li>
              } @else {
                <li [class.off]="!r.is_active">
                  <span [class]="'sr-do ' + r.action" [title]="says(r.action)"><app-i [m]="glyph(r.action)" [s]="18" /></span>
                  <button type="button" class="sr-t" (click)="start(r)" [attr.aria-label]="t('same.change_rule', 'Change {rule}', { rule: r.name })">
                    <b>{{ r.name }}</b>
                    <span class="sr-s">
                      @for (p of r.parts; track $index; let i = $index) {
                        @if (i) {<span>{{ t('same.and_their', 'and their') }}</span>}
                        <span class="chip">{{ either(p) }}</span><span>{{ how(p.how, g.o, p.fields) }}</span>
                      }
                      <span class="sr-then"><app-i m="then" [s]="12" [b]="true" />{{ says(r.action) }}</span>
                    </span>
                    @if (r.broken) {<app-late>{{ r.broken }}</app-late>}
                  </button>
                  <span class="sr-guard">
                    @if (r.sweep; as w) {
                      <span class="sr-sweep" role="status"><app-share [p]="w.total ? Math.round(w.done / w.total * 100) : 0" /><span class="meta">{{ sweeping(w) }}</span></span>
                    } @else {
                      <span class="meta">@for (p of guarded(g.o, r); track $index) {@if (p.slot) {<b>{{ num(r.guards) }}</b>} @else {{{ p.text }}}}<app-info [text]="t('same.checked_what', 'The records holding a value this rule compares: each new one is checked against them.')" /></span>
                    }
                  </span>
                  <input type="checkbox" role="switch" class="swi" [checked]="r.is_active" [attr.aria-label]="t('same.is_on', '{rule} is on', { rule: r.name })" (change)="toggle(r, $any($event.target).checked)" />
                </li>
              }
            }
          </ul>
        </section>
      }
    }

    <ng-template #editor>
      @if (draft(); as d) {
        @let o = api.object(d.object)!;
        <form class="card sr-f" (submit)="$event.preventDefault(); save()" [attr.aria-label]="d.id ? t('same.change_rule', 'Change {rule}', { rule: d.name }) : t('same.new_rule', 'New rule')">
          <div class="sr-line" role="group" [attr.aria-label]="t('same.when_two', 'When two are the same')">
            <span>{{ t('same.two', 'Two') }}</span>
            @if (d.id) {<span class="chip"><app-tile [object]="d.object" size="xs" />{{ o.plural_label.toLowerCase() }}</span>}
            @else {<select class="chip" [attr.aria-label]="t('same.records', 'Records')" (change)="objectTo($any($event.target).value)">@for (x of objects(); track x.name) {<option [value]="x.name" [selected]="x.name === d.object">{{ x.plural_label.toLowerCase() }}</option>}</select>}
            <span>{{ t('same.when_their', 'are the same when their') }}</span>
            @for (p of d.parts; track $index; let i = $index) {
              @if (i) {<span>{{ t('same.and_their', 'and their') }}</span>}
              <span class="sr-part">
                @for (f of p.fields; track $index; let j = $index) {
                  @if (j) {<span>{{ t('same.or', 'or') }}</span>}
                  <select class="chip" [class.need]="!f" [attr.aria-label]="j ? t('same.field_or', 'Field {n} or {m}', { n: i + 1, m: j + 1 }) : t('same.field_n', 'Field {n}', { n: i + 1 })" (change)="fieldTo(i, j, $any($event.target).value)">
                    @if (!f) {<option value="" disabled selected>{{ t('same.a_field', 'a field') }}</option>}
                    @for (c of fieldsFor(o, p.how); track c.name) {<option [value]="c.name" [selected]="c.name === f">{{ c.label }}</option>}
                  </select>
                }
                <select class="chip" [attr.aria-label]="t('same.how_n', 'How {n}', { n: i + 1 })" (change)="howTo(i, $any($event.target).value)">
                  @for (h of howList; track h) {<option [value]="h" [selected]="h === p.how">{{ how(h, o, p.fields) }}</option>}
                </select>
                @if (p.fields.length < 3 && p.fields[0]) {<button type="button" class="btn quiet sm" [attr.aria-label]="t('same.or_field', 'Or another field, {n}', { n: i + 1 })" (click)="orField(i)"><app-i m="add" [s]="14" />{{ t('same.or', 'or') }}</button>}
                @if (d.parts.length > 1) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('same.drop_part', 'Take away part {n}', { n: i + 1 })" (click)="dropPart(i)"><app-i m="close" [s]="14" /></button>}
              </span>
            }
            @if (d.parts.length < 3) {<button type="button" class="btn quiet sm" (click)="addPart()"><app-i m="add" [s]="14" />{{ t('same.and_their', 'and their') }}</button>}
          </div>

          <div class="sr-does" role="radiogroup" [attr.aria-label]="t('same.when_meet', 'When they meet')">
            @for (x of doesList; track x.value) {
              <label class="sr-opt" [class.on]="d.action === x.value" [class.no]="x.value === 'merge' && !mergeable()" [title]="x.value === 'merge' && !mergeable() ? own().merges.why() : x.tip()">
                <input type="radio" class="sr-only" name="sr-does" [checked]="d.action === x.value" [disabled]="x.value === 'merge' && !mergeable()" (change)="set({ action: x.value })" />
                <span [class]="'sr-pic ' + x.value" aria-hidden="true"><i></i><i></i></span>
                <span class="sr-w"><app-i [m]="x.glyph" [s]="16" />{{ x.says() }}</span>
                @if (x.value === 'merge' && !mergeable()) {<small class="sr-why">{{ own().merges.only() }}</small>}
              </label>
            }
          </div>

          <p class="sr-line sr-def" role="group" [attr.aria-label]="t('same.what_keeps', 'What a merge keeps')">
            <app-i m="merge" [s]="16" />
            <span>{{ t('same.merge_keeps', 'A merge keeps') }}</span>
            <select class="chip" [attr.aria-label]="t('same.which_record', 'Which record stays')" (change)="set({ survivor: $any($event.target).value })"><option value="older" [selected]="d.survivor === 'older'">{{ t('same.older', 'the older record') }}</option><option value="newer" [selected]="d.survivor === 'newer'">{{ t('same.newer', 'the newer record') }}</option></select>
            <span>{{ t('same.each_takes', 'and each field takes') }}</span>
            <select class="chip" [attr.aria-label]="t('same.whose_win', 'Whose values win')" (change)="set({ source: $any($event.target).value })"><option value="" [selected]="!d.source">{{ t('same.changed_last', 'the value changed last') }}</option>@for (v of vendors; track v[0]) {<option [value]="v[0]" [selected]="v[0] === d.source">{{ t('same.value_from', 'the value from {name}', { name: v[1].name() }) }}</option>}</select>
          </p>

          <div class="sr-name field"><label for="sr-n">{{ t('common.name', 'Name') }}</label><input id="sr-n" [value]="d.name" (input)="set({ name: $any($event.target).value, named: true })" /></div>
          @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
          <div class="nf3-f">
            @if (d.id && !d.is_standard) {<button type="button" class="btn quiet rm" (click)="remove(d)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button>}
            <button type="button" class="btn quiet" (click)="draft.set(undefined)">{{ t('common.cancel', 'Cancel') }}</button>
            <button class="btn primary" [disabled]="!ready() || busy()">{{ t('same.save_rule', 'Save rule') }}</button>
          </div>
        </form>
      }
    </ng-template>
  `,
})
export class SetupSame {
  protected readonly api = inject(Api);
  private readonly same = inject(Same);
  private readonly http = inject(HttpClient);
  private readonly toasts = inject(Toasts);
  protected readonly num = num;
  protected readonly t = t;
  protected readonly Math = Math;
  protected readonly own = own;
  protected readonly vendors = Object.entries(moves().vendors);
  protected readonly doesList = does;
  protected readonly howList = Object.keys(hows) as How[];
  protected readonly rules = signal<SameRule[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly draft = signal<Draft | undefined>(undefined);
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly figures = signal<SameFigures | undefined>(undefined);

  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.fields.some(f => f.name === 'owner_id') && !app.objects[o.name]?.page));
  protected readonly groups = computed(() => {
    const by = new Map<string, SameRule[]>();
    for (const r of this.rules() ?? []) by.set(r.object, [...(by.get(r.object) ?? []), r]);
    const order = core().core, rank = (n: string) => (order.includes(n) ? order.indexOf(n) : order.length);
    return [...by].filter(([n]) => this.api.object(n)).sort(([a], [b]) => rank(a) - rank(b)).map(([n, rules]) => ({ o: this.api.object(n)!, rules }));
  });
  protected readonly mergeable = computed(() => {
    const d = this.draft();
    return !!d && merges(d);
  });
  protected readonly ready = computed(() => {
    const d = this.draft();
    return !!d && !!d.name.trim() && d.parts.every(p => p.fields.length && p.fields.every(Boolean));
  });

  constructor() {
    if (!this.api.browser) return;
    effect(() => { if (this.api.cat()) untracked(() => this.load()); });
    const stop = this.api.onChange(o => (o === 'same' || o === '*') && this.load());
    effect(onCleanup => onCleanup(() => stop()));
    effect(onCleanup => {
      if (!this.rules()?.some(r => r.sweep)) return;
      const t = setTimeout(async () => {
        await firstValueFrom(this.http.post('/api/work', {})).catch(() => undefined);
        this.load();
      }, 1200);
      onCleanup(() => clearTimeout(t));
    });
  }

  protected async load() {
    try {
      const [rules, f] = await Promise.all([this.same.rules(), this.same.figures()]);
      this.rules.set(rules);
      this.figures.set(f);
      this.failed.set('');
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected glyph(d: Does) { return glyphOf[d]; }
  protected says(d: Does) { return saysOf[d](); }
  protected how(h: How, o: Obj, fields: string[]) {
    const to = new Set(fields.map(f => o.fields.find(x => x.name === f)).map(f => (f?.type === 'lookup' ? f.lookup : undefined)));
    const thing = to.size === 1 && [...to][0] ? this.api.object([...to][0]!)?.label : undefined;
    return h === 'exact' && thing ? t('same.how_record', 'is the same {thing, lower}', { thing }) : hows[h].says();
  }
  protected twoWords(o: Obj) { return t('same.two_when', 'Two {plural, lower} are the same when their…', { plural: o.plural_label }); }
  protected guarded(o: Obj, r: { of: number; parts: { fields: string[]; labels?: string[] }[] }) {
    return parts('same.guards', '{n} of {total, number} {plural, lower} have {fields}', { n: slot('n'), total: r.of, plural: o.plural_label, fields: r.parts.map(p => this.either(p)).join(', ') });
  }
  protected either(p: { fields: string[]; labels?: string[] }) { return (p.labels ?? p.fields).join(` ${t('same.or', 'or')} `); }
  protected sweeping(w: { done: number; total: number }) { return t('same.sweeping', 'Sweeping {done, number} of {total, number}', { done: w.done, total: w.total }); }
  protected fieldsFor(o: Obj, how: How): Field[] { return o.fields.filter(f => comparable(o, f, how) && !o.hidden.includes(f.name)); }

  protected start(r?: SameRule) {
    this.problem.set('');
    const object = r?.object ?? startOn('rules', this.objects()).name;
    this.draft.set(r ? { id: r.id, object, name: r.name, parts: r.parts.map(p => ({ fields: [...p.fields], how: p.how })), action: r.action, survivor: r.survivor, source: r.source ?? '', is_active: r.is_active, is_standard: r.is_standard, sureness: r.sureness, named: true }
      : { object, name: '', parts: [{ fields: [''], how: 'exact' }], action: 'ask', survivor: 'older', source: '', is_active: true, named: false });
  }

  protected set(change: Partial<Draft>) {
    this.draft.update(d => {
      const next = { ...d!, ...change };
      if (next.action === 'merge' && !merges(next)) next.action = 'ask';
      if (!next.named) {
        const o = this.api.object(next.object)!, first = o.fields.find(f => f.name === next.parts[0].fields[0]);
        next.name = first ? t('same.default_name', 'Same {field, lower}', { field: first.label }) : '';
      }
      return next;
    });
  }
  private parts(change: (parts: SamePart[]) => SamePart[]) { this.set({ parts: change(this.draft()!.parts.map(p => ({ ...p, fields: [...p.fields] }))) }); }

  protected objectTo(object: string) { this.set({ object, parts: [{ fields: [''], how: 'exact' }] }); }
  protected fieldTo(i: number, j: number, name: string) {
    const f = this.api.field(this.draft()!.object, name)!;
    this.parts(ps => {
      ps[i].fields[j] = name;
      if (j === 0) ps[i].how = ({ email: 'email', phone: 'phone', url: 'domain' } as Record<string, How>)[f.type] ?? (own().company[this.draft()!.object] === name ? 'company' : name === 'name' ? 'name' : 'exact');
      return ps;
    });
  }
  protected howTo(i: number, how: How) {
    const o = this.api.object(this.draft()!.object)!;
    this.parts(ps => { ps[i] = { how, fields: ps[i].fields.map(f => (f && this.fieldsFor(o, how).some(c => c.name === f) ? f : '')) }; return ps; });
  }
  protected orField(i: number) { this.parts(ps => { ps[i].fields.push(''); return ps; }); }
  protected addPart() { this.parts(ps => [...ps, { fields: [''], how: 'exact' }]); }
  protected dropPart(i: number) { this.parts(ps => ps.filter((_, k) => k !== i)); }

  protected async save() {
    const d = this.draft()!, was = this.rules()?.find(r => r.id === d.id);
    this.busy.set(true);
    this.problem.set('');
    try {
      await this.same.saveRule(d.id, { object: d.object, name: d.name.trim(), parts: d.parts, action: d.action, survivor: d.survivor, source: d.source || undefined, is_active: d.is_active, sureness: was?.action === d.action ? d.sureness : undefined });
      this.draft.set(undefined);
      this.toasts.show(t('same.saved', 'Saved “{rule}”', { rule: brief(d.name.trim()) }));
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async toggle(r: SameRule, on: boolean) {
    try {
      await this.same.saveRule(r.id, { object: r.object, name: r.name, parts: r.parts.map(p => ({ fields: p.fields, how: p.how })), action: r.action, survivor: r.survivor, source: r.source, sureness: r.sureness, is_active: on });
      this.toasts.show(on ? t('same.is_on', '{rule} is on', { rule: r.name }) : t('same.is_off', '{rule} is off', { rule: r.name }));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    await this.load();
  }

  protected async remove(d: Draft) {
    try {
      await this.same.removeRule(d.id!);
      this.draft.set(undefined);
      this.toasts.show(t('same.removed', 'Removed “{rule}”', { rule: brief(d.name) }));
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

@Component({
  selector: 'app-setup-same-tile',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Phrase, RouterLink],
  host: { class: 'card su-t' },
  styles: `.sst-r{display:flex;flex-wrap:wrap;gap:6px}
.sst-r span{display:grid;place-items:center;width:24px;height:24px;border-radius:8px;background:var(--wash-strong);color:var(--ink-soft)}
.sst-k .sst-sq{display:grid;place-items:center;width:18px;height:18px;border-radius:6px;background:var(--wash-strong);color:var(--ink-soft)}
.sst-r span.merge,.sst-k .sst-sq.merge{background:var(--good-wash);color:var(--good)}
.sst-r span.ask,.sst-r span.warn,.sst-k .sst-sq.ask,.sst-k .sst-sq.warn{background:var(--warn-wash);color:var(--warn)}
.sst-r span.off{opacity:.4}
.sst-r .sst-g{display:inline-flex;flex-wrap:wrap;align-items:center;gap:4px;width:auto;height:auto;margin-inline-end:6px;background:none;border-radius:0}
.sst-r .sst-g>small{color:var(--ink-soft);font-size:11px}
a.sst-w{position:relative;z-index:1;color:var(--ink-mute)}
.sst-k{display:flex;flex-wrap:wrap;gap:2px 12px;margin:0}
.sst-k span{display:inline-flex;align-items:center;gap:4px}
a.sst-w b{color:var(--warn)}
@media (hover:hover){a.sst-w:hover{color:var(--accent-ink)}}`,
  template: `
    <h2><a routerLink="/setup/duplicates"><app-i m="merge" [s]="18" />{{ t('same.rules_link', 'Duplicate rules') }}</a></h2>
    <div class="su-p">
      @if (rules(); as rules) {
        <span class="sst-r" role="img" [attr.aria-label]="t('same.rules_on', '{n, number} of {total, number} rules are on', { n: on(), total: rules.length })">@for (g of byObject(); track g.object) {<span class="sst-g"><small>{{ g.label }}</small>@for (r of g.rules; track r.id) {<span [class]="r.action + (r.is_active ? '' : ' off')" [title]="said(r)" (pointerenter)="pointed.set(said(r))" (pointerleave)="pointed.set('')"><app-i [m]="glyph(r.action)" [s]="14" /></span>}</span>}</span>
        <p class="meta sst-k">@for (d of shownDoes(); track d) {<span><span [class]="'sst-sq ' + d"><app-i [m]="glyph(d)" [s]="12" /></span>{{ says(d) }}</span>}</p>
        <p class="su-n">@if (pointed(); as p) {<b>{{ p }}</b>} @else {<span><app-phrase [of]="parts('same.n_on', '{n} on', { n: bold(num(on())) })" /></span>@if (waiting(); as n) {<a class="sst-w" routerLink="/duplicates"><app-phrase [of]="parts('same.n_waiting', '{n} waiting', { n: bold(num(n)) })" /></a>}}</p>
      } @else if (failed()) {
        <span class="su-fail">{{ t('setup.tile.failed_load', 'Didn’t load') }}<button type="button" (click)="load()">{{ t('common.try_again', 'Try again') }}</button></span>
      } @else {
        <span class="sst-r" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2, 3, 4, 5]; track b) {<span class="skel"></span>}</span>
      }
    </div>
  `,
})
export class SameTile {
  private readonly same = inject(Same);
  protected readonly rules = signal<SameRule[] | undefined>(undefined);
  protected readonly waiting = signal(0);
  protected readonly failed = signal(false);
  protected readonly on = computed(() => (this.rules() ?? []).filter(r => r.is_active).length);
  protected glyph(d: Does) { return glyphOf[d]; }
  protected says(d: Does) { return saysOf[d](); }
  protected said(r: SameRule) { return t('same.rule_does', '{rule}: {does}', { rule: r.name, does: r.is_active ? saysOf[r.action]() : t('same.rule_off', 'off') }); }
  protected readonly pointed = signal('');
  protected readonly byObject = computed(() => {
    const out: { object: string; label: string; rules: SameRule[] }[] = [];
    for (const r of this.rules() ?? []) {
      const g = out.find(x => x.object === r.object);
      if (g) g.rules.push(r);
      else out.push({ object: r.object, label: this.api.object(r.object)?.plural_label ?? r.object, rules: [r] });
    }
    return out;
  });
  private readonly api = inject(Api);
  protected readonly shownDoes = computed(() => does.map(d => d.value).filter(d => this.rules()?.some(r => r.action === d)));
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected readonly num = num;

  constructor() {
    this.load();
  }
  protected load() {
    this.failed.set(false);
    this.same.rules().then(r => this.rules.set(r), () => this.failed.set(true));
    this.same.figures().then(f => this.waiting.set(f.waiting), () => undefined);
  }
}
