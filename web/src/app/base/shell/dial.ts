import { Service, computed, inject, signal } from '@angular/core';
import { Subject } from 'rxjs';
import { Api } from '../api';
import { t } from '../i18n';
import { app } from '../manifest';

interface Dialer { key: string; name: () => string; to: (n: string) => string }
export const dialers: Dialer[] = [
  { key: 'voice', name: () => t('dial.voice', 'Google Voice'), to: n => `https://voice.google.com/u/0/calls?a=nc,${encodeURIComponent(n)}` },
  { key: 'teams', name: () => t('dial.teams', 'Microsoft Teams'), to: n => `https://teams.microsoft.com/l/call/0/0?users=4:${encodeURIComponent(n)}` },
  { key: 'dialpad', name: () => t('dial.dialpad', 'Dialpad'), to: n => `dialpad://${n}` },
  { key: 'device', name: () => t('dial.device', 'This computer’s phone app'), to: n => `tel:${n}` },
];

@Service()
export class Dial {
  private readonly api = inject(Api);
  readonly app = signal(dialers.find(d => this.api.browser && d.key === localStorage.getItem(`${app.id}.calls`)));
  readonly offered = computed(() => !!this.api.cat()?.objects.some(o => o.fields.some(f => f.type === 'phone')));
  readonly called = new Subject<string>();
  readonly asking = signal<{ from: HTMLElement; number?: string } | undefined>(undefined);

  press(e: MouseEvent) {
    const link = (e.target as Element).closest<HTMLAnchorElement>('a[href^="tel:"]');
    if (!link) return;
    const number = link.getAttribute('href')!.slice(4);
    if (matchMedia('(pointer: coarse)').matches) return this.called.next(number);
    e.preventDefault();
    if (this.app()) this.open(number);
    else this.asking.set({ from: link, number });
  }

  pick(d: Dialer) {
    const number = this.asking()?.number;
    localStorage.setItem(`${app.id}.calls`, d.key);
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

  // A country code is guessed only where it is sure: ten digits, at a company in US or Canadian dollars.
  private whole(typed: string) {
    const n = typed.replace(/\s*(?:x|ext|#|,|;).*$/i, ''), digits = n.replace(/\D/g, '');
    if (/^\s*(?:\+|00)/.test(n)) return '+' + digits.replace(/^00/, '');
    const near = ['USD', 'CAD'].includes(this.api.cat()?.company.currency ?? '') && /^1?(\d{10})$/.exec(digits);
    return near ? '+1' + near[1] : digits;
  }
}
