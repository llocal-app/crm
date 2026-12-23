import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject, signal, viewChild } from '@angular/core';
import { Api, refusal } from './base/api';
import { Typed } from './base/form/typed';
import { Face, Glyph, Info, Late, SkillMark } from './base/marks/marks';
import { Pop } from './base/marks/pop';
import { Skill, SkillType, Support } from './crm/support';
import { t } from './base/i18n';
import { Checked, Member, SetupApi } from './base/setup/api';
import { CrmSetup, Routing, RoutingRule } from './crm/setup/api';
import { Condition } from './base/flows/condition';
import { Words, condition } from './base/flows/words';
import { insertable } from './base/setup/rules';
import { Toasts } from './ui';

/**
 * Skills, under Service: what Zendesk calls skills-based routing and Salesforce Omni-Channel's
 * skills. The kinds of skill, each a card of its skills with the faces of who holds them; a
 * skill opens to be renamed, retired and given, by ticking who holds it. Under them the routing
 * rules: when a case needs which skills, each said as a sentence and opened to be changed, its
 * condition built as a flow's If is.
 */
@Component({
  selector: 'app-setup-skills',
  imports: [Condition, Face, Glyph, Info, Late, NgTemplateOutlet, Pop, SkillMark, Typed, Words],
  styles: `
    .sk-kinds{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:var(--space-4);margin-bottom:var(--space-6)}
    .sk-k{display:grid;align-content:start;gap:4px;padding:var(--space-3) var(--pad) var(--space-4)}
    .sk-k.off{opacity:.6}
    .sk-kh{display:flex;align-items:center;gap:8px;min-height:40px}
    input.sk-kn{flex:1;min-width:0;height:36px;padding:0 8px;margin-inline-start:-8px;border:0;border-radius:9px;outline:0;background:none;color:var(--ink);font:inherit;font-weight:var(--weight-heavy)}
    input.sk-kn:hover{background:var(--wash)}
    input.sk-kn:focus-visible{background:var(--surface);box-shadow:inset 0 0 0 1.5px var(--accent-ink)}
    .sk-list{display:grid;gap:2px}
    .sk-s{display:flex;align-items:center;gap:10px;width:100%;min-height:44px;padding:0 8px;margin-inline:-8px;border-radius:10px;text-align:start;cursor:pointer}
    .sk-s:hover,.sk-s:focus-visible{background:var(--wash);outline:0}
    .sk-s.off app-skill{opacity:.55;text-decoration:line-through}
    .sk-faces{display:flex;gap:2px;margin-inline-start:auto}
    .sk-s .meta{min-width:8ch;text-align:end}
    .sk-add{display:flex;align-items:center;gap:8px;margin-top:4px}
    .sk-add input{flex:1;min-width:0;height:36px}
    .sk-rh{display:flex;align-items:center;gap:var(--space-3);margin:0 0 var(--space-3)}
    .sk-rh h2{font-size:var(--b)}
    .sk-rh app-info{margin-inline-end:auto}
    .sk-rules{display:grid;gap:var(--space-3)}
    .sk-r{display:flex;align-items:center;gap:12px;padding:10px var(--pad)}
    .sk-r.off .sk-rs{opacity:.6}
    .sk-rs{flex:1;min-width:0;display:flex;flex-wrap:wrap;align-items:center;gap:6px 8px;min-height:44px;text-align:start;cursor:pointer;border-radius:10px}
    .sk-rs:hover b{text-decoration:underline}
    .sk-rs b{margin-inline-end:4px}
    .sk-need{display:inline-flex;align-items:center;gap:6px}
    .sk-need .meta{white-space:nowrap}
    .sk-ed{display:grid;gap:var(--space-3);padding:var(--space-4) var(--pad)}
    .sk-ed .field>input{max-width:420px}
    .sk-needs{display:grid;gap:8px}
    .sk-needs>li{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;min-height:44px}
    .sk-needs .seg{flex:none}
    input.sk-min{width:7ch;height:32px;min-height:0;text-align:center}
    .sk-needs select{max-width:420px}
    .sk-nk{display:inline-flex;align-items:center;gap:2px}
    .sk-pop>.meta{margin:4px 0 0}
    .sk-f{display:flex;flex-wrap:wrap;align-items:center;gap:8px}
    .sk-f .grow{flex:1}
    .sk-pop{width:320px;display:grid;gap:10px;padding:12px}
    .sk-pop .field>input{width:100%}
    .sk-who{display:grid;max-height:300px;overflow:auto;margin:0 -4px}
    .sk-who label{display:flex;align-items:center;gap:10px;min-height:44px;padding:0 4px;border-radius:9px;cursor:pointer}
    .sk-who label:hover{background:var(--wash)}
    .sk-who .meta{margin-inline-start:auto}
    .sk-pf{display:flex;align-items:center;gap:8px}
    .sk-pf .grow{flex:1}
    @media (max-width:639.98px){.sk-pop{width:100%}.sk-r{align-items:flex-start}.sk-add input,input.sk-min{height:44px}}
  `,
  template: `
    <header class="su-head"><h1>{{ t('skillset.title', 'Skills') }}</h1><app-info [text]="t('skillset.about', 'Skills-based routing: a case is given only to someone who holds every skill it needs, is not away and is under their most open cases at once. Rules give cases their skills; a flow’s Assign gives cases out in turn or to whoever has fewest open.')" />
      @if (r() && kinds().length) {<button type="button" class="btn" (click)="newKind()"><app-i m="add" [s]="16" />{{ t('skillset.new_kind', 'New kind of skill') }}</button>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('skillset.failed', 'Skills didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!r()) {
      <div class="sk-kinds" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (c of [0, 1]; track c) {<div class="card sk-k">@for (w of [40, 60, 52, 48]; track $index) {<span class="skel" [style.width.%]="w"></span>}</div>}</div>
    } @else if (!kinds().length) {
      <div class="state"><span class="lg"><app-i m="skill" [s]="24" /></span><h2>{{ t('skillset.none', 'No skills yet') }}</h2><p>{{ t('skillset.none_line', 'Make a kind, like Language, and its skills, like Spanish. Cases then go to someone who holds what they need.') }}</p>
        <button type="button" class="btn primary" (click)="newKind()"><app-i m="add" [s]="16" />{{ t('skillset.new_kind', 'New kind of skill') }}</button></div>
    } @else {
      <section class="sk-kinds" [attr.aria-label]="t('skillset.kinds', 'Kinds of skill')">
        @for (k of kinds(); track k.id) {
          <article class="card sk-k" [class.off]="!k.is_active" [attr.aria-label]="k.name">
            <div class="sk-kh">
              <input class="sk-kn" [value]="k.name" [attr.aria-label]="t('skillset.kind_name', 'Name of the kind {name}', { name: k.name })" (keydown.enter)="$any($event.target).blur()" (change)="renameKind(k, $any($event.target).value)" />
              @if (k.is_active) {<button type="button" class="btn quiet sm" (click)="saveKind(k, false)">{{ t('skillset.retire', 'Retire') }}</button>}
              @else {<span class="chip sm">{{ t('skillset.retired', 'Retired') }}</span><button type="button" class="btn quiet sm" (click)="saveKind(k, true)">{{ t('common.bring_back', 'Bring back') }}</button>}
            </div>
            <ul class="sk-list">
              @for (s of k.skills; track s.id) {
                <li><button type="button" class="sk-s" [class.off]="!s.is_active" #sb aria-haspopup="dialog" [attr.aria-label]="t('skillset.open_skill', '{skill}: {n, plural, =0 {nobody holds it} one {# person holds it} other {# people hold it}}', { skill: s.name, n: holders(s).length })" (click)="openSkill(s, sb)">
                  <app-skill>{{ s.name }}</app-skill>
                  <span class="sk-faces" aria-hidden="true">@for (p of holders(s).slice(0, 4); track p) {<app-face [name]="name(p)" size="sm" />}</span>
                  <span class="meta">{{ t('skillset.held_by', '{n, plural, =0 {Nobody} one {# person} other {# people}}', { n: holders(s).length }) }}</span>
                </button></li>
              }
            </ul>
            @if (k.is_active) {
              <form class="sk-add" (submit)="$event.preventDefault(); addSkill(k, nm)"><input #nm [placeholder]="t('skillset.add_skill', 'Add a skill')" [attr.aria-label]="t('skillset.add_skill_to', 'Add a skill to {kind}', { kind: k.name })" /><button type="submit" class="btn quiet sm"><app-i m="add" [s]="14" [b]="true" />{{ t('skillset.add', 'Add') }}</button></form>
            }
          </article>
        }
      </section>

      <section [attr.aria-label]="t('skillset.rules', 'Routing rules')">
        <div class="sk-rh"><h2>{{ t('skillset.rules', 'Routing rules') }}</h2><app-info [text]="t('skillset.rules_about', 'A rule is read when a case is made, and again when a field it reads changes: while it holds, the case needs its skills; once it no longer does, it takes back the skills it gave. A skill wanted for some minutes is dropped then, while nobody has the case.')" />
          <button type="button" class="btn sm" [class.primary]="!editing() && !open()" (click)="newRule()"><app-i m="add" [s]="16" />{{ t('same.new_rule', 'New rule') }}</button></div>
        <div class="sk-rules">
          @if (editing()?.id === undefined && editing(); as e) {<ng-container *ngTemplateOutlet="editor; context: { $implicit: e }" />}
          @for (x of r()!.rules; track x.id) {
            @if (editing()?.id === x.id) {<ng-container *ngTemplateOutlet="editor; context: { $implicit: editing() }" />}
            @else {
              <div class="card sk-r" [class.off]="!x.is_active">
                <button type="button" class="sk-rs" [attr.aria-label]="t('skillset.change_rule', 'Change {rule}', { rule: x.name })" (click)="edit(x)">
                  <b>{{ x.name }}</b><app-words [words]="words(x.criteria)" />
                  <span class="meta">{{ t('skillset.needs', 'needs') }}</span>
                  @for (n of x.skills; track n.skill) {<span class="sk-need"><app-skill>{{ skillName(n.skill) }}</app-skill>@if (n.minutes) {<span class="meta">{{ t('skillset.for_minutes', 'for {n, plural, one {# minute} other {# minutes}}', { n: n.minutes }) }}</span>}</span>}
                </button>
                <input type="checkbox" role="switch" class="swi" [checked]="x.is_active" [attr.aria-label]="t('skillset.rule_on', '{rule} is on', { rule: x.name })" (change)="switchRule(x, $any($event.target).checked)" />
              </div>
            }
          } @empty {
            @if (!editing()) {<p class="meta">{{ t('skillset.no_rules', 'No rules yet: a case gets its skills by hand, or from a flow.') }}</p>}
          }
        </div>
      </section>
    }

    <ng-template #editor let-e>
      <form class="card sk-ed" [attr.aria-label]="e.id ? t('skillset.change_rule', 'Change {rule}', { rule: e.name }) : t('same.new_rule', 'New rule')" (submit)="$event.preventDefault(); saveRule()">
        <div class="field"><label for="sk-rn">{{ t('skillset.rule_name', 'Name') }}</label><input id="sk-rn" [value]="e.name" [placeholder]="t('skillset.rule_eg', 'Spanish speakers')" [class.invalid]="!!said()['name']" (input)="patch({ name: $any($event.target).value })" />@if (said()['name']; as m) {<app-late>{{ m }}</app-late>}</div>
        @if (kase(); as o) {<div class="field"><span class="field-label">{{ t('skillset.rule_when', 'When a case') }}</span><app-condition inputId="sk-rc" [rows]="1" [object]="o" [label]="t('skillset.rule_when', 'When a case')" [value]="e.criteria" (valueChange)="patch({ criteria: $event }); check($event)" [fields]="fields()" [error]="checked()?.error ?? said()['criteria']" [pos]="checked()?.pos" /></div>}
        <div class="field"><span class="field-label">{{ t('skillset.it_needs', 'It needs') }}</span>
          <ul class="sk-needs">
            @for (n of e.skills; track n.skill; let i = $index) {
              <li>
                <span class="sk-nk"><app-skill>{{ skillName(n.skill) }}</app-skill><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('skillset.drop', 'Take {skill} off', { skill: skillName(n.skill) })" (click)="dropNeed(i)"><app-i m="close" [s]="14" [b]="true" /></button></span>
                <div class="seg" role="radiogroup" [attr.aria-label]="t('skillset.how_needed', 'How {skill} is needed', { skill: skillName(n.skill) })">
                  <button type="button" role="radio" [class.on]="!n.minutes" [attr.aria-checked]="!n.minutes" (click)="need(i, 0)">{{ t('skillset.required', 'Required') }}</button>
                  <button type="button" role="radio" [class.on]="!!n.minutes" [attr.aria-checked]="!!n.minutes" (click)="need(i, n.minutes || 30)">{{ t('skillset.optional', 'For a while') }}</button>
                </div>
                @if (n.minutes) {<label class="meta sk-mins"><input type="number" class="sk-min" min="1" max="10080" [typed]="n.minutes" [attr.aria-label]="t('skillset.minutes', 'Minutes')" (input)="need(i, +$any($event.target).value || 1)" /> {{ t('skillset.minutes_then', 'minutes, then dropped while nobody has the case') }}</label>}
              </li>
            }
            <li><select [attr.aria-label]="t('skillset.add_need', 'Add a skill it needs')" (change)="addNeed(+$any($event.target).value); $any($event.target).value = ''"><option value="">{{ t('skillset.add_need', 'Add a skill it needs') }}</option>
              @for (k of kinds(); track k.id) {@if (k.is_active) {<optgroup [label]="k.name">@for (s of k.skills; track s.id) {@if (s.is_active && !hasNeed(s.id)) {<option [value]="s.id">{{ s.name }}</option>}}</optgroup>}}
            </select></li>
          </ul>
          @if (said()['skills']; as m) {<app-late>{{ m }}</app-late>}
        </div>
        <div class="sk-f">
          @if (e.id) {<button type="button" class="btn quiet sm" (click)="removeRule(e)"><app-i m="delete" [s]="16" />{{ t('skillset.remove', 'Remove') }}</button>}
          <span class="grow"></span>
          <button type="button" class="btn quiet" (click)="editing.set(undefined)">{{ t('common.cancel', 'Cancel') }}</button>
          <button type="submit" class="btn primary" [disabled]="busy()">{{ t('common.save', 'Save') }}</button>
        </div>
      </form>
    </ng-template>

    <!-- A skill opened: its name, who holds it as ticks, retired or in use. -->
    <app-pop #skillPop look="pop sk-pop" [label]="t('skillset.skill', 'Skill')">
      @if (open(); as o) {
        <div class="field"><label for="sk-sn">{{ t('skillset.skill_name', 'Name') }}</label><input id="sk-sn" [value]="o.name" (input)="open.set({ ...o, name: $any($event.target).value })" /></div>
        <p class="meta">{{ t('skillset.who_holds', 'Who holds it') }}</p>
        <div class="sk-who">
          @for (p of people(); track p.id) {
            <label><input type="checkbox" [checked]="o.people.includes(p.id)" (change)="tick(p.id, $any($event.target).checked)" /><app-face [name]="p.name" size="sm" aria-hidden="true" />{{ p.name }}@if (away(p.id)) {<span class="meta"><app-i m="away" [s]="14" />{{ t('skillset.away', 'Away') }}</span>}</label>
          }
        </div>
        <div class="sk-pf">
          <button type="button" class="btn quiet sm" (click)="saveSkill(!o.is_active)">{{ o.is_active ? t('skillset.retire', 'Retire') : t('common.bring_back', 'Bring back') }}</button>
          <span class="grow"></span>
          <button type="button" class="btn primary sm" [disabled]="busy()" (click)="saveSkill(o.is_active)">{{ t('common.save', 'Save') }}</button>
        </div>
      }
    </app-pop>
  `,
})
export class SetupSkills {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly own = inject(CrmSetup);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  private readonly skillPop = viewChild.required<Pop>('skillPop');
  protected readonly t = t;
  protected readonly r = signal<Routing | undefined>(undefined);
  protected readonly team = signal<Member[]>([]);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  /** The rule open to be changed, or a new one (no id). */
  protected readonly editing = signal<RoutingRule | undefined>(undefined);
  protected readonly checked = signal<Checked | undefined>(undefined);
  protected readonly said = signal<Record<string, string>>({});
  /** The skill open, as it is being changed. */
  protected readonly open = signal<{ id: number; name: string; is_active: boolean; people: number[] } | undefined>(undefined);

  protected readonly kinds = computed<SkillType[]>(() => this.r()?.skills ?? []);
  protected readonly people = computed(() => this.team().filter(p => !p.gone_at));
  protected readonly kase = computed(() => this.api.object('case'));
  protected readonly fields = computed(() => (this.kase() ? insertable(this.kase()!) : []));

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const [r, access] = await Promise.all([this.own.routing(), this.setup.access()]);
      this.r.set(r);
      this.team.set(access.people);
      this.desk.skills(true);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected name(id: number) { return this.team().find(p => p.id === id)?.name ?? ''; }
  protected holders(s: Skill) { return s.people ?? []; }
  protected away(id: number) { return !!this.r()?.people.find(p => p.id === id)?.is_away; }
  protected skillName(id: number) { return this.kinds().flatMap(k => k.skills).find(s => s.id === id)?.name ?? ''; }
  protected words(criteria: string) { return condition(this.api, 'case', criteria); }

  /** Each act is saved as it is made, and the page read again; a refusal says why where it was made. */
  private async act(what: () => Promise<unknown>, done?: string) {
    this.busy.set(true);
    try {
      await what();
      if (done) this.toasts.show(done);
      this.r.set(await this.own.routing());
      this.desk.skills(true);
      return true;
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      return false;
    } finally {
      this.busy.set(false);
    }
  }

  // ---- Kinds and their skills.
  protected async newKind() {
    const n = this.kinds().length + 1;
    await this.act(() => this.own.saveSkillType({ name: n === 1 ? t('skillset.first_kind', 'Language') : t('skillset.nth_kind', 'Kind {n}', { n }) }));
    setTimeout(() => [...document.querySelectorAll<HTMLInputElement>('input.sk-kn')].at(-1)?.select());
  }
  protected renameKind(k: SkillType, name: string) { if (name.trim() && name !== k.name) this.act(() => this.own.saveSkillType({ id: k.id, name: name.trim() })); }
  protected saveKind(k: SkillType, on: boolean) { this.act(() => this.own.saveSkillType({ id: k.id, name: k.name, is_active: on })); }
  protected async addSkill(k: SkillType, input: HTMLInputElement) {
    const name = input.value.trim();
    if (!name) return input.focus();
    if (await this.act(() => this.own.saveSkill({ skill_type_id: k.id, name }))) input.value = '';
    input.focus();
  }
  protected openSkill(s: Skill, from: HTMLElement) {
    this.open.set({ id: s.id, name: s.name, is_active: s.is_active, people: [...(s.people ?? [])] });
    this.skillPop().toggle(from);
  }
  protected tick(person: number, on: boolean) {
    const o = this.open()!;
    this.open.set({ ...o, people: on ? [...o.people, person] : o.people.filter(p => p !== person) });
  }
  protected async saveSkill(on: boolean) {
    const o = this.open()!;
    if (await this.act(() => this.own.saveSkill({ id: o.id, name: o.name, is_active: on, people: o.people }), on === o.is_active ? undefined : on ? t('skillset.brought_back', '{skill} is in use again', { skill: o.name }) : t('skillset.retired_one', '{skill} is retired: given no more, kept where it stands', { skill: o.name }))) this.skillPop().close(false);
  }

  // ---- Routing rules.
  protected newRule() {
    this.said.set({}); this.checked.set(undefined);
    this.editing.set({ name: '', criteria: '', skills: [], is_active: true });
    setTimeout(() => document.getElementById('sk-rn')?.focus());
  }
  protected edit(x: RoutingRule) {
    this.said.set({}); this.checked.set(undefined);
    this.editing.set({ ...x, skills: x.skills.map(n => ({ ...n })) });
  }
  protected patch(p: Partial<RoutingRule>) { this.editing.update(e => ({ ...e!, ...p })); }
  protected hasNeed(id: number) { return !!this.editing()?.skills.some(n => n.skill === id); }
  protected addNeed(id: number) { if (id) this.patch({ skills: [...this.editing()!.skills, { skill: id }] }); }
  protected dropNeed(i: number) { this.patch({ skills: this.editing()!.skills.filter((_, at) => at !== i) }); }
  protected need(i: number, minutes: number) { this.patch({ skills: this.editing()!.skills.map((n, at) => (at === i ? { skill: n.skill, ...(minutes ? { minutes } : {}) } : n)) }); }
  /** The condition, read by the server as it is typed. */
  protected check(text: string) {
    setTimeout(async () => {
      if (this.editing()?.criteria !== text) return;
      const c = text.trim() ? await this.setup.check('case', text, 'checkbox').catch(e => ({ error: refusal(e).lines[0].text })) : undefined;
      if (this.editing()?.criteria === text) this.checked.set(c);
    }, 250);
  }
  protected async saveRule() {
    const e = this.editing()!;
    this.busy.set(true);
    try {
      await this.own.saveRoutingRule(e);
      this.editing.set(undefined);
      this.r.set(await this.own.routing());
    } catch (err) {
      const r = refusal(err);
      this.said.set(Object.fromEntries(r.lines.map(l => [l.field.split('.')[0], l.text])));
      if (!r.lines.some(l => l.field)) this.toasts.show(r.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
  protected switchRule(x: RoutingRule, on: boolean) { this.act(() => this.own.saveRoutingRule({ ...x, is_active: on })); }
  protected async removeRule(x: RoutingRule) {
    if (await this.act(() => this.own.removeRoutingRule(x.id!), t('skillset.rule_removed', '{rule} is removed. The skills it gave stay on their cases.', { rule: x.name }))) this.editing.set(undefined);
  }
}

