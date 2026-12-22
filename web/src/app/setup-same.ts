import { HttpClient } from '@angular/common/http';
import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Field, Obj, refusal } from './api';
import { num } from './crm/format';
import { Glyph, Info, Late, Meaning, Share, Tile } from './crm/marks';
import { Does, How, Same, SameFigures, SamePart, SameRule, comparable, does, hows } from './same-api';
import { vendors } from './setup-import';
import { Toasts, quote } from './ui';
import { parts, slot, t } from './i18n';

interface Draft { id?: number; object: string; name: string; parts: SamePart[]; action: Does; survivor: 'older' | 'newer'; source: string; is_active: boolean; is_standard?: boolean; sureness?: number; named: boolean }

const order = ['lead', 'contact', 'account'];
const glyphOf = Object.fromEntries(does.map(d => [d.value, d.glyph])) as Record<Does, Meaning>;
const saysOf = Object.fromEntries(does.map(d => [d.value, d.says])) as Record<Does, string>;

/** This month's work of the rules, drawn: merged by rules, merged by people, kept apart, and what waits: every pair the month found is in one of them. */
@Component({
  selector: 'app-same-month',
  imports: [Glyph, RouterLink],
  template: `
    @if (f(); as f) {
      <div class="sm-fig" role="img" [attr.aria-label]="t('same.month_aloud', '{rules, number} merged by rules, {people, number} merged by people, {apart, number} kept apart and {waiting, number} waiting this month', { rules: f.merged_by_rules, people: f.merged_by_people, apart: f.kept_apart, waiting: f.waiting })">
        <span class="sm-k">This month</span>
        <span class="sm-n rules"><b>{{ num(f.merged_by_rules) }}</b><span><crm-i m="merge" [s]="14" [b]="true" />by rules</span></span>
        <span class="sm-n people"><b>{{ num(f.merged_by_people) }}</b><span><crm-i m="person" [s]="14" [b]="true" />by people</span></span>
        <span class="sm-n apart"><b>{{ num(f.kept_apart) }}</b><span><crm-i m="apart" [s]="14" [b]="true" />{{ t('same.kept_apart', 'kept apart') }}</span></span>
        <a class="sm-n waits" routerLink="/duplicates"><b>{{ num(f.waiting) }}</b><span><crm-i m="ask" [s]="14" [b]="true" />waiting</span></a>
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

/**
 * Duplicate rules: each rule one sentence of chips ("Two contacts are the same when their
 * email is the same address"), what a match does as four pictures, how many records it guards
 * and how far its sweep of the records already here has got; this month's merges drawn at the
 * top. A rule opens into its chips where it stands; a rule the CRM came with is switched off,
 * never removed.
 */
@Component({
  selector: 'app-setup-same',
  styleUrl: './setup-same.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, NgTemplateOutlet, SameMonth, Share, Tile],
  template: `
    <header class="su-head">
      <h1>Duplicate rules</h1>
      <crm-info text="A rule says when two records are the same, and what happens when they meet: merged by itself, a person asked, the person typing warned, or the save blocked. A new rule is swept over the records already here." />
      @if (!draft()) {<button type="button" class="btn primary" (click)="start()"><crm-i m="add" [s]="18" />New rule</button>}
    </header>
    <app-same-month [f]="figures()" />
    @if (failed(); as said) {
      <div class="state"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ said }}</h2><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!rules()) {
      <div class="sheet sr-bone" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3, 4]; track r) {<div><span class="skel sq"></span><span class="skel" [style.width.%]="40 + r * 7"></span><span class="skel" [style.width.%]="12"></span></div>}</div>
    } @else {
      @if (draft() && !draft()!.id) {<ng-container *ngTemplateOutlet="editor" />}
      @for (g of groups(); track g.o.name) {
        <section class="sr-g" [attr.aria-label]="g.o.plural_label">
          <h2><crm-tile [object]="g.o.name" size="sm" />{{ g.o.plural_label }}<span class="sr-when">{{ twoWords(g.o) }}</span></h2>
          <ul class="sheet sr-list">
            @for (r of g.rules; track r.id) {
              @if (draft()?.id === r.id) {
                <li class="sr-open"><ng-container *ngTemplateOutlet="editor" /></li>
              } @else {
                <li [class.off]="!r.is_active">
                  <span [class]="'sr-do ' + r.action" [title]="says(r.action)"><crm-i [m]="glyph(r.action)" [s]="18" /></span>
                  <button type="button" class="sr-t" (click)="start(r)" [attr.aria-label]="'Change ' + r.name">
                    <b>{{ r.name }}</b>
                    <span class="sr-s">
                      @for (p of r.parts; track $index; let i = $index) {
                        @if (i) {<span>{{ andWords }}</span>}
                        <span class="chip">{{ (p.labels ?? p.fields).join(orWords) }}</span><span>{{ how(p.how, g.o, p.fields) }}</span>
                      }
                      <span class="sr-then"><crm-i m="then" [s]="12" [b]="true" />{{ says(r.action) }}</span>
                    </span>
                    @if (r.broken) {<crm-late>{{ r.broken }}</crm-late>}
                  </button>
                  <span class="sr-guard">
                    @if (r.sweep; as w) {
                      <span class="sr-sweep" role="status"><crm-share [p]="w.total ? Math.round(w.done / w.total * 100) : 0" /><span class="meta">{{ sweeping(w) }}</span></span>
                    } @else {
                      <span class="meta">@for (p of guarded(g.o, r); track $index) {@if (p.slot) {<b>{{ num(r.guards) }}</b>} @else {{{ p.text }}}}<crm-info [text]="t('same.checked_what', 'The records holding a value this rule compares: each new one is checked against them.')" /></span>
                    }
                  </span>
                  <input type="checkbox" role="switch" class="swi" [checked]="r.is_active" [attr.aria-label]="r.name + ' is on'" (change)="toggle(r, $any($event.target).checked)" />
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
        <form class="card sr-f" (submit)="$event.preventDefault(); save()" [attr.aria-label]="d.id ? 'Change ' + d.name : 'New rule'">
          <div class="sr-line" role="group" aria-label="When two are the same">
            <span>{{ twoWordsBefore }}</span>
            @if (d.id) {<span class="chip"><crm-tile [object]="d.object" size="xs" />{{ o.plural_label.toLowerCase() }}</span>}
            @else {<select class="chip" aria-label="Records" (change)="objectTo($any($event.target).value)">@for (x of objects(); track x.name) {<option [value]="x.name" [selected]="x.name === d.object">{{ x.plural_label.toLowerCase() }}</option>}</select>}
            <span>{{ sameWhen }}</span>
            @for (p of d.parts; track $index; let i = $index) {
              @if (i) {<span>{{ andWords }}</span>}
              <span class="sr-part">
                @for (f of p.fields; track $index; let j = $index) {
                  @if (j) {<span>{{ orWords.trim() }}</span>}
                  <select class="chip" [class.need]="!f" [attr.aria-label]="'Field ' + (i + 1) + (j ? ' or ' + (j + 1) : '')" (change)="fieldTo(i, j, $any($event.target).value)">
                    @if (!f) {<option value="" disabled selected>a field</option>}
                    @for (c of fieldsFor(o, p.how); track c.name) {<option [value]="c.name" [selected]="c.name === f">{{ c.label }}</option>}
                  </select>
                }
                <select class="chip" [attr.aria-label]="'How ' + (i + 1)" (change)="howTo(i, $any($event.target).value)">
                  @for (h of howList; track h) {<option [value]="h" [selected]="h === p.how">{{ how(h, o, p.fields) }}</option>}
                </select>
                @if (p.fields.length < 3 && p.fields[0]) {<button type="button" class="btn quiet sm" [attr.aria-label]="'Or another field, ' + (i + 1)" (click)="orField(i)"><crm-i m="add" [s]="14" />{{ orWords.trim() }}</button>}
                @if (d.parts.length > 1) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="'Take away part ' + (i + 1)" (click)="dropPart(i)"><crm-i m="close" [s]="14" /></button>}
              </span>
            }
            @if (d.parts.length < 3) {<button type="button" class="btn quiet sm" (click)="addPart()"><crm-i m="add" [s]="14" />{{ andWords }}</button>}
          </div>

          <div class="sr-does" role="radiogroup" aria-label="When they meet">
            @for (x of doesList; track x.value) {
              <label class="sr-opt" [class.on]="d.action === x.value" [class.no]="x.value === 'merge' && !mergeable()" [title]="x.value === 'merge' && !mergeable() ? mergeWhy : x.tip">
                <input type="radio" class="sr-only" name="sr-does" [checked]="d.action === x.value" [disabled]="x.value === 'merge' && !mergeable()" (change)="set({ action: x.value })" />
                <span [class]="'sr-pic ' + x.value" aria-hidden="true"><i></i><i></i></span>
                <span class="sr-w"><crm-i [m]="x.glyph" [s]="16" />{{ x.says }}</span>
                @if (x.value === 'merge' && !mergeable()) {<small class="sr-why">{{ t('same.merge_only', 'Only an email, on a lead or a contact, merges by itself') }}</small>}
              </label>
            }
          </div>

          <p class="sr-line sr-def" role="group" aria-label="What a merge keeps">
            <crm-i m="merge" [s]="16" />
            <span>{{ keepsWords }}</span>
            <select class="chip" aria-label="Which record stays" (change)="set({ survivor: $any($event.target).value })"><option value="older" [selected]="d.survivor === 'older'">the older record</option><option value="newer" [selected]="d.survivor === 'newer'">the newer record</option></select>
            <span>{{ winsWords }}</span>
            <select class="chip" aria-label="Whose values win" (change)="set({ source: $any($event.target).value })"><option value="" [selected]="!d.source">the value changed last</option>@for (v of vendors; track v.id) {<option [value]="v.id" [selected]="v.id === d.source">{{ fromWords(v.name) }}</option>}</select>
          </p>

          <div class="sr-name field"><label for="sr-n">Name</label><input id="sr-n" [value]="d.name" (input)="set({ name: $any($event.target).value, named: true })" /></div>
          @if (problem()) {<p class="form-error" role="alert"><crm-i m="late" [s]="18" />{{ problem() }}</p>}
          <div class="nf3-f">
            @if (d.id && !d.is_standard) {<button type="button" class="btn quiet rm" (click)="remove(d)"><crm-i m="delete" [s]="16" />Remove</button>}
            <button type="button" class="btn quiet" (click)="draft.set(undefined)">Cancel</button>
            <button class="btn primary" [disabled]="!ready() || busy()">Save rule</button>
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
  protected readonly vendors = vendors;
  protected readonly doesList = does;
  protected readonly howList = Object.keys(hows) as How[];
  protected readonly twoWordsBefore = 'Two';
  protected readonly sameWhen = 'are the same when their';
  protected readonly andWords = 'and their';
  protected readonly orWords = ' or ';
  protected readonly keepsWords = 'A merge keeps';
  protected readonly winsWords = 'and each field takes';
  protected readonly mergeWhy = 'Only a lead’s or a contact’s email, on its own, is sure enough to merge by itself.';

  protected readonly rules = signal<SameRule[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly draft = signal<Draft | undefined>(undefined);
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly figures = signal<SameFigures | undefined>(undefined);

  /** Objects whose records have owners: what a rule can be about. */
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.fields.some(f => f.name === 'owner_id') && !['task', 'event'].includes(o.name)));
  protected readonly groups = computed(() => {
    const by = new Map<string, SameRule[]>();
    for (const r of this.rules() ?? []) by.set(r.object, [...(by.get(r.object) ?? []), r]);
    const rank = (n: string) => (order.includes(n) ? order.indexOf(n) : 9);
    return [...by].filter(([n]) => this.api.object(n)).sort(([a], [b]) => rank(a) - rank(b)).map(([n, rules]) => ({ o: this.api.object(n)!, rules }));
  });
  protected readonly mergeable = computed(() => {
    const d = this.draft();
    return !!d && ['lead', 'contact'].includes(d.object) && d.parts.length === 1 && d.parts[0].how === 'email';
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
    // While a sweep is under way the page asks for the due work itself, so it is seen to run.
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
  protected says(d: Does) { return saysOf[d]; }
  /** How a part compares, as its sentence says it: the same value of a lookup is the same record of its object. */
  protected how(h: How, o: Obj, fields: string[]) {
    const to = new Set(fields.map(f => o.fields.find(x => x.name === f)).map(f => (f?.type === 'lookup' ? f.lookup : undefined)));
    const thing = to.size === 1 && [...to][0] ? this.api.object([...to][0]!)?.label : undefined;
    return h === 'exact' && thing ? t('same.how_record', 'is the same {thing, lower}', { thing }) : hows[h].says;
  }
  /** Said once over an object's rules: each rule's chips finish the sentence. */
  protected twoWords(o: Obj) { return t('same.two_when', 'Two {plural, lower} are the same when their…', { plural: o.plural_label }); }
  /** What the rule's number counts, in one line: the records with every field it compares filled, so a rule on a field few fill shows few. */
  protected guarded(o: Obj, r: { of: number; parts: { fields: string[]; labels?: string[] }[] }) {
    return parts('same.guards', '{n} of {total, number} {plural, lower} have {fields}', { n: slot('n'), total: r.of, plural: o.plural_label, fields: r.parts.map(p => (p.labels ?? p.fields).join(this.orWords)).join(', ') });
  }
  protected sweeping(w: { done: number; total: number }) { return `Sweeping ${num(w.done)} of ${num(w.total)}`; }
  protected fromWords(name: string) { return `the value from ${name}`; }
  protected fieldsFor(o: Obj, how: How): Field[] { return o.fields.filter(f => comparable(o, f, how) && !o.hidden.includes(f.name)); }

  protected start(r?: SameRule) {
    this.problem.set('');
    const object = r?.object ?? (this.objects().find(o => o.name === 'contact') ?? this.objects()[0]).name;
    this.draft.set(r ? { id: r.id, object, name: r.name, parts: r.parts.map(p => ({ fields: [...p.fields], how: p.how })), action: r.action, survivor: r.survivor, source: r.source ?? '', is_active: r.is_active, is_standard: r.is_standard, sureness: r.sureness, named: true }
      : { object, name: '', parts: [{ fields: [''], how: 'exact' }], action: 'ask', survivor: 'older', source: '', is_active: true, named: false });
  }

  protected set(change: Partial<Draft>) {
    this.draft.update(d => {
      const next = { ...d!, ...change };
      if (next.action === 'merge' && !(['lead', 'contact'].includes(next.object) && next.parts.length === 1 && next.parts[0].how === 'email')) next.action = 'ask';
      if (!next.named) {
        const o = this.api.object(next.object)!, first = o.fields.find(f => f.name === next.parts[0].fields[0]);
        next.name = first ? `Same ${first.label.toLowerCase()}` : '';
      }
      return next;
    });
  }
  private parts(change: (parts: SamePart[]) => SamePart[]) { this.set({ parts: change(this.draft()!.parts.map(p => ({ ...p, fields: [...p.fields] }))) }); }

  protected objectTo(object: string) { this.set({ object, parts: [{ fields: [''], how: 'exact' }] }); }
  /** A field picked suggests how to compare it: an address as an address, a number as a number. */
  protected fieldTo(i: number, j: number, name: string) {
    const f = this.api.field(this.draft()!.object, name)!;
    this.parts(ps => {
      ps[i].fields[j] = name;
      if (j === 0) ps[i].how = ({ email: 'email', phone: 'phone', url: 'domain' } as Record<string, How>)[f.type] ?? (name === 'name' || name === 'company' ? (this.draft()!.object === 'account' || name === 'company' ? 'company' : 'name') : 'exact');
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
      this.toasts.show(`Saved ${quote(d.name.trim())}`);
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
      this.toasts.show(on ? `${r.name} is on` : `${r.name} is off`);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    await this.load();
  }

  protected async remove(d: Draft) {
    try {
      await this.same.removeRule(d.id!);
      this.draft.set(undefined);
      this.toasts.show(`Removed ${quote(d.name)}`);
      await this.load();
    } catch (e) {
      this.problem.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

/** Setup home's tile: each rule as what it does, how many are on, and how many pairs wait. */
@Component({
  selector: 'app-setup-same-tile',
  imports: [Glyph, RouterLink],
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
    <h2><a routerLink="/setup/duplicates"><crm-i m="merge" [s]="18" />Duplicate rules</a></h2>
    <div class="su-p">
      @if (rules(); as rules) {
        <span class="sst-r" role="img" [attr.aria-label]="on() + ' of ' + rules.length + ' rules are on'">@for (g of byObject(); track g.object) {<span class="sst-g"><small>{{ g.label }}</small>@for (r of g.rules; track r.id) {<span [class]="r.action + (r.is_active ? '' : ' off')" [title]="said(r)" (pointerenter)="pointed.set(said(r))" (pointerleave)="pointed.set('')"><crm-i [m]="glyph(r.action)" [s]="14" /></span>}</span>}</span>
        <p class="meta sst-k">@for (d of shownDoes(); track d) {<span><span [class]="'sst-sq ' + d"><crm-i [m]="glyph(d)" [s]="12" /></span>{{ says(d) }}</span>}</p>
        <p class="su-n">@if (pointed(); as p) {<b>{{ p }}</b>} @else {<span><b>{{ on() }}</b> on</span>@if (waiting(); as n) {<a class="sst-w" routerLink="/duplicates"><b>{{ n }}</b> waiting</a>}}</p>
      } @else if (failed()) {
        <span class="su-fail">Didn’t load<button type="button" (click)="load()">Try again</button></span>
      } @else {
        <span class="sst-r" role="status" aria-label="Loading">@for (b of [0, 1, 2, 3, 4, 5]; track b) {<span class="skel"></span>}</span>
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
  protected says(d: Does) { return saysOf[d]; }
  /** A square's rule, in words: its name and what it does. */
  protected said(r: SameRule) { return t('same.rule_does', '{rule}: {does}', { rule: r.name, does: r.is_active ? saysOf[r.action] : t('same.rule_off', 'off') }); }
  /** The rule under the pointer: its name stands where the count was, so no square waits on a tooltip. */
  protected readonly pointed = signal('');
  /** The rules by the object they guard, each group named by it: no square waits on a tooltip to say what it is about. */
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
  /** What each square means, said under them for the kinds there are. */
  protected readonly shownDoes = computed(() => does.map(d => d.value).filter(d => this.rules()?.some(r => r.action === d)));
  protected readonly t = t;

  constructor() {
    this.load();
  }
  protected load() {
    this.failed.set(false);
    this.same.rules().then(r => this.rules.set(r), () => this.failed.set(true));
    this.same.figures().then(f => this.waiting.set(f.waiting), () => undefined);
  }
}
