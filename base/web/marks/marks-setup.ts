import { Component, ViewEncapsulation, input } from '@angular/core';

export type RunDot = 'ok' | 'now' | 'bad' | 'stop' | 'end' | 'skip' | '';
@Component({ selector: 'app-run', styleUrl: './marks-setup.css', encapsulation: ViewEncapsulation.None, host: { class: 'run', role: 'img', '[attr.aria-label]': 'label()' }, template: `@for (d of dots(); track $index) {<i [class]="d"></i>}` })
export class RunMark {
  readonly dots = input.required<RunDot[]>();
  readonly label = input('');
}

@Component({ selector: 'app-link', styleUrl: './marks-setup.css', encapsulation: ViewEncapsulation.None, host: { '[class]': '"lnk " + state() + (long() ? " long" : "")', role: 'img', '[attr.aria-label]': 'state() === "ok" ? "Joined" : state() === "off" ? "Not joined yet" : state()' }, template: `<i></i>` })
export class LinkMark {
  readonly state = input.required<'ok' | 'busy' | 'you' | 'broken' | 'off'>();
  readonly long = input(false);
}
