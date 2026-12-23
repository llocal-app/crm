import { Component, ViewEncapsulation, computed, inject, input, output } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { Face } from '../marks/marks';
import { UserMap } from '../setup/api';

/** What becomes of whoever isn't here: found by their email the day they join, where the other system gives one. */
export const joins = (all: UserMap[]) => all.every(u => u.email)
  ? t('brief.away.info', 'What they wrote and had keeps their name, and is theirs the day they join.')
  : t('people.joins', 'What they wrote and had keeps their name. Once they join, it is theirs by their email, or as soon as you say here who they are.');

/** People of another system, each with who they are here, for whoever moves the company to say. */
@Component({
  selector: 'app-move-people',
  styleUrl: './brief.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face],
  template: `
    <ul class="mb-rows">
      @for (u of sorted(); track u.source) {
        <li><span class="mb-who"><app-face [name]="u.name || u.email || u.source" size="sm" /><span class="mv-src"><b>{{ u.name || u.email || u.source }}</b>
          @if (u.like) {<span class="meta">{{ t('people.like', 'Somebody of that name is here') }}</span>} @else if (u.has_left) {<span class="meta">{{ t('people.left', 'No longer there') }}</span>} @else if (u.name && u.email) {<span class="meta">{{ u.email }}</span>}</span></span>
          @if (!fixed()) {
            <select [attr.aria-label]="t('move.people.who', 'Who has {name}’s records', { name: u.name || u.source })" [disabled]="busy()" (change)="given.emit({ who: u, to: +$any($event.target).value })">
              <option value="0" [selected]="!u.to">{{ t('brief.keep', 'Keep the name') }}</option>
              @for (p of here(); track p.id) {<option [value]="p.id" [selected]="u.to === p.id">{{ p.said }}</option>}
            </select>
          }</li>
      }
    </ul>`,
})
export class MovePeople {
  readonly of = input.required<UserMap[]>();
  readonly busy = input(false);
  readonly fixed = input(false);
  readonly given = output<{ who: UserMap; to: number }>();
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly sorted = computed(() => [...this.of()].sort((a, b) => +!!b.like - +!!a.like || +!!a.has_left - +!!b.has_left));
  // Two of one name are told apart by their emails.
  protected readonly here = computed(() => {
    const all = (this.api.users.hasValue() ? this.api.users.value().records : []).map(u => ({ id: u['id'] as number, name: u['name'] as string, email: u['email'] as string }));
    return all.map(p => ({ id: p.id, said: all.some(o => o !== p && o.name === p.name) ? `${p.name} (${p.email})` : p.name }));
  });
}
