import { NgComponentOutlet } from '@angular/common';
import { Component, ViewEncapsulation, inject } from '@angular/core';
import { Api, Hit, Place } from '../api';
import { called } from '../format';
import { t } from '../i18n';
import { FoundThere } from '../linked/found-there';
import { Launcher } from './launcher';
import { Glyph, Key, StageMark, Tile } from '../marks/marks';
import { Match } from '../marks/match';
import { partOf } from '../parts';
import { Shell } from './shell';

@Component({
  selector: 'app-launcher-list',
  imports: [FoundThere, Glyph, Key, Match, NgComponentOutlet, StageMark, Tile],
  host: { class: 'launchw' },
  styleUrl: './launcher.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @if (l.open()) {
      <button type="button" class="gcancel only-phone" (click)="l.close()">{{ t('common.cancel', 'Cancel') }}</button>
      <div class="lscrim" (click)="l.close()"></div>
      <div class="launcher pop" id="launcher" role="listbox" [attr.aria-label]="l.q() ? t('launcher.results', 'Results for {q}', { q: l.q() }) : t('launcher.recent', 'Recent')">
        @if (l.does().length) {
          <p class="l-h">{{ t('launcher.do', 'Do') }}</p>
          @for (c of l.does(); track c.label) {
            @let i = $index;
            <button type="button" class="opt" role="option" [class.on]="i === l.at()" [attr.aria-selected]="i === l.at()" (click)="l.go($event, { does: c })" (pointermove)="l.at.set(i)">
              <span class="lg"><app-i [m]="c.glyph" /></span><span><span class="t"><app-match [text]="c.label" [q]="l.q()" /></span>@if (c.says) {<span class="m keep">{{ c.says }}</span>}</span>
              @if (i === l.at()) {<app-key>↵</app-key>} @else if (c.key) {<app-key>{{ c.key }}</app-key>}
            </button>
          }
        }
        @if (l.places().length) {
          <p class="l-h">{{ l.q() ? t('launcher.go_to', 'Go to') : t('launcher.starred', 'Starred') }}</p>
          @for (p of l.places(); track p.kind + p.name) {
            @let i = l.rows().indexOf(rowOf(p));
            <a class="opt" role="option" [class.on]="i === l.at()" [attr.aria-selected]="i === l.at()" [attr.href]="href(p)" [attr.target]="p.kind === 'people' ? '_blank' : null" (click)="l.go($event, { place: p })" (pointermove)="l.at.set(i)">
              @if (p.kind === 'object') {
                <app-tile [object]="p.name" />
              } @else if (p.name === 'pipelines') {
                <span class="lg"><app-stage [n]="4" /></span>
              } @else {
                <span class="lg"><app-i [m]="p.glyph ?? 'go'" /></span>
              }
              <span><span class="t"><app-match [text]="p.label" [q]="l.q()" />@if (p.kind === 'people') {<app-i m="out" [s]="12" [b]="true" />}</span>@if (p.says ?? (i === l.at() ? p.about : ''); as said) {<span class="m" [class.keep]="p.kind === 'thing'">{{ said }}</span>}</span>
              @if (p.also?.length) {
                <span class="alias">@for (a of p.also!.slice(0, 2); track a) {{{ $first ? '' : ', ' }}<app-match [text]="a" [q]="l.q()" />}@if (p.also!.length > 2) { <b>+{{ p.also!.length - 2 }}</b>}</span>
              }
              @if (i === l.at()) {<app-key>↵</app-key>}
            </a>
          }
        }
        @if (l.hits().length) {
          @for (h of l.hits(); track h.id) {
            @let stars = l.starred().records.length;
            @if (l.q() ? $first : $index === stars || $first && !l.places().length) {<p class="l-h">{{ l.q() ? t('launcher.records', 'Records') : $index < stars ? t('launcher.starred', 'Starred') : t('launcher.recent', 'Recent') }}</p>}
            @let i = l.rows().indexOf(rowOf(h));
            <a class="opt" role="option" [class.on]="i === l.at()" [attr.aria-selected]="i === l.at()" [attr.href]="'/o/' + h.object + '/' + h.id" (click)="l.go($event, { hit: h })" (pointermove)="l.at.set(i)">
              @if (l.read().get(h.id); as rec) {<ng-container *ngComponentOutlet="part(h.object); inputs: { rec, q: l.q() }" />}
              @else {
                <app-tile [object]="h.object" />
                <span><span class="t"><app-match [text]="h.title || called(h.name)" [q]="l.q()" /></span><span class="m keep">{{ api.object(h.object)?.label }}{{ h.title && ' · ' + called(h.name) }}</span></span>
              }
              @if (i === l.at()) {<app-key>↵</app-key>}
            </a>
          }
        }
        @if (l.q()) {<app-found-there [q]="l.q()" />}
        @if (l.q() && !l.rows().length && !l.waiting() && l.elsewhere()) {
          <p class="l-none">{{ t('launcher.none', 'Nothing called “{q}”.', { q: l.q() }) }}</p>
        } @else if (!l.q() && !l.rows().length) {
          <p class="l-none">{{ t('launcher.empty', 'Type a name, a place, or what it was called where you came from.') }}</p>
        }
        @if (l.q()) {
          <a class="l-all" [attr.href]="l.results()" (click)="l.all($event)">{{ t('launcher.all', 'All results') }}<app-i m="go" [s]="14" [b]="true" /></a>
        }
      </div>
    }
  `,
})
export class LauncherList {
  protected readonly l = inject(Launcher);
  protected readonly api = inject(Api);
  protected readonly called = called;
  protected part(object: string) { return partOf('launch', object)!.is; }
  protected readonly t = t;
  private readonly shell = inject(Shell);

  protected rowOf(x: Place | Hit) {
    return this.l.rows().find(r => r.place === x || r.hit === x)!;
  }
  protected href(p: Place) { return this.shell.address(p); }
}
