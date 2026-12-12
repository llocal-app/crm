import { Component, ViewEncapsulation, input } from '@angular/core';

// The marks only Setup draws, kept in a file of their own so the first screen does not load
// them. Each is an entry of the dictionary in marks.ts, like every other.

/** A run's steps as a row of dots: done, here now, failed here, stopped here, passed over; a small grey dot is not reached. */
/** A step done, the one now, failed, stopped there (at rest), ended there by the customer's own answer, skipped, or not reached. */
export type RunDot = 'ok' | 'now' | 'bad' | 'stop' | 'end' | 'skip' | '';
@Component({ selector: 'crm-run', styleUrl: './marks-setup.css', encapsulation: ViewEncapsulation.None, host: { class: 'run', role: 'img', '[attr.aria-label]': 'label()' }, template: `@for (d of dots(); track $index) {<i [class]="d"></i>}` })
export class RunMark {
  readonly dots = input.required<RunDot[]>();
  readonly label = input('');
}

/** A connection: two dots and the line between them: joined, being joined, waiting for you, broken, or not joined yet. */
@Component({ selector: 'crm-link', styleUrl: './marks-setup.css', encapsulation: ViewEncapsulation.None, host: { '[class]': '"lnk " + state() + (long() ? " long" : "")', role: 'img', '[attr.aria-label]': 'state() === "ok" ? "Joined" : state() === "off" ? "Not joined yet" : state()' }, template: `<i></i>` })
export class LinkMark {
  readonly state = input.required<'ok' | 'busy' | 'you' | 'broken' | 'off'>();
  readonly long = input(false);
}
