import { DestroyRef, Service, signal } from '@angular/core';
import { fold } from '../format-shell';
import type { Meaning } from '../marks/marks-shell';

/** What is done from "Search or go to". One `of` something, a person or a place among many, is found only once that is typed. */
export interface Command { label: string; glyph: Meaning; also?: string; of?: string; says?: string; key?: string; run: () => void }

const most = 5;

/** An app's commands are its part `commands`; a page adds its own while it is open, and leaves out what can't be done. */
@Service()
export class Commands {
  /** The box is open: what a page reads only for its commands waits for this. */
  readonly open = signal(false);
  private readonly sets = signal<(() => Command[])[]>([]);

  add(theirs: () => Command[], until: DestroyRef) {
    this.sets.update(all => [theirs, ...all]);
    until.onDestroy(() => this.sets.update(all => all.filter(s => s !== theirs)));
  }

  found(typed: string) {
    const words = fold(typed).split(/\s+/).filter(Boolean), begins = (text: string, word: string) => fold(text).split(/[\s-]+/).some(w => w.startsWith(word)), leads = (c: Command) => +fold(c.label).startsWith(words.join(' '));
    if (!words.length) return [];
    return this.sets().flatMap(theirs => theirs())
      .filter(({ label, also = '', of = '' }) => words.every(w => begins(`${label} ${also} ${of}`, w)) && (!of || words.slice(1).some(w => begins(of, w))))
      .sort((a, b) => leads(b) - leads(a)).slice(0, most);
  }
}
