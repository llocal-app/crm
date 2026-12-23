import { Component, ViewEncapsulation, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { Api, Share as Shared, Standing, refusal } from '../api';
import { Lookup } from '../form/input';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Toasts } from '../../ui';
import { SharingApi } from './api';
import { Shares } from './shares';

@Component({
  selector: 'app-shared',
  imports: [Face, Glyph],
  host: { class: 'shd', role: 'img', '[title]': 'said()', '[attr.aria-label]': 'said()' },
  template: `@if (ready() || all()) {<app-i m="everyone" [s]="16" />} @else if (!of().length) {<app-i m="internal" [s]="16" />} @else if (faces().length === of().length) {@for (f of faces(); track f) {<app-face [name]="f" size="sm" />}} @else {<app-i m="people" [s]="16" />}`,
})
export class SharedMark {
  readonly of = input.required<Shared[]>();
  readonly ready = input(false);
  private readonly api = inject(Api);
  protected readonly all = computed(() => this.of().some(s => s.with === 'everyone'));
  protected readonly faces = computed(() => (this.of().length < 3 ? this.of().filter(s => s.with === 'user').map(s => this.api.people().get(Number(s.whom)) ?? '') : []));
  protected readonly said = computed(() => (this.ready() || this.all() ? t('share.is_everyone', 'Shared with everyone') : this.of().length ? t('share.is_some', '{n, plural, one {Shared with # person or team} other {Shared with # people or teams}}', { n: this.of().length }) : t('share.is_yours', 'Only its owner sees it')));
}

@Component({
  selector: 'app-star',
  imports: [Glyph],
  template: `<button type="button" class="btn quiet icon star" [class.on]="on()" [attr.aria-pressed]="on()" [attr.aria-label]="t('share.star', 'Star {name}', { name: name() })" [title]="on() ? t('share.unstar', 'Take the star off') : t('share.star_it', 'Star it')" (click)="press($event)"><app-i [m]="on() ? 'starred' : 'star'" [s]="18" /></button>`,
})
export class Star {
  readonly kind = input.required<string>();
  readonly id = input.required<number>();
  readonly name = input('');
  readonly starred = input(false);
  readonly changed = output<boolean>();
  protected readonly t = t;
  private readonly sharing = inject(SharingApi);
  private readonly pressed = signal<{ id: number; on: boolean } | undefined>(undefined);
  protected readonly on = computed(() => { const p = this.pressed(); return p?.id === this.id() ? p.on : this.starred(); });
  protected async press(e: Event) {
    e.preventDefault();
    e.stopPropagation();
    const on = !this.on();
    this.pressed.set({ id: this.id(), on });
    await this.sharing.star(this.kind(), this.id(), on);
    this.changed.emit(on);
  }
}

@Component({
  selector: 'app-share',
  styleUrl: './share.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Lookup, Pop, SharedMark, Shares],
  template: `
    @let s = standing();
    <button type="button" class="btn icon sh-btn" #b aria-haspopup="dialog" [attr.aria-label]="t('share.share', 'Share')" [title]="t('share.share', 'Share')" (click)="open(b)"><app-shared [of]="s.shared" [ready]="ready()" /></button>
    <app-pop #pop look="pop sh-pop" role="dialog" [label]="t('share.share', 'Share')">
      @if (pop.open()) {
        <h2 class="sheet-t">{{ t('share.with', 'Shared with') }}</h2>
        <app-shares [kind]="kind()" [of]="held().of ?? ''" [shares]="held().shared" (sharesChange)="keep({ shared: $event })" />
        @if (held().may_give) {
          <div class="sh-owner"><span class="meta">{{ t('list.owner', 'Owner') }}</span>
            @if (giving()) {<app-lookup object="user" [autofocus]="true" (picked)="$event && keep({ owner_id: $event.id })" />}
            @else {<button type="button" class="chip" (click)="giving.set(true)"><app-face [name]="held()['owner_id.name']" size="sm" />{{ held()['owner_id.name'] ?? t('marks.nobody', 'Nobody yet') }}<app-i m="opens" [s]="12" [b]="true" /></button>}
          </div>
        }
      }
    </app-pop>
  `,
})
export class ShareButton {
  readonly kind = input.required<string>();
  readonly id = input.required<number>();
  readonly standing = input.required<Standing>();
  readonly ready = input(false);
  readonly changed = output<Standing | undefined>();
  protected readonly t = t;
  protected readonly giving = signal(false);
  private readonly sharing = inject(SharingApi);
  private readonly toasts = inject(Toasts);
  private readonly read = signal<Standing | undefined>(undefined);
  protected readonly held = computed(() => this.read() ?? this.standing());
  private readonly pop = viewChild.required(Pop);

  protected async open(at: HTMLElement) {
    this.giving.set(false);
    this.read.set(undefined);
    this.pop().toggle(at);
    this.read.set(await this.sharing.read(this.kind(), this.id()));
  }
  protected async keep(to: { shared?: Shared[]; owner_id?: number }) {
    const was = this.held();
    if (to.shared) this.read.set({ ...was, shared: to.shared });
    try {
      const now = await this.sharing.keep(this.kind(), this.id(), to);
      this.giving.set(false);
      if (now.out_of_sight) return this.changed.emit(undefined);
      this.read.set(now);
      this.changed.emit(now);
    } catch (e) {
      this.read.set(was);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
