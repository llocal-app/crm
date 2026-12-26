import { NgComponentOutlet } from '@angular/common';
import { Component, Type, computed, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../api';
import { t, useLanguage } from '../i18n';
import { choices } from '../look/choices';
import { Look } from '../look/look';
import { app } from '../manifest';
import { Face } from '../marks/marks';
import { CallWith } from './dial';
import { Shell } from './shell';

/** The person's own pages, their language, signing out; or what the app has in their place. */
@Component({
  selector: 'app-mine-menu',
  imports: [CallWith, Face, NgComponentOutlet, RouterLink],
  host: { style: 'display:contents' },
  template: `
    @if (own(); as is) {<ng-container *ngComponentOutlet="is" />} @else if (!app.rail?.mine) {
      @if (api.me(); as me) {<div class="cmenu-head"><app-face [name]="me.name" size="lg" /><div><b>{{ me.name }}</b>@if (api.who.hasValue()) {<span class="meta">{{ api.who.value().email }}</span>}</div></div>}
      <hr />
      @for (m of app.mine; track m.link) {<a role="menuitem" [routerLink]="m.link" [queryParams]="m.query">{{ m.label() }}</a>}
      @if (shell.phones()) {<app-call-with [from]="from()" />}
      @if (look.isOffered) {
        <div class="seg" role="group" [attr.aria-label]="t('look.title', 'Theme')">
          @for (l of choices; track l.as) {<button type="button" role="menuitemradio" [attr.aria-checked]="l.as === look.choice()" [class.on]="l.as === look.choice()" (click)="look.choose(l.as)">{{ l.label() }}</button>}
        </div>
        <hr />
      }
      @if (languages().length > 1) {
        <div class="cmenu-langs" role="group" [attr.aria-label]="t('shell.language', 'Language')">
          @for (l of languages(); track l) {<button type="button" role="menuitemradio" [attr.aria-checked]="l === lang()" [class.on]="l === lang()" [attr.lang]="l" (click)="speak(l)">{{ native(l) }}</button>}
        </div>
        <hr />
      }
      <a role="menuitem" href="/_llocal/logout">{{ t('shell.sign_out', 'Sign out') }}</a>
    }
  `,
})
export class MineMenu {
  readonly from = input.required<HTMLElement>();
  readonly chosen = output();
  protected readonly api = inject(Api);
  protected readonly shell = inject(Shell);
  protected readonly look = inject(Look);
  protected readonly choices = choices;
  protected readonly t = t;
  protected readonly app = app;
  protected readonly lang = this.api.lang;
  protected readonly languages = computed(() => this.api.cat()?.company.languages ?? []);
  protected readonly own = signal<Type<unknown> | undefined>(undefined);

  constructor() { app.rail?.mine?.().then(is => this.own.set(is)); }

  protected native(l: string) {
    const name = new Intl.DisplayNames([l], { type: 'language' }).of(l) ?? l;
    return name.charAt(0).toLocaleUpperCase(l) + name.slice(1);
  }

  protected async speak(l: string) {
    this.chosen.emit();
    await this.api.setLanguage(l);
    await useLanguage(l);
  }
}
