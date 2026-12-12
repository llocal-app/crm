import { Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { first, fold, list, when } from './crm/format';
import { Face, Glyph, Hidden, Info, SkillMark, Steps, Tile, mayDo } from './crm/marks';
import { Pop } from './crm/pop';
import { t } from './i18n';
import { AccessSettings, Member, ObjectAccess, Others, Rights, Routing, SetupApi, stepsSaid } from './setup-api';
import { Toasts } from './ui';
import { can, level } from './setup-access';

/** Where people, their roles and their teams are changed: llocal, on the app's own host. */
export const llocalPeople = '/_llocal/app?tab=people';

/** What one person may do with one object: what any of their roles may, the role that gives the most, and whose records. */
export interface Reach { o: ObjectAccess; rights: Rights; others: Others; from: string; whose: 'all' | 'team' | 'own' | ''; kept: { field: string; access: string }[] }

/** A person's reach over every object, as the engine works it out: what any of their roles may. */
export function reach(a: AccessSettings, p: Member): Reach[] {
  const roles = p.roles.length ? p.roles : [a.roles.find(r => r.default)?.name ?? 'viewer'];
  const admin = p.is_owner || roles.includes('admin');
  return a.objects.map(o => {
    if (admin) return { o, rights: { read: true, create: true, edit: true, delete: true, view_all: true, modify_all: true }, others: { read: true, edit: true, delete: true }, from: 'admin', whose: 'all', kept: [] };
    const held = roles.map(r => ({ role: r, rights: o.rights[r] })).filter(x => x.rights);
    const rights = held.reduce<Rights>((all, x) => ({ read: all.read || x.rights.read, create: all.create || x.rights.create, edit: all.edit || x.rights.edit, delete: all.delete || x.rights.delete, view_all: all.view_all || x.rights.view_all, modify_all: all.modify_all || x.rights.modify_all }),
      { read: false, create: false, edit: false, delete: false, view_all: false, modify_all: false });
    const from = [...held].sort((x, y) => level(y.rights) - level(x.rights))[0]?.role ?? roles[0];
    const others = roles.reduce<Others>((all, r) => ({ read: all.read || !!o.others?.[r]?.read, edit: all.edit || !!o.others?.[r]?.edit, delete: all.delete || !!o.others?.[r]?.delete }), { read: false, edit: false, delete: false });
    const less = rights.read && (!others.read || rights.edit !== others.edit || rights.delete !== others.delete);
    const whose = !rights.read ? '' : !less ? 'all' : roles.includes('manager') ? 'team' : 'own';
    // A field is kept from them only where it is kept from every role of theirs.
    const kept = Object.entries(o.fields).filter(([, by]) => roles.every(r => by[r])).map(([field, by]) => ({ field, access: roles.some(r => by[r] === 'read_only') ? 'read_only' : 'hidden' }));
    return { o, rights, others, from, whose, kept };
  });
}

/**
 * Setup's People: everyone who may open the CRM, with their roles, their teams and whether
 * they have visited, each opening what they may do. People, roles and teams come from llocal
 * (or, run by oneself, from the people file the CRM starts with) and are changed there; the
 * page says so where it is looked at.
 */
@Component({
  selector: 'app-setup-people',
  imports: [Face, Glyph, RouterLink],
  template: `
    <header class="su-head"><h1>{{ t('people.title', 'People') }}</h1>
      @if (a()?.people_at === 'llocal') {<a class="btn outbtn" [href]="llocalPeople" target="_blank"><crm-i m="people" [s]="18" />{{ t('people.change_at_llocal', 'Add or change at llocal') }}<crm-i m="out" [s]="14" [b]="true" /></a>}
    </header>
    <p class="meta pe-from">{{ t('people.from', 'People, their roles and their teams come from llocal, or from the people file when the CRM runs by itself. They are added and changed there; what each role may do is set here, under Access.') }}</p>
    <p class="meta pe-sign" id="sign-in"><crm-i m="internal" [s]="14" /><span>{{ t('people.sign_in', 'Signing in is not the CRM’s: passwords, sessions, single sign-on, IP limits, login history and logging in as someone are kept at llocal. Run by itself, the CRM has one person and one password, set where it runs.') }}</span><a [href]="llocalApp" target="_blank">{{ t('people.sign_in_at', 'Sign-in at llocal') }}<crm-i m="out" [s]="12" [b]="true" /></a></p>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('people.failed', 'People didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!a()) {
      <div class="sheet pe" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2, 3, 4]; track r) {<div class="skel-r"><span class="skel sq24"></span><span class="skel" [style.width.%]="20 + r * 8"></span></div>}</div>
    } @else {
      <div class="pe-find"><crm-i m="search" [s]="16" /><input type="search" [attr.aria-label]="t('people.find', 'Find a person')" [placeholder]="t('people.find', 'Find a person')" [value]="q()" (input)="q.set($any($event.target).value)" /></div>
      <ul class="sheet pe" [attr.aria-label]="t('people.title', 'People')">
        @for (p of shown(); track p.id) {
          <li [class.gone]="!!p.gone_at">
            <a [routerLink]="['/setup', 'people', p.id]">
              <crm-face [name]="p.name" size="lg" />
              <span class="pe-n"><b>{{ p.name }}</b><span class="meta">{{ p.email }}</span></span>
              <span class="pe-r">@for (r of titles(p); track r) {<span class="chip sm">{{ r }}</span>}</span>
              <span class="pe-t meta">@for (tm of teams(p); track tm) {<span><crm-face [name]="tm" size="sm" [team]="true" />{{ tm }}</span>}</span>
              <span class="pe-s meta">{{ seen(p) }}</span>
              <crm-i m="go" [s]="16" [b]="true" />
            </a>
          </li>
        } @empty {
          <li class="pe-none meta">{{ t('people.none_found', 'Nobody by that name') }}</li>
        }
      </ul>
    }
  `,
})
export class SetupPeople {
  private readonly setup = inject(SetupApi);
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly llocalPeople = llocalPeople;
  protected readonly llocalApp = '/_llocal/app';
  protected readonly a = signal<AccessSettings | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly q = signal('');
  protected readonly shown = computed(() => {
    const q = fold(this.q().trim());
    return (this.a()?.people ?? []).filter(p => !q || fold(p.name).split(/\s+/).some(w => w.startsWith(q)) || fold(p.name).startsWith(q) || fold(p.email).startsWith(q));
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      this.a.set(await this.setup.access());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected titles(p: Member) { return titles(this.a()!, p); }
  protected teams(p: Member) { return p.teams.map(id => this.a()!.teams.find(x => x.id === id)?.name ?? '').filter(Boolean); }
  protected seen(p: Member) { return seenWords(p); }
}

function titles(a: AccessSettings, p: Member) {
  const held = p.is_owner && !p.roles.includes('admin') ? ['admin', ...p.roles] : p.roles.length ? p.roles : [a.roles.find(r => r.default)?.name ?? ''];
  return held.map(r => a.roles.find(x => x.name === r)?.title ?? r).filter(Boolean);
}

function seenWords(p: Member) {
  if (p.gone_at) return t('people.gone', 'No longer here');
  return p.seen_at ? t('people.seen', 'Last here {when}', { when: when(p.seen_at) }) : t('people.not_seen', 'Not here yet');
}

/**
 * One person: who they are, their roles and teams, whether they have visited, and what they may
 * do with every object, with the role that gives each. More for one person than their role
 * gives is a second role at llocal; what a role may do is changed under Access.
 */
@Component({
  selector: 'app-setup-person',
  imports: [Face, Glyph, Hidden, Info, Pop, RouterLink, SkillMark, Steps, Tile],
  template: `
    <header class="su-head"><a class="btn quiet icon" routerLink="/setup/people" [attr.aria-label]="t('people.back', 'Back to People')"><crm-i m="back" [s]="18" /></a>
      @if (p(); as p) {<crm-face [name]="p.name" size="lg" /><div class="pe-who"><h1>{{ p.name }}</h1><span class="meta">{{ p.email }}</span></div>} @else {<h1>{{ t('people.title', 'People') }}</h1>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('people.failed', 'People didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!a()) {
      <div class="card" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<span class="skel" [style.width.%]="30 + r * 15"></span>}</div>
    } @else if (!p()) {
      <div class="state"><span class="lg"><crm-i m="person" [s]="24" /></span><h2>{{ t('people.not_here', 'That person isn’t here') }}</h2><a class="btn primary" routerLink="/setup/people">{{ t('people.all', 'Everyone') }}</a></div>
    } @else {
      @let pe = p()!;
      <section class="card pe-card" [attr.aria-label]="t('people.about', 'About {name}', { name: pe.name })">
        <dl class="pe-facts">
          <dt>{{ t('people.roles', 'Roles') }}</dt><dd>@for (r of titles(); track r) {<span class="chip sm">{{ r }}</span>}</dd>
          <dt>{{ t('people.teams', 'Teams') }}</dt><dd>@for (tm of teams(); track tm) {<span class="pe-tm"><crm-face [name]="tm" size="sm" [team]="true" />{{ tm }}</span>} @empty {<span class="meta">{{ t('people.no_teams', 'None') }}</span>}</dd>
          <dt>{{ t('people.visited', 'Visited') }}</dt><dd>{{ seen() }}</dd>
        </dl>
        <p class="meta pe-how">{{ more() }}</p>
        <div class="pe-acts">@if (a()!.people_at === 'llocal') {<a class="btn sm" [href]="llocalPeople" target="_blank">{{ t('people.open_llocal_people', 'Open People at llocal') }}<crm-i m="out" [s]="14" [b]="true" /></a>}<a class="btn sm" routerLink="/setup/access">{{ t('people.change_role_rights', 'Change what a role may do') }}</a></div>
      </section>
      <!-- What routing weighs when it gives out cases: the skills they hold, and how many open cases at once. -->
      @if (weighed(); as l) {
        <section class="card pe-card pe-route" [attr.aria-label]="t('people.routing', 'Cases given to {name}', { name: first(pe.name) })">
          <dl class="pe-facts">
            <dt>{{ t('people.skills', 'Skills') }}</dt>
            <dd>
              @for (k of held(); track k) {<crm-skill>{{ k }}</crm-skill>}
              @if (kinds().length) {<button type="button" class="btn quiet sm" #sb aria-haspopup="menu" (click)="skillPop.toggle(sb)"><crm-i m="edit" [s]="14" />{{ held().length ? t('people.skills_change', 'Change') : t('people.skills_add', 'Give skills') }}</button>}
              @else {<a class="btn quiet sm" routerLink="/setup/skills">{{ t('people.skills_make', 'Make skills') }}</a>}
            </dd>
            <dt><label for="pe-most">{{ t('people.most_open', 'Most open cases at once') }}</label></dt>
            <dd class="pe-most"><input id="pe-most" type="number" min="1" max="999" [placeholder]="t('people.no_limit', 'No limit')" [value]="l.most_open ?? ''" (change)="setMost($any($event.target).value)" />
              <span class="meta">{{ t('people.open_now', '{n, plural, one {# open now} other {# open now}}', { n: l.open }) }}</span>
              <crm-info [text]="t('people.most_open_about', 'Past this many open cases, Pending and On hold among them, routing passes them over until one is solved. Blank is no limit.')" />
              @if (l.is_away) {<span class="meta"><crm-i m="away" [s]="14" />{{ t('people.away', 'Away: passed over until they are back') }}</span>}
            </dd>
          </dl>
        </section>
        <crm-pop #skillPop role="menu" look="cmenu pe-skp" [label]="t('people.skills', 'Skills')">
          @for (k of kinds(); track k.id) {
            <p class="pe-skt">{{ k.name }}</p>
            @for (x of k.skills; track x.id) {
              @if (x.is_active || l.skills.includes(x.id)) {<button type="button" role="menuitemcheckbox" [attr.aria-checked]="l.skills.includes(x.id)" (click)="toggle(x.id)"><crm-i m="skill" [s]="16" /><span class="grow">{{ x.name }}</span>@if (l.skills.includes(x.id)) {<crm-i m="done" [s]="16" [b]="true" />}</button>}
            }
          }
        </crm-pop>
      }
      <section class="sheet pe-may" [attr.aria-label]="t('people.may', 'What {name} may do', { name: first(pe.name) })">
        <p class="pe-may-h"><b>{{ t('people.may', 'What {name} may do', { name: first(pe.name) }) }}</b><span class="meta">{{ t('people.steps_say', 'The steps: see, create, change, delete. A person: their own records. Two: their teams’. None: every record.') }}</span></p>
        <ul>
          @for (x of reach(); track x.o.object) {
            <li [class.none]="!x.rights.read">
              <crm-tile [object]="x.o.object" size="sm" />
              <span class="pe-o"><b>{{ x.o.label }}</b>
                @for (k of x.kept; track k.field) {@if (k.access === 'hidden') {<crm-hidden>{{ label(x.o.object, k.field) }}</crm-hidden>} @else {<span class="ro">{{ t('people.read_only', '{field} read-only', { field: label(x.o.object, k.field) }) }}</span>}}
              </span>
              <span class="pe-l"><crm-steps [can]="can(x.rights)" />@switch (x.whose) {@case ('own') {<crm-i m="person" [s]="14" />} @case ('team') {<crm-i m="people" [s]="14" />}}</span>
              <span class="pe-w">{{ said(x) }}</span>
            </li>
          }
        </ul>
      </section>
    }
  `,
})
export class SetupPerson {
  readonly id = input.required<string>();
  private readonly setup = inject(SetupApi);
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly first = first;
  protected readonly can = can;
  protected readonly llocalPeople = llocalPeople;
  protected readonly a = signal<AccessSettings | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly p = computed(() => this.a()?.people.find(x => String(x.id) === this.id()));
  private readonly toasts = inject(Toasts);
  /** What routing weighs of them: their skills, most open cases at once, how many are open and whether they are away. */
  protected readonly routing = signal<Routing | undefined>(undefined);
  protected readonly weighed = computed(() => this.routing()?.people.find(x => String(x.id) === this.id()));
  protected readonly kinds = computed(() => (this.routing()?.skills ?? []).filter(k => k.skills.length));
  protected readonly held = computed(() => this.kinds().flatMap(k => k.skills).filter(x => this.weighed()?.skills.includes(x.id)).map(x => x.name));
  protected readonly reach = computed(() => reach(this.a()!, this.p()!));
  protected readonly titles = computed(() => titles(this.a()!, this.p()!));
  protected readonly teams = computed(() => this.p()!.teams.map(id => this.a()!.teams.find(x => x.id === id)?.name ?? '').filter(Boolean));
  protected readonly seen = computed(() => seenWords(this.p()!));
  /** How this person comes to have more, said where the Admin is looking. */
  protected readonly more = computed(() => {
    const p = this.p()!, name = first(p.name);
    if (p.is_owner || p.roles.includes('admin')) return t('people.more_admin', '{name} is an Admin: everything, always.', { name });
    if (this.a()!.people_at === 'llocal') return t('people.more', 'There are no permission sets here: to let {name} do more than {roles} allows, give {name} a second role on llocal’s People page for this CRM. Roles add up: a person may do whatever any of their roles may. To change what a role may do for everyone who holds it, use Access.', { name, roles: list(this.titles()) });
    return t('people.more_here', 'There are no permission sets here: to let {name} do more than {roles} allows, give {name} a second role where this CRM gets its people. Run with llocal-dev, that is its people file: add the role to {name}’s roles there and start it again. Roles add up: a person may do whatever any of their roles may. To change what a role may do for everyone who holds it, use Access.', { name, roles: list(this.titles()) });
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const [a, routing] = await Promise.all([this.setup.access(), this.api.cat()?.alone ? undefined : this.setup.routing()]);
      this.a.set(a);
      this.routing.set(routing);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  /** Saved as it is changed: their skills, and the most open cases they are given at once. */
  private async route(skills: number[], most: number | null) {
    try {
      await this.setup.setPersonRouting(+this.id(), { skills, most_open: most });
      this.routing.set(await this.setup.routing());
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected toggle(skill: number) {
    const l = this.weighed()!;
    this.route(l.skills.includes(skill) ? l.skills.filter(x => x !== skill) : [...l.skills, skill], l.most_open);
  }
  protected setMost(typed: string) { this.route(this.weighed()!.skills, typed.trim() ? +typed : null); }

  protected label(object: string, field: string) { return this.api.field(object, field)?.label ?? field; }
  protected title(role: string) { return this.a()!.roles.find(r => r.name === role)?.title ?? role; }
  /** The object's line in words: what they may do, whose records, and the role that gives it. */
  protected said(x: Reach) {
    if (!x.rights.read) return t('people.nothing', 'Nothing');
    const whose = { all: t('people.whose_all', 'every record'), team: t('people.whose_team', 'their teams’ records'), own: t('people.whose_own', 'their own records'), '': '' }[x.whose];
    const own = can(x.rights), others = [x.others.read, false, x.others.edit, x.others.delete];
    if (x.whose === 'team')
      return t('people.from_role_team', 'their teams’: {own}; outside their teams: {others} · from {role}', { own: stepsSaid(own), others: stepsSaid(others), role: this.title(x.from) });
    if (x.whose !== 'all')
      return t('people.from_role_both', 'their own: {own}; a colleague’s: {others} · from {role}', { own: stepsSaid(own), others: stepsSaid(others), role: this.title(x.from) });
    return t('people.from_role', '{may}, {whose} · from {role}', { may: mayDo(can(x.rights)), whose, role: this.title(x.from) });
  }
}
