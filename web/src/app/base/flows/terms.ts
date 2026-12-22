import { Component, computed, inject, linkedSignal } from '@angular/core';
import { t } from '../i18n';
import { Info, Late } from '../marks/marks';
import { FlowDraft } from './draft';
import { own } from './kinds';
import { FlowPlace } from './place';

type As = 'admin' | 'roles' | 'person';

@Component({
  selector: 'app-flow-terms',
  imports: [Info, Late],
  host: { class: 'fs' },
  template: `
    <ng-content />
    @let s = draft.spec()!;
    <div class="field"><label for="fw-abt">{{ t('flow.terms.about', 'What it is for') }}</label><textarea id="fw-abt" rows="2" [value]="s.about ?? ''" (input)="draft.edit({ about: $any($event.target).value || undefined })"></textarea>@for (e of draft.under(['about']); track e) {<app-late>{{ e }}</app-late>}</div>
    @if (kept && !place.here()) {
      <div class="field"><span class="field-label" id="fw-in">{{ kept.word() }}</span>
        <div class="fs-starts" role="group" aria-labelledby="fw-in">
          <button type="button" role="checkbox" class="chip" [class.on]="!s.within?.length" [attr.aria-checked]="!s.within?.length" (click)="draft.edit({ within: undefined, holds: undefined })">{{ kept.all() }}</button>
          @for (p of draft.picks().places ?? []; track p.id) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.within?.includes(p.id)" [attr.aria-checked]="!!s.within?.includes(p.id)" (click)="cover(p.id)">{{ p.name }}</button>}
        </div>@for (e of draft.under(['within']); track e) {<app-late>{{ e }}</app-late>}</div>
    }
    <div class="field"><span class="field-label" id="fw-act">{{ t('flow.terms.as', 'Acts as') }}<app-info [text]="t('flow.terms.as_about', 'It sees and changes only what they may, and its log says when it was refused.')" /></span>
      <div class="seg fs-seg" role="radiogroup" aria-labelledby="fw-act">@for (a of ways(); track a[0]) {<button type="button" role="radio" [class.on]="acts() === a[0]" [attr.aria-checked]="acts() === a[0]" (click)="act(a[0])">{{ a[1] }}</button>}</div>
      @if (kept && s.within?.length) {@if (acts() !== 'person') {<div class="fs-starts" role="group" [attr.aria-label]="kept.holds()">@for (r of draft.picks().held ?? []; track r.id) {<button type="button" role="checkbox" class="chip" [class.on]="holds(r.id)" [attr.aria-checked]="holds(r.id)" (click)="hold(r.id)">{{ r.name }}</button>}</div>}}
      @else if (acts() === 'roles') {<div class="fs-starts" role="group" [attr.aria-label]="t('flow.terms.roles', 'The roles it holds')">@for (r of roles(); track r.name) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.roles?.includes(r.name)" [attr.aria-checked]="!!s.roles?.includes(r.name)" (click)="toggle(r.name)">{{ r.title }}</button>}</div>}
      @for (e of draft.under(['as_person', 'roles']); track e) {<app-late>{{ e }}</app-late>}
    </div>
    <label class="fs-chk"><input type="checkbox" [checked]="!s.alone" (change)="draft.edit({ alone: !$any($event.target).checked || undefined })" />{{ t('flow.terms.others', 'What it changes may start other flows') }}<app-info [text]="t('flow.terms.others_about', 'One that would start itself again is stopped, and so is a chain of flows after five.')" /></label>
  `,
})
export class FlowTerms {
  protected readonly draft = inject(FlowDraft);
  protected readonly t = t;
  protected readonly place = inject(FlowPlace);
  protected readonly kept = own().kept;
  protected readonly ways = computed<[As, string][]>(() => [...(this.kept && this.draft.spec()?.within?.length ? [['admin', this.kept.as()]] : [['admin', t('flow.terms.admin', 'An Admin')], ['roles', t('flow.terms.its_roles', 'Its own roles')]]) as [As, string][], ['person', t('flow.terms.person', 'Whoever set it off')]]);
  protected cover(id: number) {
    const now = this.draft.spec()!.within ?? [], next = now.includes(id) ? now.filter(x => x !== id) : [...now, id];
    this.draft.edit({ within: next.length ? next : undefined, roles: undefined, holds: next.length ? this.draft.spec()!.holds : undefined });
  }
  /** What one kept to a place holds until something else is chosen: the first of what the app offers. */
  private readonly held = computed(() => this.draft.spec()?.holds ?? (this.draft.picks().held ?? []).slice(0, 1).map(r => r.id));
  protected holds(id: number) { return this.held().includes(id); }
  protected hold(id: number) { this.draft.edit({ holds: this.holds(id) ? this.held().filter(x => x !== id) : [...this.held(), id] }); }
  protected readonly acts = linkedSignal<As>(() => (this.draft.spec()?.as_person ? 'person' : this.draft.spec()?.roles?.length ? 'roles' : 'admin'));
  protected readonly roles = computed(() => (this.draft.picks().access?.roles ?? []).filter(r => r.name !== 'admin'));
  protected act(a: As) {
    this.draft.edit({ as_person: a === 'person' || undefined, roles: undefined });
    this.acts.set(a);
  }
  protected toggle(role: string) {
    const now = this.draft.spec()!.roles ?? [];
    this.draft.edit({ roles: now.includes(role) ? now.filter(x => x !== role) : [...now, role] });
  }
}
