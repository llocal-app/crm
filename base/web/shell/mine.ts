import { NgComponentOutlet } from '@angular/common';
import { Component, inject, input } from '@angular/core';
import { Api } from '../api';
import { app } from '../manifest';
import { Face } from '../marks/marks-shell';
import { Pop } from '../marks/pop';
import { MineMenu } from './mine-menu';

/** The person's picture, and what it opens. */
@Component({
  selector: 'app-mine',
  imports: [Face, MineMenu, NgComponentOutlet, Pop],
  host: { style: 'display:contents' },
  template: `
    @if (api.me(); as me) {
      <button type="button" class="tool you" #mb [attr.aria-label]="me.name" aria-haspopup="menu" (click)="mine.toggle(mb)">@if (app.rail?.face; as face) {<ng-container *ngComponentOutlet="face" />} @else {<app-face [name]="me.name" />}</button>
      <app-pop #mine role="menu" [align]="align()">@defer (on idle; when mine.open()) {<app-mine-menu [from]="mb" (chosen)="mine.close()" />}</app-pop>
    }
  `,
})
export class Mine {
  readonly align = input<'right' | 'side'>('right');
  protected readonly api = inject(Api);
  protected readonly app = app;
}
