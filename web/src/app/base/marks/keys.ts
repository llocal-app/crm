import { Component, ViewEncapsulation, input, viewChild } from '@angular/core';
import { t } from '../i18n';
import { app } from '../manifest';
import { Toasts } from '../../ui';
import { Key } from './marks';
import { Pop } from './pop';

/** A key and what it does; a row with no key is a heading. */
export type KeyRow = [keys: string, does: string];

/** Whether what was pressed was meant for a field being typed in, or for something open over the page. */
export const typing = (e: KeyboardEvent) => {
  const t = e.target as HTMLElement;
  return t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || !!document.querySelector('dialog[open], .cpop:popover-open');
};
/** Ctrl and Alt with a letter submits as a status: O Open, P Pending, H On hold, S Solved. */
export const statusKey = (e: KeyboardEvent) => (e.ctrlKey && e.altKey ? ({ KeyO: 'open', KeyP: 'pending', KeyH: 'on_hold', KeyS: 'solved' } as Record<string, string>)[e.code] : undefined);

/**
 * A single key acted on a screen where nothing was being typed in: the first time in a session
 * it is said what it did and where every key is listed, so a letter typed by mistake is never a
 * mystery.
 */
export function told(toasts: Toasts, key: string, does: string) {
  const known: string[] = JSON.parse(sessionStorage.getItem(`${app.id}.keys`) ?? '[]');
  if (known.includes(key)) return;
  sessionStorage.setItem(`${app.id}.keys`, JSON.stringify([...known, key]));
  toasts.show(t('keys.used', '{key} is a shortcut: {does}. Shortcuts lists them all', { key: key.toUpperCase(), does }));
}

/**
 * The keys of a screen, behind one quiet "? Shortcuts": for people who never touch the mouse,
 * and never printed on the page. "?" opens it too.
 *
 *   <app-keys [keys]="[['J', 'Next case'], ['K', 'Previous case']]" />
 */
@Component({
  selector: 'app-keys',
  styleUrl: './keys.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Key, Pop],
  host: { class: 'hide-phone' },
  template: `
    <button type="button" class="keysb" #b aria-label="Keyboard shortcuts" title="Keyboard shortcuts" aria-haspopup="dialog" (click)="pop.toggle(b)"><b>?</b>{{ t('keys.shortcuts', 'Shortcuts') }}</button>
    <app-pop #pop look="pop keys" align="right" label="Keyboard shortcuts">
      <dl>
        @for (k of keys(); track k[1]) {
          @if (k[0]) {<div><dt>@for (c of k[0].split(' '); track $index) {<app-key>{{ c }}</app-key>}</dt><dd>{{ k[1] }}</dd></div>} @else {<h3>{{ k[1] }}</h3>}
        }
      </dl>
    </app-pop>
  `,
})
export class Keys {
  readonly keys = input.required<KeyRow[]>();
  private readonly pop = viewChild.required(Pop);
  private readonly opener = viewChild.required<{ nativeElement: HTMLElement }>('b');
  protected readonly t = t;
  toggle() { this.pop().toggle(this.opener().nativeElement); }
}
