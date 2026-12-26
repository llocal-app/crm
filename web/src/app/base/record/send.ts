import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { ApplicationRef, Component, ComponentRef, EnvironmentInjector, Service, computed, createComponent, inject, signal } from '@angular/core';
import { BehaviorSubject, Observable, filter, firstValueFrom, takeUntil } from 'rxjs';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import type { Said } from '../pictures/shrink';
import type { FileInfo } from './api';

interface Upload { id: string; received_bytes: number; total_bytes: number; file?: FileInfo }
interface Going { id: string; name: string; part: number; waits: boolean; quiet: boolean; stop: () => void }

const least = 1 << 20, most = 32 << 20;

/** A large file goes a piece at a time, at its own pace: it waits for a lost connection and goes on from what came through. */
@Service()
export class Sending {
  private readonly http = inject(HttpClient);
  private readonly app = inject(ApplicationRef);
  private readonly environmentInjector = inject(EnvironmentInjector);
  private shown?: ComponentRef<Progress>;
  readonly going = signal<Going[]>([]);

  constructor() { addEventListener('beforeunload', e => this.going().length && e.preventDefault()); }

  private show() {
    this.shown = createComponent(Progress, { environmentInjector: this.environmentInjector, hostElement: document.querySelector('ui-toasts')!.appendChild(document.createElement('div')) });
    this.app.attachView(this.shown.hostView);
  }

  /** With tell, whoever sends it shows how far it is: nothing is shown here. */
  async send(object: string, record: number, file: File, is_draft: boolean, picture?: Said, tell?: (part: number) => void): Promise<FileInfo> {
    let u = await firstValueFrom(this.http.post<Upload>(`/api/records/${object}/${record}/uploads`, { name: file.name, total_bytes: file.size, mark: String(file.lastModified), is_draft, picture }));
    const at = `/api/uploads/${u.id}`, stops = new BehaviorSubject(false), stopped = stops.pipe(filter(on => on)), ask = (what: Observable<Upload>) => firstValueFrom(what.pipe(takeUntil(stopped)));
    const say = (change: Partial<Going>) => this.going.update(all => all.map(g => (g.id === u.id ? { ...g, ...change } : g)));
    let size = least, tries = 0, over = false;
    if (!this.shown && !tell) this.show();
    this.going.update(all => [...all, { id: u.id, name: file.name, part: u.received_bytes / file.size, waits: false, quiet: !!tell, stop: () => { over = true; stops.next(true); } }]);
    try {
      while (!u.file) {
        const from = u.received_bytes, began = performance.now();
        try {
          u = await ask(this.http.put<Upload>(at, file.slice(from, from + size), { params: { offset: from } }));
          size = performance.now() - began < 1500 ? Math.min(size * 2, most) : Math.max(size / 2, least);
          tries = 0;
        } catch (e) {
          const status = (e as HttpErrorResponse).status;
          if (over || (status >= 400 && status < 500 && ![408, 409, 429].includes(status))) throw e;
          say({ waits: status !== 409 });
          await Promise.race([new Promise(done => setTimeout(done, 1000 * Math.min(2 ** tries++, 15))), firstValueFrom(stopped), new Promise(done => addEventListener('online', done, { once: true }))]);
          u = await ask(this.http.get<Upload>(at)).catch(() => u);
        }
        say({ part: u.received_bytes / file.size, waits: tries > 1 });
        tell?.(u.received_bytes / file.size);
      }
      return u.file;
    } catch (e) {
      firstValueFrom(this.http.delete(at)).catch(() => 0);
      throw over ? new HttpErrorResponse({ status: 400, error: t('upload.stopped', 'Stopped adding “{name}”', { name: file.name }) }) : e;
    } finally {
      this.going.update(all => all.filter(g => g.id !== u.id));
    }
  }
}

@Component({
  selector: 'app-sending',
  imports: [Glyph],
  styleUrl: './send.css',
  template: `
    @for (g of shown(); track g.id) {
      <div class="toast">
        <p><span class="n">{{ g.waits ? t('upload.waits', 'Waiting for the connection') : g.name }}</span><span class="bar" role="progressbar" [attr.aria-label]="g.name" aria-valuemin="0" aria-valuemax="100" [attr.aria-valuenow]="pct(g)" [class.waits]="g.waits"><i [style.width.%]="g.part * 100"></i></span></p>
        <span class="of">{{ t('audit.percent', '{n}%', { n: pct(g) }) }}</span>
        <button type="button" class="btn icon" [attr.aria-label]="t('upload.stop', 'Stop adding {name}', { name: g.name })" (click)="g.stop()"><app-i m="close" [s]="18" /></button>
      </div>
    }`,
})
export class Progress {
  protected readonly t = t;
  private readonly sending = inject(Sending);
  protected readonly shown = computed(() => this.sending.going().filter(g => !g.quiet));
  protected pct(g: Going) { return Math.floor(g.part * 100); }
}
