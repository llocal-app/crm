import { Component, computed, inject, input, signal } from '@angular/core';
import { Api, Hit, Obj, refusal } from './api';
import { Lookup } from './crm/input';
import { Glyph, Info, Late } from './crm/marks';
import { Condition } from './setup-condition';
import { Checked, SetupApi } from './setup-api';
import { Word, Words, condition } from './setup-flow-words';
import { Toasts, quote } from './ui';
import { t } from './i18n';
import { token } from './setup-formula';

const registry = ['created_by', 'created_at', 'updated_by', 'updated_at', 'last_activity_at', 'last_viewed_at', 'owner_team_id'];
/** The fields a formula may take, in the order of the record's page: the ones people set first. */
export function insertable(o: Obj, but = '') {
  const order = (o.sections ?? []).flatMap(s => s.fields), at = (n: string) => (order.includes(n) ? order.indexOf(n) : 999);
  return o.fields.filter(f => !registry.includes(f.name) && f.name !== but).sort((a, b) => at(a.name) - at(b.name));
}

interface Rule { id?: number; name: string; criteria: string; message: string; field?: string; is_active: boolean; broken?: string }

/**
 * An object's validation rules: each a condition that stops a save and the sentence shown
 * beside a field when it does. The condition is read as it is typed, and tried against a real
 * record before it is saved.
 */
@Component({
  selector: 'app-rules',
  imports: [Condition, Glyph, Info, Late, Lookup, Words],
  template: `
    @if (editing(); as r) {
      <form class="card rulef" (submit)="$event.preventDefault(); save()" aria-label="Rule">
        <div class="field"><label for="ru-n">Name</label><input id="ru-n" [value]="r.name" (input)="set('name', $any($event.target).value)" placeholder="Amount only goes up" autofocus /></div>
        <div class="field"><span class="field-label" id="ru-c-l"><crm-i m="blocks" [s]="14" />Stop the save when<crm-info text="Said in words: a field, what it is, and a value. A save that meets it is stopped, and its sentence is shown. Write a formula for anything the words can’t say." /></span>
          <app-condition inputId="ru-c" label="Stop the save when" [rows]="3" [object]="object()" [changes]="true" [value]="r.criteria" (valueChange)="set('criteria', $event)" [fields]="insertable()" [error]="check()?.error" [pos]="check()?.pos" [ok]="check() && !check()!.error ? 'Reads well' : ''" />
        </div>
        <div class="field"><label for="ru-m">Say</label><input id="ru-m" [value]="r.message" (input)="set('message', $any($event.target).value)" placeholder="What to change, in a sentence" /></div>
        <div class="field"><label for="ru-f">Beside</label>
          <select id="ru-f" [value]="r.field ?? ''" (change)="set('field', $any($event.target).value)"><option value="">The top of the form</option>@for (f of fields(); track f.name) {<option [value]="f.name" [selected]="f.name === r.field">{{ f.label }}</option>}</select>
          @if (named().length) {
            <div class="ru-pick" role="group" [attr.aria-label]="t('rules.beside_named', 'Beside a field it asks about')"><span class="meta">{{ t('rules.beside_named', 'Beside a field it asks about') }}</span>@for (f of named(); track f.name) {<button type="button" class="chip" [class.on]="r.field === f.name" [attr.aria-pressed]="r.field === f.name" (click)="set('field', f.name)">{{ f.label }}</button>}</div>
          }
          <div class="ru-at" role="status" [attr.aria-label]="r.field ? t('rules.shows_beside', 'Shows beside {field}', { field: label(r.field) }) : t('rules.shows_top', 'Shows at the top of the form')">
            <span class="meta">{{ r.field ? t('rules.shows_beside', 'Shows beside {field}', { field: label(r.field) }) : t('rules.shows_top', 'Shows at the top of the form') }}</span>
            <span class="ru-mock" aria-hidden="true">@if (r.field) {<b>{{ label(r.field) }}</b><i></i>}<crm-late>{{ r.message || t('rules.its_sentence', 'Its sentence') }}</crm-late></span>
          </div>
        </div>
        <div class="field try"><span class="field-label">Try it on {{ /^[aeiou]/i.test(object().label) ? 'an' : 'a' }} {{ object().label.toLowerCase() }}</span>
          <crm-lookup [object]="object().name" [id]="sample()?.id ?? null" [name]="sample()?.name ?? null" (picked)="trySample($event)" />
          @if (tried(); as t) {
            <p class="tried" [class.stops]="t === 'stops'" role="status">@if (t === 'stops') {<crm-i m="blocks" [s]="16" /><b>Stops</b> a save of {{ sample()!.name }}: “{{ r.message || 'its sentence' }}”} @else if (t === 'passes') {<crm-i m="done" [s]="16" [b]="true" />Lets a save of {{ sample()!.name }} through} @else {{{ t }}}</p>
          }
        </div>
        @if (problem()) {<p class="form-error" role="alert"><crm-i m="late" [s]="18" />{{ problem() }}</p>}
        <div class="nf3-f">
          @if (r.id) {<button type="button" class="btn quiet rm" (click)="remove(r)"><crm-i m="delete" [s]="16" />Remove</button>}
          <button type="button" class="btn quiet" (click)="editing.set(undefined)">Cancel</button>
          <button class="btn primary" [disabled]="!r.name.trim() || !r.criteria.trim() || !r.message.trim() || !!check()?.error || busy()">Save rule</button>
        </div>
      </form>
    } @else if (rules().length) {
      <div class="rules-h"><span class="grow"></span><button type="button" class="btn sm primary" (click)="start()"><crm-i m="add" [s]="16" />New rule</button></div>
    }
    @if (rules().length) {
      <ul class="sheet rulel">
        @for (r of rules(); track r.id) {
          <li [class.off]="!r.is_active">
            <crm-i m="blocks" [s]="18" />
            <button type="button" class="rl-t" (click)="start(r)"><b>{{ r.name }}</b><app-words class="rl-c" [words]="said(r.criteria)" [title]="r.criteria" />
              <span class="rl-m">“{{ r.message }}”@if (r.field) {<span class="meta"> · beside {{ label(r.field) }}</span>}</span>
              @if (r.broken) {<crm-late>{{ r.broken }}</crm-late>}
            </button>
            <input type="checkbox" role="switch" class="swi" [checked]="r.is_active" [attr.aria-label]="r.name + ' is on'" (change)="toggle(r, $any($event.target).checked)" />
          </li>
        }
      </ul>
    } @else if (!editing()) {
      <div class="state"><span class="lg"><crm-i m="rules" [s]="24" /></span><h2>No rules yet</h2><p>A rule stops a save that breaks it, and says why beside the field.</p><button type="button" class="btn primary" (click)="start()">New rule</button></div>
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
  /** The fields a rule's sentence may stand beside: every one a person fills on the form, Amount too while it is typed rather than added up. */
  protected readonly fields = computed(() => insertable(this.object()).filter(f => this.api.editable(this.object(), f)));

  protected readonly insertable = computed(() => insertable(this.object()));
  /** A rule's condition in words; one too tangled for words is named a formula, which its tooltip shows. */
  protected said(text: string): Word[] {
    const w = condition(this.api, this.object().name, text);
    return w.length === 1 && w[0].k === 'code' ? [{ k: 'chip', v: 'Its own formula' }] : w;
  }
  protected label(name: string) { return this.object().fields.find(f => f.name === name)?.label ?? name; }
  protected readonly t = t;
  /** The fields the condition being written asks about, by their names or their labels as a formula writes them: where its sentence most likely belongs. */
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
      this.toasts.show(`Saved the rule ${quote(r.name.trim())}`);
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
      this.toasts.show(`Removed the rule ${quote(r.name)}`, { undo: () => this.setup.saveRule(this.object().name, { name: r.name, criteria: r.criteria, message: r.message, field: r.field, is_active: r.is_active }) });
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
}
