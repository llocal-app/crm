import { Component, computed, inject, input, signal } from '@angular/core';
import { Api, Hit, Obj, refusal } from '../api';
import { Lookup } from '../form/input';
import { Glyph, Info, Late, Phrase } from '../marks/marks';
import { Condition } from '../flows/condition';
import { Checked, SetupApi } from './api';
import { Word, Words, condition } from '../flows/words';
import { Toasts } from '../../ui';
import { brief } from '../format';
import { bold, parts, t } from '../i18n';
import { token } from './formula';

const registry = ['created_by', 'created_at', 'updated_by', 'updated_at', 'last_activity_at', 'last_viewed_at', 'owner_team_id'];
export function insertable(o: Obj, but = '') {
  const order = (o.sections ?? []).flatMap(s => s.fields), at = (n: string) => (order.includes(n) ? order.indexOf(n) : 999);
  return o.fields.filter(f => !registry.includes(f.name) && f.name !== but).sort((a, b) => at(a.name) - at(b.name));
}

interface Rule { id?: number; name: string; criteria: string; message: string; field?: string; is_active: boolean; broken?: string }

@Component({
  selector: 'app-rules',
  imports: [Condition, Glyph, Info, Late, Lookup, Phrase, Words],
  template: `
    @if (editing(); as r) {
      <form class="card rulef" (submit)="$event.preventDefault(); save()" [attr.aria-label]="t('audit.rule', 'Rule')">
        <div class="field"><label for="ru-n">{{ t('common.name', 'Name') }}</label><input id="ru-n" [value]="r.name" (input)="set('name', $any($event.target).value)" [placeholder]="t('rules.name_like', 'Amount only goes up')" autofocus /></div>
        <div class="field"><span class="field-label" id="ru-c-l"><app-i m="blocks" [s]="14" />{{ t('rules.when', 'Stop the save when') }}<app-info [text]="t('rules.when_about', 'Said in words: a field, what it is, and a value. A save that meets it is stopped, and its sentence is shown. Write a formula for anything the words can’t say.')" /></span>
          <app-condition inputId="ru-c" [label]="t('rules.when', 'Stop the save when')" [rows]="3" [object]="object()" [changes]="true" [value]="r.criteria" (valueChange)="set('criteria', $event)" [fields]="insertable()" [error]="check()?.error" [pos]="check()?.pos" [ok]="check() && !check()!.error ? t('formula.reads_well', 'Reads well') : ''" />
        </div>
        <div class="field"><label for="ru-m">{{ t('rules.say', 'Say') }}</label><input id="ru-m" [value]="r.message" (input)="set('message', $any($event.target).value)" [placeholder]="t('rules.say_like', 'What to change, in a sentence')" /></div>
        <div class="field"><label for="ru-f">{{ t('rules.beside', 'Beside') }}</label>
          <select id="ru-f" [value]="r.field ?? ''" (change)="set('field', $any($event.target).value)"><option value="">{{ t('rules.top', 'The top of the form') }}</option>@for (f of fields(); track f.name) {<option [value]="f.name" [selected]="f.name === r.field">{{ f.label }}</option>}</select>
          @if (named().length) {
            <div class="ru-pick" role="group" [attr.aria-label]="t('rules.beside_named', 'Beside a field it asks about')"><span class="meta">{{ t('rules.beside_named', 'Beside a field it asks about') }}</span>@for (f of named(); track f.name) {<button type="button" class="chip" [class.on]="r.field === f.name" [attr.aria-pressed]="r.field === f.name" (click)="set('field', f.name)">{{ f.label }}</button>}</div>
          }
          <div class="ru-at" role="status" [attr.aria-label]="r.field ? t('rules.shows_beside', 'Shows beside {field}', { field: label(r.field) }) : t('rules.shows_top', 'Shows at the top of the form')">
            <span class="meta">{{ r.field ? t('rules.shows_beside', 'Shows beside {field}', { field: label(r.field) }) : t('rules.shows_top', 'Shows at the top of the form') }}</span>
            <span class="ru-mock" aria-hidden="true">@if (r.field) {<b>{{ label(r.field) }}</b><i></i>}<app-late>{{ r.message || t('rules.its_sentence', 'Its sentence') }}</app-late></span>
          </div>
        </div>
        <div class="field try"><span class="field-label">{{ t('rules.try', 'Try it on {vowel, select, yes {an} other {a}} {object, lower}', { vowel: /^[aeiou]/i.test(object().label) ? 'yes' : 'no', object: object().label }) }}</span>
          <app-lookup [object]="object().name" [id]="sample()?.id ?? null" [name]="sample()?.name ?? null" (picked)="trySample($event)" />
          @if (tried(); as so) {
            <p class="tried" [class.stops]="so === 'stops'" role="status">@if (so === 'stops') {<app-i m="blocks" [s]="16" /><app-phrase [of]="parts('rules.stops', '{stops} a save of {name}: “{message}”', { stops: bold(t('rules.stops_word', 'Stops')), name: sample()!.name, message: r.message || t('rules.its_sentence_in', 'its sentence') })" />} @else if (so === 'passes') {<app-i m="done" [s]="16" [b]="true" />{{ t('rules.lets', 'Lets a save of {name} through', { name: sample()!.name }) }}} @else {{{ so }}}</p>
          }
        </div>
        @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
        <div class="nf3-f">
          @if (r.id) {<button type="button" class="btn quiet rm" (click)="remove(r)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button>}
          <button type="button" class="btn quiet" (click)="editing.set(undefined)">{{ t('common.cancel', 'Cancel') }}</button>
          <button class="btn primary" [disabled]="!r.name.trim() || !r.criteria.trim() || !r.message.trim() || !!check()?.error || busy()">{{ t('rules.save', 'Save rule') }}</button>
        </div>
      </form>
    } @else if (rules().length) {
      <div class="rules-h"><span class="grow"></span><button type="button" class="btn sm primary" (click)="start()"><app-i m="add" [s]="16" />{{ t('skillset.new_rule', 'New rule') }}</button></div>
    }
    @if (rules().length) {
      <ul class="sheet rulel">
        @for (r of rules(); track r.id) {
          <li [class.off]="!r.is_active">
            <app-i m="blocks" [s]="18" />
            <button type="button" class="rl-t" (click)="start(r)"><b>{{ r.name }}</b><app-words class="rl-c" [words]="said(r.criteria)" [title]="r.criteria" />
              <span class="rl-m">“{{ r.message }}”@if (r.field) {<span class="meta"> · {{ t('rules.beside_field', 'beside {field}', { field: label(r.field) }) }}</span>}</span>
              @if (r.broken) {<app-late>{{ r.broken }}</app-late>}
            </button>
            <input type="checkbox" role="switch" class="swi" [checked]="r.is_active" [attr.aria-label]="t('rules.is_on', '{name} is on', { name: r.name })" (change)="toggle(r, $any($event.target).checked)" />
          </li>
        }
      </ul>
    } @else if (!editing()) {
      <div class="state"><span class="lg"><app-i m="rules" [s]="24" /></span><h2>{{ t('rules.none', 'No rules yet') }}</h2><p>{{ t('rules.none_why', 'A rule stops a save that breaks it, and says why beside the field.') }}</p><button type="button" class="btn primary" (click)="start()">{{ t('skillset.new_rule', 'New rule') }}</button></div>
    }
  `,
})
export class Rules {
  readonly object = input.required<Obj>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly editing = signal<Rule | undefined>(undefined);
  protected readonly check = signal<Checked | undefined>(undefined);
  protected readonly sample = signal<Hit | undefined>(undefined);
  protected readonly tried = signal<string>('');
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  private n = 0;

  protected readonly rules = computed(() => ((this.object() as { rules?: Rule[] }).rules ?? []));
  protected readonly fields = computed(() => insertable(this.object()).filter(f => this.api.editable(this.object(), f)));

  protected readonly insertable = computed(() => insertable(this.object()));
  protected said(text: string): Word[] {
    const w = condition(this.api, this.object().name, text);
    return w.length === 1 && w[0].k === 'code' ? [{ k: 'chip', v: t('rules.own_formula', 'Its own formula') }] : w;
  }
  protected label(name: string) { return this.object().fields.find(f => f.name === name)?.label ?? name; }
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected readonly named = computed(() => {
    const text = this.editing()?.criteria ?? '', words = new Set((text.replace(/"(?:[^"\\]|\\.)*"/g, '').match(/[A-Za-z_]\w*/g) ?? []).map(w => w.toLowerCase()));
    return this.fields().filter(f => [f.name, token(f), (f as { alias?: string }).alias ?? ''].some(n => words.has(n.toLowerCase()))).slice(0, 4);
  });

  protected start(r?: Rule) {
    this.problem.set('');
    this.tried.set('');
    this.check.set(undefined);
    this.editing.set(r ? { ...r } : { name: '', criteria: '', message: '', is_active: true });
    if (r) this.recheck();
  }

  protected set(key: keyof Rule, value: string) {
    this.editing.update(r => ({ ...r!, [key]: value }));
    if (key === 'criteria') this.recheck();
  }

  private recheck() {
    const n = ++this.n, text = this.editing()!.criteria;
    this.tried.set('');
    if (!text.trim()) return this.check.set(undefined);
    setTimeout(async () => {
      if (n !== this.n) return;
      const c = await this.setup.check(this.object().name, text, '', true).catch(e => ({ error: refusal(e).lines[0].text }));
      if (n === this.n) {
        this.check.set(c);
        if (!c.error && this.sample()) this.trySample(this.sample()!);
      }
    }, 250);
  }

  protected async trySample(hit: Hit | null) {
    this.sample.set(hit ?? undefined);
    this.tried.set('');
    const r = this.editing()!;
    if (!hit || !r.criteria.trim() || this.check()?.error) return;
    try {
      this.tried.set((await this.setup.tryRule(this.object().name, r.criteria, hit.id)).refuses ? 'stops' : 'passes');
    } catch (e) {
      this.tried.set(refusal(e).lines[0].text);
    }
  }

  protected async save() {
    const r = this.editing()!;
    this.busy.set(true);
    this.problem.set('');
    try {
      await this.setup.saveRule(this.object().name, { id: r.id, name: r.name.trim(), criteria: r.criteria, message: r.message.trim(), field: r.field || undefined, is_active: r.is_active });
      this.toasts.show(t('rules.saved', 'Saved the rule “{name}”', { name: brief(r.name.trim()) }));
      this.editing.set(undefined);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }

  protected async toggle(r: Rule, on: boolean) {
    try {
      await this.setup.saveRule(this.object().name, { id: r.id, name: r.name, criteria: r.criteria, message: r.message, field: r.field, is_active: on });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected async remove(r: Rule) {
    try {
      await this.setup.removeRule(r.id!);
      this.editing.set(undefined);
      this.toasts.show(t('rules.removed', 'Removed the rule “{name}”', { name: brief(r.name) }), { undo: () => this.setup.saveRule(this.object().name, { name: r.name, criteria: r.criteria, message: r.message, field: r.field, is_active: r.is_active }) });
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
}
