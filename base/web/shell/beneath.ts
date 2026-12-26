import { NgComponentOutlet } from '@angular/common';
import { Component, Injector, Type, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Rec } from '../api';
import { RecordForm } from '../form/form';
import { t } from '../i18n';
import { Leaving } from '../leaving';
import { Installs } from '../installed/installs';
import { app } from '../manifest';
import { ToastOutlet } from '../../ui/toasts';
import { Dialers } from './dial';
import { toasted } from './frame';
import { Leave } from './leave';
import { Shell } from './shell';

/** What any page may call up over itself: a call, a word of what was done, the form for something new. */
@Component({
  selector: 'app-beneath',
  imports: [Dialers, Installs, Leave, NgComponentOutlet, RecordForm, ToastOutlet],
  host: { style: 'display:contents', '(document:click)': 'press($event)' },
  template: `
    @if (shell.phones()) {@defer (on idle; when pressed()) {<app-dialers [pressed]="pressed()" />}}
    @defer (on idle) {<ui-toasts />}
    @if (leaving.asking(); as answer) {@defer (on immediate) {<app-leave [answer]="answer" />}}
    @if (api.cat()?.installs) {@defer (on idle) {<app-installs />}}
    <ng-container [ngComponentOutlet]="beside() ?? null" />
    @if (shell.adding(); as a) {
      @defer (on immediate) {
        <app-record-form [object]="a.object" [preset]="a.preset ?? {}" [open]="true" (openChange)="shell.adding.set(undefined)" (saved)="made(a, $event)" />
      }
    }
  `,
})
export class Beneath {
  protected readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly injector = inject(Injector);
  protected readonly shell = inject(Shell);
  protected readonly leaving = inject(Leaving);
  protected readonly pressed = signal<{ link: HTMLElement } | undefined>(undefined);
  protected readonly beside = signal<Type<unknown> | undefined>(undefined);

  constructor() { if (this.api.browser) app.beside?.().then(c => this.beside.set(c)); }

  // A number pressed before the dialers have loaded is kept for them.
  protected press(e: Event) {
    const link = (e.target as Element).closest<HTMLElement>('a[href^="tel:"]');
    if (!link) return;
    if (!matchMedia('(pointer: coarse)').matches) e.preventDefault();
    this.pressed.set({ link });
  }

  protected made(a: { object: string; stay?: boolean }, rec: Rec) {
    if (!a.stay) return void this.router.navigate(['/o', a.object, rec['id']]);
    const o = this.api.object(a.object)!;
    toasted(this.injector, t('shell.saved', 'Saved the {object, lower} “{name}”', { object: o.label, name: rec[o.name_field ?? 'name'] ?? '' }));
  }
}
