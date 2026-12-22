import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, computed, effect, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Catalog, refusal } from '../api';
import { Face, Glyph, Hidden, Info, Steps, Tile, accessVerbs, mayDo } from '../marks/marks';
import { Pop } from '../marks/pop';
import { SeePage } from './see-as';
import { AccessSettings, Member, ObjectAccess, Others, Rights, SetupApi, stepsSaid } from './api';
import { Toasts } from '../../ui';
import { t } from '../i18n';

type Level = 0 | 1 | 2 | 3 | 4;
type Scope = 'all' | 'team' | 'own' | '';
const words = ['Nothing', 'See', 'See and create', 'See, create and change', 'Everything, delete too'];
const people = '/_llocal/app?tab=people';

/** What a role may do with an object's records, step by step: see, create, change, delete. What the picture draws and "See it as" says. */
export const can = (r: Rights | undefined) => [!!r?.read, !!r?.read && r.create, !!r?.read && r.edit, !!r?.read && r.delete];

/** The rung of the ladder a role stands on, for the menu that sets one. */
export function level(r: Rights | undefined): Level {
  if (!r?.read) return 0;
  if (r.delete) return 4;
  if (r.edit) return 3;
  return r.create ? 2 : 1;
}

/**
 * Access, as a picture: a row an object, a column a role, every cell the same four steps,
 * with whose records the role reaches beside them (its own, its teams', or with no mark
 * every one) and under them the fields kept from it. Admin's column is full and fixed. Over
 * each role are the faces of who holds it, which lead to llocal, where people, roles and
 * teams are given; only the rights are the CRM's. "See it as" reads the CRM as the server
 * gives it to one role, framed as the preview it is.
 */
@Component({
  selector: 'app-setup-access',
  imports: [Face, Glyph, Hidden, Info, NgTemplateOutlet, Pop, RouterLink, SeePage, Steps, Tile],
  template: `
    <header class="su-head">
      <h1>Access</h1><crm-info text="Each cell is what a role may do with an object’s records, a step for each: see, create, change, delete. Beside the steps is whose records: one person, their own; two, their teams’; no mark, every record." />
      <span class="grow"></span>
      @if (a() && !a()!.alone) {
        <div class="seeas-c hide-phone"><span class="meta" id="seeas">See it as</span>
          <div class="seg" role="group" aria-labelledby="seeas">@for (r of roles(); track r.name) {<button type="button" [class.on]="asRole() === r.name" [attr.aria-pressed]="asRole() === r.name" (click)="seeAs(asRole() === r.name ? '' : r.name)">{{ r.title }}</button>}</div>
        </div>
      }
      <a class="btn" routerLink="/setup/people"><crm-i m="people" [s]="18" />{{ t('access.people', 'People') }}</a>
    </header>
    @if (a() && !a()!.alone) {<p class="meta acc-how">{{ t('access.how', 'Each cell is what a role may do with an object’s records. Press one to change it for everyone who holds the role; press a person to see what they may do.') }}</p>}
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>Access didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!a()) {
      <div class="sheet acc-bone" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3, 4, 5]; track r) {<div><span class="skel sq24"></span><span class="skel" style="width:96px"></span>@for (c of [0, 1, 2, 3, 4]; track c) {<span class="skel steps-bone" [class.hide-phone]="c > 0"></span>}</div>}</div>
    } @else if (a()!.alone) {
      <div class="state"><span class="lg"><crm-i m="access" [s]="24" /></span><h2>One person uses this CRM</h2><p>Roles and teams appear here once others join at llocal.</p><a class="btn" [href]="people" target="_blank">People at llocal<crm-i m="out" [s]="14" [b]="true" /></a></div>
    } @else {
      <section class="sheet acc hide-phone" [class.seeing]="!!asRole()" aria-label="What each role may do">
        <table class="acc-t">
          <thead><tr>
            <th class="acc-key">
              <span class="key" role="img" aria-label="The four steps: see, create, change, delete">@for (v of verbs; track v; let i = $index) {<span><crm-steps [can]="only(i)" [label]="v" />{{ v }}</span>}</span>
              <span class="key"><span><crm-i m="person" [s]="14" />their own</span><span><crm-i m="people" [s]="14" />their teams’</span></span>
            </th>
            <th class="c-admin" scope="col"><b>Admin</b><span class="meta their">everything, always</span><span class="who-l">@for (p of holders('admin'); track p.id) {<a [routerLink]="['/setup', 'people', p.id]" [title]="p.name"><crm-face [name]="p.name" size="sm" />{{ p.name }}</a>}</span></th>
            @for (r of roles(); track r.name) {
              <th scope="col" [class.as-on]="asRole() === r.name"><b>{{ r.title }}</b>
                @if (r.name === 'manager') {<span class="meta their">of their teams</span>}
                <span class="who-l" [attr.aria-label]="t('access.holders', 'Who holds {role}', { role: r.title })">
                  @for (p of holders(r.name); track p.id) {<a [routerLink]="['/setup', 'people', p.id]" [title]="p.name"><crm-face [name]="p.name" size="sm" />{{ p.name }}@if (r.name === 'manager') {@for (tm of p.teams; track tm) {<span class="who-tm" [title]="t('access.manages', 'Manages {team}', { team: team(tm) })"><crm-face [name]="team(tm)" size="sm" [team]="true" />{{ team(tm) }}</span>}}</a>} @empty {<span class="meta">Nobody yet</span>}
                </span>
              </th>
            }
          </tr></thead>
          <tbody>
            @for (row of rows(); track row.name) {
              @if (row.up; as up) {
                <tr class="acc-follow">
                  <th scope="row"><span class="who"><crm-tile [object]="row.name" size="sm" /><b>{{ row.label }}</b><span class="meta">{{ t('access.follows', 'as their {parent, lower}', { parent: row.parent }) }}</span></span></th>
                  <td class="c-admin"><span class="lvb"><span class="lv-m"><crm-steps [n]="4" label="Admin: everything, always" /></span><span class="lv-w">{{ said(all) }}</span></span></td>
                  @for (r of roles(); track r.name) {
                    <td [class.as-on]="asRole() === r.name"><span class="lvb" [title]="followWhy(row, up)" [attr.aria-label]="r.title + ', ' + row.label + ': ' + mayDo(follows(up, r.name)) + '. ' + followWhy(row, up)">
                      <span class="lv-m"><crm-steps [can]="follows(up, r.name)" /></span><span class="lv-w">{{ said(follows(up, r.name)) }}</span>
                      <ng-container *ngTemplateOutlet="whose; context: { $implicit: scope(up, r.name) }" />
                    </span></td>
                  }
                </tr>
              } @else {
              @let o = row.o!;
              <tr>
                <th scope="row"><span class="who"><crm-tile [object]="o.object" size="sm" /><b>{{ o.label }}</b>@if (o.default_access === 'parent') {<span class="meta">as their {{ parentLabel(o) }}</span>}</span></th>
                <td class="c-admin"><span class="lvb"><span class="lv-m"><crm-steps [n]="4" label="Admin: everything, always" /></span><span class="lv-w">{{ said(all) }}</span></span></td>
                @for (r of roles(); track r.name) {
                  <td [class.as-on]="asRole() === r.name" [class.editing]="editing() === o.object + ':' + r.name"><button type="button" class="lvb" #b [attr.aria-label]="r.title + ', ' + o.label + ': ' + say(o, r.name)" [title]="say(o, r.name)" (click)="pick(o, r.name, b)">
                    <span class="lv-m"><crm-steps [can]="can(o.rights[r.name])" /></span><span class="lv-w">{{ said(can(o.rights[r.name])) }}</span>
                    <ng-container *ngTemplateOutlet="whose; context: { $implicit: mark(o, r.name) }" />
                    @if (splits(o, r.name)) {<span class="lv-oth">{{ othersCell(o, r.name) }}</span>}
                    @for (k of kept(o, r.name); track k.field) {@if (k.access === 'hidden') {<crm-hidden>{{ k.label }}</crm-hidden>} @else {<span class="ro">{{ k.label }} read-only</span>}}
                  </button></td>
                }
              </tr>
              }
            }
          </tbody>
        </table>
      </section>

      <div class="only-phone">
        <div class="rolebar" role="tablist" aria-label="Role">@for (r of a()!.roles; track r.name) {<button type="button" role="tab" class="chip" [class.on]="role() === r.name" [attr.aria-selected]="role() === r.name" (click)="role.set(r.name); seeAs('')">{{ r.title }}</button>}</div>
        <p class="acc-who"><span class="who-l">@for (p of holders(role()); track p.id) {<a [routerLink]="['/setup', 'people', p.id]"><crm-face [name]="p.name" size="sm" />{{ p.name }}</a>} @empty {<span class="meta">Nobody holds it</span>}</span>
          @if (role() === 'admin') {<span class="meta">Everything, always</span>} @else if (role() === 'manager') {<span class="meta">Of their teams</span>}
          <span class="grow"></span><crm-info text="The steps: see, create, change, delete. One person: their own records; two: their teams’; no mark: every record." /></p>
        <p class="key acc-pkey" role="img" aria-label="The four steps: see, create, change, delete">@for (v of verbs; track v; let i = $index) {<span><crm-steps [can]="only(i)" [label]="v" />{{ v }}</span>}<span><crm-i m="person" [s]="14" />their own</span><span><crm-i m="people" [s]="14" />their teams’</span></p>
        <ul class="sheet acc-p">
          @for (row of rows(); track row.name) {
            @if (row.up; as up) {
              <li class="acc-follow"><crm-tile [object]="row.name" size="sm" /><span class="acc-pn"><b>{{ row.label }}</b><span class="meta">{{ t('access.follows', 'as their {parent, lower}', { parent: row.parent }) }}</span></span>
                @let fc = role() === 'admin' ? all : follows(up, role());
                <span class="lvb" [title]="role() === 'admin' ? '' : followWhy(row, up)"><span class="lv-m"><crm-steps [can]="fc" /></span><span class="lv-w">{{ said(fc) }}</span>@if (role() !== 'admin') {<ng-container *ngTemplateOutlet="whose; context: { $implicit: scope(up, role()) }" />}</span>
              </li>
            } @else {
            @let o = row.o!;
            <li><crm-tile [object]="o.object" size="sm" /><span class="acc-pn"><b>{{ o.label }}</b>@for (k of kept(o, role()); track k.field) {@if (k.access === 'hidden') {<crm-hidden>{{ k.label }}</crm-hidden>} @else {<span class="ro">{{ k.label }} read-only</span>}}</span>
              @if (role() === 'admin') {
                <span class="lvb"><span class="lv-m"><crm-steps [n]="4" label="Admin: everything, always" /></span><span class="lv-w">{{ said(all) }}</span></span>
              } @else {
                <button type="button" class="lvb" #pb [class.editing]="editing() === o.object + ':' + role()" [attr.aria-label]="o.label + ': ' + say(o, role())" [title]="say(o, role())" (click)="pick(o, role(), pb)"><span class="lv-m"><crm-steps [can]="can(o.rights[role()])" /></span><span class="lv-w">{{ said(can(o.rights[role()])) }}</span><ng-container *ngTemplateOutlet="whose; context: { $implicit: mark(o, role()) }" />@if (splits(o, role())) {<span class="lv-oth">{{ othersCell(o, role()) }}</span>}</button>
              }
            </li>
            }
          }
        </ul>
        @if (role() !== 'admin') {<button type="button" class="btn seeas-b" [class.on]="asRole() === role()" [attr.aria-pressed]="asRole() === role()" (click)="seeAs(asRole() === role() ? '' : role())">{{ t('access.see_it_as', 'See it as {role}', { role: title(role()) }) }}</button>}
      </div>

      <ng-template #whose let-s>@switch (s) {@case ('own') {<span class="lv-who"><crm-i m="person" [s]="14" />{{ t('access.cell_own', 'their own') }}</span>} @case ('team') {<span class="lv-who"><crm-i m="people" [s]="14" />{{ t('access.cell_team', 'their teams’') }}</span>}}</ng-template>
      <crm-pop #levels role="menu" [label]="'How far'" (closed)="editing.set('')">
        @if (picking; as p) {
          <h2 class="acc-pop-h">{{ title(p.role) }} · {{ p.o.label }}</h2>
          <p class="acc-both">{{ both(p.o, p.role) }}</p>
          @for (n of [4, 3, 2, 1, 0]; track n) {
            <button type="button" role="menuitem" [class.on]="level(p.o.rights[p.role]) === n" (click)="set(n)"><crm-steps [n]="$any(n)" />{{ words[n] }}</button>
          }
          @if (p.o.rights[p.role]?.read && p.o.default_access !== 'parent') {
            <hr /><p class="cmenu-h">Whose {{ p.o.label.toLowerCase() }}</p>
            @if (p.o.default_access === 'private') {
              <button type="button" role="menuitem" [class.on]="!p.o.rights[p.role].view_all" (click)="sees(false)"><crm-i [m]="p.role === 'manager' ? 'people' : 'person'" [s]="18" />{{ p.role === 'manager' ? 'Their teams’' : 'Their own' }}</button>
              <button type="button" role="menuitem" [class.on]="p.o.rights[p.role].view_all && !p.o.rights[p.role].modify_all" (click)="sees(true)"><crm-i m="records" [s]="18" />{{ level(p.o.rights[p.role]) >= 3 ? t('access.see_all_change_own', 'See everyone’s, change only their own') : t('access.everyones', 'Everyone’s') }}</button>
              @if (level(p.o.rights[p.role]) === 4) {<button type="button" role="menuitem" [class.on]="p.o.rights[p.role].modify_all" (click)="sees(true, true)"><crm-i m="records" [s]="18" />{{ t('access.change_all', 'Everyone’s, to change and delete too') }}</button>}
              <button type="button" role="menuitem" (click)="flip(p.o)"><crm-i m="everyone" [s]="18" />Open them to every role</button>
            } @else {
              <button type="button" role="menuitem" class="on"><crm-i m="records" [s]="18" />Everyone’s, as every role</button>
              <button type="button" role="menuitem" (click)="flip(p.o)"><crm-i m="person" [s]="18" />Keep them to their owners</button>
            }
          }
          @if (kept(p.o, p.role).length) {
            <hr /><p class="cmenu-h">Kept from {{ title(p.role) }}</p>
            @for (k of kept(p.o, p.role); track k.field) {<a role="menuitem" [routerLink]="['/setup', 'objects', p.o.object]" [queryParams]="{ field: k.field }"><crm-i [m]="k.access === 'hidden' ? 'hidden' : 'edit'" [s]="18" />{{ k.label }}<span class="meta">{{ k.access === 'hidden' ? 'hidden' : 'read-only' }}</span></a>}
          }
        }
      </crm-pop>

      @if (asRole() && seen(); as c) {<app-see-page [role]="asRole()" [title]="title(asRole())" [seen]="c" (left)="seeAs('')" />}

      <section class="sheet teams3" aria-label="Teams that can own records">
        <p class="teams-h"><span>Teams that can own</span><crm-info text="A lead, a case or a task can wait with a team until someone takes it: each team that holds cases is a queue. Teams are made at llocal." /><span class="grow"></span><span>Leads</span><span>Cases</span><span>{{ t('access.tasks', 'Tasks') }}</span></p>
        <ul>
          @for (tm of a()!.teams; track tm.id) {
            <li><crm-face [name]="tm.name" size="sm" [team]="true" /><b>{{ tm.name }}</b><span class="avs">@for (m of tm.members; track m) {<a [routerLink]="['/setup', 'people', m]" [title]="person(m)" [attr.aria-label]="person(m)"><crm-face [name]="person(m)" size="sm" /></a>}</span><span class="grow"></span>
              @for (o of ['lead', 'case', 'task']; track o) {<input type="checkbox" role="switch" class="swi" [checked]="tm.objects.includes(o)" [attr.aria-label]="tm.name + ' can own ' + o + 's'" (change)="own(tm.id, o, $any($event.target).checked)" />}
            </li>
          } @empty {
            <li class="meta">No teams yet. They are made at llocal.</li>
          }
        </ul>
      </section>
    }
  `,
})
export class SetupAccess {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly levels = viewChild<Pop>('levels');
  private readonly preview = viewChild(SeePage, { read: ElementRef });
  private readonly toasts = inject(Toasts);
  protected readonly words = words;
  protected readonly verbs = accessVerbs;
  protected readonly people = people;
  protected readonly t = t;
  protected readonly level = level;
  protected readonly said = stepsSaid;
  protected readonly all = [true, true, true, true];
  protected readonly can = can;
  protected readonly mayDo = mayDo;
  protected only(i: number) { return accessVerbs.map((_, k) => k === i); }
  protected readonly a = signal<AccessSettings | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly role = signal('sales');
  protected readonly asRole = signal('');
  protected readonly seen = signal<Catalog | undefined>(undefined);
  protected picking?: { o: ObjectAccess; role: string };
  /** The cell whose menu is open, as "object:role". */
  protected readonly editing = signal('');

  protected readonly roles = computed(() => (this.a()?.roles ?? []).filter(r => r.name !== 'admin'));
  /**
   * Every object a role can reach, a row each: those with rights of their own, each followed by
   * the objects that belong to it (a deal's products, quotes and contact roles), which have
   * none and are read and changed as the record they belong to is.
   */
  protected readonly rows = computed(() => {
    const a = this.a();
    if (!a) return [];
    const details = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'detail');
    return a.objects.flatMap(o => [{ name: o.object, label: o.label, o, up: undefined as ObjectAccess | undefined, parent: '' },
      ...details.filter(d => this.root(d.name) === o.object).map(d => ({ name: d.name, label: d.plural_label, o: undefined, up: o, parent: this.api.object(this.api.field(d.name, d.parent_field ?? '')?.lookup ?? '')?.label ?? '' }))]);
  });

  constructor() {
    if (this.api.browser) this.load();
    // What See it as opens is brought into view, at either width: it stands under the picture.
    effect(() => this.preview()?.nativeElement.scrollIntoView({ block: 'start' }));
  }

  protected async load() {
    this.failed.set('');
    try {
      this.a.set(await this.setup.access());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  /** Who holds a role, each under the first of theirs: an Admin who also holds Sales is an Admin. */
  protected holders(role: string): Member[] {
    const a = this.a()!;
    return a.people.filter(p => !p.gone_at && a.roles.find(r => p.roles.includes(r.name))?.name === role);
  }
  protected team(id: number) { return this.a()?.teams.find(t => t.id === id)?.name ?? ''; }
  protected person(id: number) { return this.a()?.people.find(p => p.id === id)?.name ?? ''; }
  protected title(role: string) { return this.a()?.roles.find(r => r.name === role)?.title ?? role; }
  protected label(object: string, field: string) { return this.api.field(object, field)?.label ?? field; }
  /** The record an object that belongs to another finally belongs to: a quote's line, its quote's deal. */
  private root(name: string): string {
    const o = this.api.object(name);
    return o?.kind === 'detail' ? this.root(this.api.field(name, o.parent_field ?? '')?.lookup ?? '') : name;
  }
  /** What a role may do with what belongs to a record: see it where it sees the record, and make, change and remove it where it changes the record. */
  protected follows(up: ObjectAccess, role: string) {
    const r = up.rights[role], see = !!r?.read, change = see && !!r?.edit;
    return [see, change, change, change];
  }
  protected followWhy(row: { label: string; parent: string }, up: ObjectAccess) {
    return t('access.follows_why', '{what} follow their {parent, lower}: change {parents} to change them', { what: row.label, parent: row.parent, parents: up.label });
  }
  private parent(o: ObjectAccess) { return this.a()!.objects.find(x => x.object === this.api.field(o.object, o.parent_field ?? '')?.lookup); }
  protected parentLabel(o: ObjectAccess) { return this.api.object(this.parent(o)?.object ?? '')?.label.toLowerCase() ?? 'parent'; }

  /** Whose records a role reaches: every one, those of its teams (a Manager), or its own. A record that follows another is reached as that one is. */
  protected scope(o: ObjectAccess, role: string): Scope {
    const r = o.rights[role];
    if (!r?.read) return '';
    if (r.view_all || o.default_access === 'read' || o.default_access === 'edit') return 'all';
    const up = o.default_access === 'parent' ? this.parent(o) : undefined;
    return up ? this.scope(up, role) || 'own' : role === 'manager' ? 'team' : 'own';
  }
  /** The fields of an object kept from a role: hidden, or shown without a pencil; and hidden with a field they are worked out from, as the engine keeps them. */
  protected kept(o: ObjectAccess, role: string) {
    return [...Object.entries(o.fields).filter(([, roles]) => roles[role]).map(([field, roles]) => ({ field, label: this.label(o.object, field), access: roles[role] })),
      ...Object.entries(o.hidden_with ?? {}).filter(([, roles]) => roles[role]).map(([field, roles]) => ({ field, label: `${this.label(o.object, field)} (with ${roles[role].label})`, access: 'hidden' }))];
  }
  /** What a role may do with records not its own (for a Manager, outside their teams), as the steps: never create. */
  private others(o: ObjectAccess, role: string) { const x: Others | undefined = o.others?.[role]; return [!!x?.read, false, !!x?.edit, !!x?.delete]; }
  /** Whether a role does less with others' records than with its own: then the cell says both. */
  protected splits(o: ObjectAccess, role: string) {
    const own = can(o.rights[role]), x = this.others(o, role);
    return own[0] && [0, 2, 3].some(i => own[i] !== x[i]);
  }
  /** The mark beside a cell's steps: whose records the steps are about. */
  protected mark(o: ObjectAccess, role: string): Scope { return this.splits(o, role) ? (role === 'manager' ? 'team' : 'own') : this.scope(o, role); }
  protected othersCell(o: ObjectAccess, role: string) {
    const may = stepsSaid(this.others(o, role));
    return role === 'manager' ? t('access.cell_outside', 'outside their teams: {may}', { may }) : t('access.cell_others', 'others’: {may}', { may });
  }
  /** Both halves in words: what the role may do with its own records, and with a colleague's. */
  protected both(o: ObjectAccess, role: string) {
    const own = stepsSaid(can(o.rights[role])), others = stepsSaid(this.others(o, role));
    if (!o.rights[role]?.read) return t('access.both_none', 'Nothing: they don’t see these records at all.');
    if (!this.splits(o, role) && this.scope(o, role) === 'all') return t('access.both_all', 'Every record, theirs or a colleague’s: {own}.', { own });
    return role === 'manager'
      ? t('access.both_team', 'Their teams’ records: {own}. Records outside their teams: {others}.', { own, others })
      : t('access.both', 'Their own records: {own}. A colleague’s: {others}.', { own, others });
  }
  protected say(o: ObjectAccess, role: string) {
    return [this.both(o, role), ...this.kept(o, role).map(k => `${k.label} ${k.access === 'hidden' ? 'hidden' : 'read-only'}`)].join(' ');
  }

  protected pick(o: ObjectAccess, role: string, opener: HTMLElement) {
    this.picking = { o, role };
    this.editing.set(`${o.object}:${role}`);
    this.levels()!.toggle(opener);
  }

  private async change(o: ObjectAccess, role: string, to: Rights) {
    const before = this.a();
    this.a.update(a => ({ ...a!, objects: a!.objects.map(x => (x === o ? { ...x, rights: { ...x.rights, [role]: to } } : x)) }));
    try {
      await this.setup.setObjectAccess(o.object, { rights: { [role]: to } });
      // What the role may do with a colleague's records is the engine's answer: read it again.
      this.a.set(await this.setup.access());
    } catch (e) {
      this.a.set(before);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  /** A step up or down the ladder keeps whose records the role reaches, as far as the rung allows. */
  protected set(n: number) {
    const { o, role } = this.picking!, was = o.rights[role], all = n >= 1 && !!was?.view_all;
    this.change(o, role, { read: n >= 1, create: n >= 2, edit: n >= 3, delete: n >= 4, view_all: all, modify_all: n >= 4 && all && !!was?.modify_all });
  }
  /** Whose records: their own, everyone's to see, or everyone's to change and delete as well. */
  protected sees(all: boolean, change = false) {
    const { o, role } = this.picking!;
    this.change(o, role, { ...o.rights[role], view_all: all, modify_all: change });
  }

  protected async flip(o: ObjectAccess) {
    const next = o.default_access === 'private' ? 'read' : 'private';
    try {
      await this.setup.setObjectAccess(o.object, { default_access: next });
      this.a.set(await this.setup.access());
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected async own(team: number, object: string, on: boolean) {
    const t = this.a()!.teams.find(x => x.id === team)!, objects = on ? [...t.objects, object] : t.objects.filter(x => x !== object);
    try {
      await this.setup.setTeamObjects(team, objects);
      this.a.update(a => ({ ...a!, teams: a!.teams.map(x => (x.id === team ? { ...x, objects } : x)) }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** The catalog as the server gives it to someone holding only this role; with no role, the preview is left. */
  protected async seeAs(role: string) {
    this.asRole.set(role);
    this.seen.set(undefined);
    if (role) this.seen.set(await this.setup.catalogAs(role));
  }
}
