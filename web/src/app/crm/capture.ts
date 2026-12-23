import { Component, ElementRef, ViewEncapsulation, afterNextRender, input, output, signal, viewChild } from '@angular/core';
import { t } from '../base/i18n';
import { Never } from '../mail-api';
import { Add, Glyph, Meaning } from '../base/marks/marks';
import { Pop } from '../base/marks/pop';

/**
 * A list of addresses or domains edited where it stands: each a chip with its cross, and one
 * more typed after Add, taken on Enter or on leaving the field. What it holds is said whole
 * each time it changes, for the screen to save.
 *
 *   <app-chips [items]="r.domains" m="web" [add]="t('capture.add_domain', 'Domain')" example="northwind.com" (changed)="save({ domains: $event })" />
 */
@Component({
  selector: 'app-chips',
  styleUrl: './capture.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Glyph],
  template: `
    <div class="cp-chips" role="group" [attr.aria-label]="label()">
      @for (c of items(); track c) {
        <span class="chip tagc" [class.ro]="!may()">@if (m(); as g) {<app-i [m]="g" [s]="14" />}<span class="cp-c">{{ c }}</span>
          @if (may()) {<button type="button" [attr.aria-label]="t('capture.remove', 'Remove {what}', { what: c })" (click)="changed.emit(less(c))"><app-i m="remove" [s]="12" [b]="true" /></button>}</span>
      } @empty {@if (none() && (!may() || !typing())) {<span class="meta cp-none">{{ none() }}</span>}}
      @if (may()) {
        @if (typing()) {
          <input class="chip chipin" #box [attr.aria-label]="add()" [placeholder]="example()" autocomplete="off" spellcheck="false" inputmode="email"
            (keydown.enter)="$event.preventDefault(); take(box)" (keydown.escape)="$event.stopPropagation(); typing.set(false)" (blur)="take(box); typing.set(false)" />
        } @else {
          <button type="button" class="addb" (click)="start()"><app-add>{{ add() }}</app-add></button>
        }
      }
    </div>
  `,
})
export class Chips {
  readonly items = input.required<string[]>();
  readonly m = input<Meaning>();
  /** The word after Add, and the field's name. */
  readonly add = input.required<string>();
  readonly example = input('');
  readonly label = input('');
  readonly none = input('');
  readonly may = input(true);
  /** Its field is open from the first: one is asked for. */
  readonly open = input(false);
  readonly changed = output<string[]>();
  protected readonly t = t;
  protected readonly typing = signal(false);
  private readonly box = viewChild<ElementRef<HTMLInputElement>>('box');
  constructor() { afterNextRender(() => this.open() && this.start()); }
  protected less(c: string) { return this.items().filter(x => x !== c); }
  protected start() {
    this.typing.set(true);
    setTimeout(() => this.box()?.nativeElement.focus());
  }
  protected take(box: HTMLInputElement) {
    const typed = box.value.trim().toLowerCase();
    box.value = '';
    if (typed && !this.items().includes(typed)) this.changed.emit([...this.items(), typed]);
  }
}

/**
 * Not sales, as asked: just this, or never its sender again, or never anyone at its sender's
 * domain (not offered for an address anyone can have). Opened from whatever asked for it.
 *
 *   <app-not-sales #ns [address]="a" [free]="false" (chose)="gone($event)" />   ns.open(button)
 */
@Component({
  selector: 'app-not-sales',
  styleUrl: './capture.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Pop],
  template: `
    <app-pop #menu role="menu" align="right" [label]="t('capture.not_sales', 'Not sales')">
      <p class="cmenu-h"><b>{{ t('capture.not_sales', 'Not sales') }}</b><span class="meta">{{ t('capture.not_sales_said', 'Deleted for good, and never captured again') }}</span></p>
      <button type="button" role="menuitem" (click)="chose.emit('')"><app-i m="delete" [s]="18" />{{ t('capture.just_this', 'Just this') }}</button>
      @if (address()) {<button type="button" role="menuitem" (click)="chose.emit('address')"><app-i m="blocks" [s]="18" /><span class="cp-mi">{{ t('capture.never_address', 'And never from {address}', { address: address() }) }}</span></button>}
      @if (address() && !free()) {<button type="button" role="menuitem" (click)="chose.emit('domain')"><app-i m="web" [s]="18" /><span class="cp-mi">{{ t('capture.never_domain', 'And never from anyone at {domain}', { domain: domain() }) }}</span></button>}
    </app-pop>
  `,
})
export class NotSales {
  readonly address = input('');
  /** Anyone can have an address at its domain: never from the domain is not offered. */
  readonly free = input(false);
  readonly chose = output<Never>();
  protected readonly t = t;
  private readonly menu = viewChild.required(Pop);
  protected domain() { return this.address().split('@')[1] ?? ''; }
  open(at: HTMLElement) { this.menu().toggle(at); }
}

/** What a not-sales act says once done, by what else was asked. */
export function goneSaid(never: Never, address: string) {
  return never === 'address' ? t('capture.gone_address', 'Removed. Nothing from {address} is captured again.', { address })
    : never === 'domain' ? t('capture.gone_domain', 'Removed. Nothing from anyone at {domain} is captured again.', { domain: address.split('@')[1] ?? '' })
    : t('capture.gone', 'Removed for good.');
}
