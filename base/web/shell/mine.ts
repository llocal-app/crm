import { NgComponentOutlet } from '@angular/common';
import { Component, Type, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../api';
import { t, useLanguage } from '../i18n';
import { app } from '../manifest';
import { Face } from '../marks/marks-shell';
import { Pop } from '../marks/pop';
import { CallWith } from './dial';
import { Shell } from './shell';

/** My picture, and what it opens: my own pages, my language, signing out; or what the app has in their place. */
@Component({
  selector: 'app-mine',
  imports: [CallWith, Face, NgComponentOutlet, Pop, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @if (api.me(); as me) {
      <button type="button" class="tool you" #mb [attr.aria-label]="me.name" aria-haspopup="menu" (click)="mine.toggle(mb); load()">@if (app.rail?.face; as face) {<ng-container *ngComponentOutlet="face" />} @else {<app-face [name]="me.name" />}</button>
      <app-pop #mine role="menu" [align]="align()">
        @if (own(); as is) {<ng-container *ngComponentOutlet="is" />} @else if (!app.rail?.mine) {
          <div class="cmenu-head"><app-face [name]="me.name" size="lg" /><div><b>{{ me.name }}</b>@if (api.who.hasValue()) {<span class="meta">{{ api.who.value().email }}</span>}</div></div>
          <hr />
          @for (m of app.mine; track m.link) {<a role="menuitem" [routerLink]="m.link" [queryParams]="m.query">{{ m.label() }}</a>}
          @if (shell.phones()) {@defer (on idle) {<app-call-with [from]="mb" />}}
          @if (languages().length > 1) {
            <div class="cmenu-langs" role="group" [attr.aria-label]="t('shell.language', 'Language')">
              @for (l of languages(); track l) {<button type="button" role="menuitemradio" [attr.aria-checked]="l === lang()" [class.on]="l === lang()" [attr.lang]="l" (click)="speak(l); mine.close()">{{ native(l) }}</button>}
            </div>
            <hr />
          }
          <a role="menuitem" href="/_llocal/logout">{{ t('shell.sign_out', 'Sign out') }}</a>
        }
      </app-pop>
    }
  `,
})
export class Mine {
  readonly align = input<'right' | 'side'>('right');
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  protected readonly t = t;
  protected readonly app = app;
  protected readonly lang = this.api.lang;
  protected readonly languages = computed(() => this.api.cat()?.company.languages ?? []);
  protected readonly own = signal<Type<unknown> | undefined>(undefined);

  protected load() { app.rail?.mine?.().then(is => this.own.set(is)); }

  protected native(l: string) {
    const name = new Intl.DisplayNames([l], { type: 'language' }).of(l) ?? l;
    return name.charAt(0).toLocaleUpperCase(l) + name.slice(1);
  }

  protected async speak(l: string) {
    await this.api.setLanguage(l);
    await useLanguage(l);
  }
}
