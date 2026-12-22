import { Service, inject, signal } from '@angular/core';
import { Subject } from 'rxjs';
import { Api } from '../api';
import { t } from '../i18n';

/** What rings a number, and the address that opens it there, ready to call. */
interface Dialer { key: string; name: () => string; to: (n: string) => string }
export const dialers: Dialer[] = [
  { key: 'voice', name: () => t('dial.voice', 'Google Voice'), to: n => `https://voice.google.com/u/0/calls?a=nc,${encodeURIComponent(n)}` },
  { key: 'teams', name: () => t('dial.teams', 'Microsoft Teams'), to: n => `https://teams.microsoft.com/l/call/0/0?users=4:${encodeURIComponent(n)}` },
  { key: 'dialpad', name: () => t('dial.dialpad', 'Dialpad'), to: n => `dialpad://${n}` },
  { key: 'device', name: () => t('dial.device', 'This computer’s phone app'), to: n => `tel:${n}` },
];

/**
 * Calls from a computer. A browser rings nothing itself, and a number's link does nothing
 * where no app answers it, so each device keeps which app its calls open in, asked at the
 * first one. A phone rings its own way. Every number is a plain tel: link; the shell hears
 * the press (app.ts), and an open record writes the call down (record.ts).
 */
@Service()
export class Dial {
  private readonly api = inject(Api);
  readonly app = signal(dialers.find(d => this.api.browser && d.key === localStorage.getItem('crm.calls')));
  /** Each number as it is called, as its link has it. */
  readonly called = new Subject<string>();
  /** Whoever asked which app, for the shell's menu to open by; with the number that waits for the answer. */
  readonly asking = signal<{ from: HTMLElement; number?: string } | undefined>(undefined);

  /** A press on a number's link. A phone follows the link; a computer opens the app it calls with, or asks. */
  press(e: MouseEvent, link: HTMLAnchorElement) {
    const number = link.getAttribute('href')!.slice(4);
    if (matchMedia('(pointer: coarse)').matches) return this.called.next(number);
    e.preventDefault();
    if (this.app()) this.open(number);
    else this.asking.set({ from: link, number });
  }

  pick(d: Dialer) {
    const number = this.asking()?.number;
    localStorage.setItem('crm.calls', d.key);
    this.app.set(d);
    this.asking.set(undefined);
    if (number) this.open(number);
  }

  private open(number: string) {
    const to = this.app()!.to(this.whole(number));
    if (to.startsWith('https:')) window.open(to, '_blank', 'noopener');
    else location.href = to;
    this.called.next(number);
  }

  /** The number as an app takes it: digits after a +, without its extension. One written the short way gets its country only where that is sure: a company in US or Canadian dollars, and ten digits. */
  private whole(typed: string) {
    const n = typed.replace(/\s*(?:x|ext|#|,|;).*$/i, ''), digits = n.replace(/\D/g, '');
    if (/^\s*(?:\+|00)/.test(n)) return '+' + digits.replace(/^00/, '');
    const near = ['USD', 'CAD'].includes(this.api.cat()?.company.currency ?? '') && /^1?(\d{10})$/.exec(digits);
    return near ? '+1' + near[1] : digits;
  }
}
