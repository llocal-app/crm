import { Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, refusal } from '../../base/api';
import { first } from '../../base/format';
import { t } from '../../base/i18n';
import { Glyph, Info, SkillMark } from '../../base/marks/marks';
import { Pop } from '../../base/marks/pop';
import type { Member } from '../../base/setup/api';
import { CrmSetup, Routing } from './api';

@Component({
  selector: 'app-person-cases',
  imports: [Glyph, Info, Pop, RouterLink, SkillMark],
  host: { style: 'display:contents' },
  template: `
    @if (weighed(); as l) {
      <section class="card pe-card pe-route" [attr.aria-label]="t('people.routing', 'Cases given to {name}', { name: first(person().name) })">
        <dl class="pe-facts">
          <dt>{{ t('people.skills', 'Skills') }}</dt>
          <dd>
            @for (k of held(); track k) {<app-skill>{{ k }}</app-skill>}
            @if (kinds().length) {<button type="button" class="btn quiet sm" #sb aria-haspopup="menu" (click)="skillPop.toggle(sb)"><app-i m="edit" [s]="14" />{{ held().length ? t('people.skills_change', 'Change') : t('people.skills_add', 'Give skills') }}</button>}
            @else {<a class="btn quiet sm" routerLink="/setup/skills">{{ t('people.skills_make', 'Make skills') }}</a>}
          </dd>
          <dt><label for="pe-most">{{ t('people.most_open', 'Most open cases at once') }}</label></dt>
          <dd class="pe-most"><input id="pe-most" type="number" min="1" max="999" [placeholder]="t('people.no_limit', 'No limit')" [value]="l.most_open ?? ''" (change)="setMost($any($event.target).value)" />
            <span class="meta">{{ t('people.open_now', '{n, plural, one {# open now} other {# open now}}', { n: l.open }) }}</span>
            <app-info [text]="t('people.most_open_about', 'Past this many open cases, Pending and On hold among them, routing passes them over until one is solved. Blank is no limit.')" />
            @if (l.is_away) {<span class="meta"><app-i m="away" [s]="14" />{{ t('people.away', 'Away: passed over until they are back') }}</span>}
          </dd>
        </dl>
      </section>
      <app-pop #skillPop role="menu" look="cmenu pe-skp" [label]="t('people.skills', 'Skills')">
        @for (k of kinds(); track k.id) {
          <p class="pe-skt">{{ k.name }}</p>
          @for (x of k.skills; track x.id) {
            @if (x.is_active || l.skills.includes(x.id)) {<button type="button" role="menuitemcheckbox" [attr.aria-checked]="l.skills.includes(x.id)" (click)="toggle(x.id)"><app-i m="skill" [s]="16" /><span class="grow">{{ x.name }}</span>@if (l.skills.includes(x.id)) {<app-i m="done" [s]="16" [b]="true" />}</button>}
          }
        }
      </app-pop>
    }
  `,
})
export class PersonCases {
  readonly person = input.required<Member>();
  private readonly setup = inject(CrmSetup);
  private readonly api = inject(Api);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly first = first;
  private readonly routing = signal<Routing | undefined>(undefined);
  protected readonly weighed = computed(() => this.routing()?.people.find(x => x.id === this.person().id));
  protected readonly kinds = computed(() => (this.routing()?.skills ?? []).filter(k => k.skills.length));
  protected readonly held = computed(() => this.kinds().flatMap(k => k.skills).filter(x => this.weighed()?.skills.includes(x.id)).map(x => x.name));

  constructor() {
    if (!this.api.cat()?.alone) this.load();
  }

  private async load() { this.routing.set(await this.setup.routing()); }
  private async route(skills: number[], most: number | null) {
    try {
      await this.setup.setPersonRouting(this.person().id, { skills, most_open: most });
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected toggle(skill: number) {
    const l = this.weighed()!;
    this.route(l.skills.includes(skill) ? l.skills.filter(x => x !== skill) : [...l.skills, skill], l.most_open);
  }
  protected setMost(typed: string) { this.route(this.weighed()!.skills, typed.trim() ? +typed : null); }
}
