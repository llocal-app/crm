import { Component, ViewEncapsulation } from '@angular/core';
import { bold, parts, t } from '../i18n';

/** What an iPhone or iPad asks of a hand to put the app on its Home Screen, drawn as it draws them. */
@Component({
  selector: 'app-install-steps',
  styleUrl: './installed.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <ol class="ins-steps">
      <li><svg viewBox="0 0 24 24"><path d="M12 14V3M8.25 6.5L12 2.75l3.75 3.75M8.5 9.5H6.5A1.5 1.5 0 0 0 5 11v8.5A1.5 1.5 0 0 0 6.5 21h11a1.5 1.5 0 0 0 1.5-1.5V11a1.5 1.5 0 0 0-1.5-1.5h-2" /></svg><span>@for (p of share(); track $index) {@if (p.bold) {<b>{{ p.bold }}</b>} @else {{{ p.text }}}}</span></li>
      <li><svg viewBox="0 0 24 24"><rect x="3.75" y="3.75" width="16.5" height="16.5" rx="4" /><path d="M12 8v8M8 12h8" /></svg><span>@for (p of add(); track $index) {@if (p.bold) {<b>{{ p.bold }}</b>} @else {{{ p.text }}}}</span></li>
    </ol>
  `,
})
export class InstallSteps {
  protected readonly share = () => parts('install.share', 'Tap {share}. It may be behind {more}.', { share: bold(t('install.share_word', 'Share')), more: bold('•••') });
  protected readonly add = () => parts('install.add', 'Tap {add}.', { add: bold(t('install.add_word', 'Add to Home Screen')) });
}
