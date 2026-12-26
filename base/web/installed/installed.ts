import { HttpClient } from '@angular/common/http';
import { Service, computed, effect, inject, linkedSignal, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { app } from '../manifest';

/** How the app is installed here: by a press, by an iPhone's or iPad's own two steps, from a Mac's File menu, or not at all. */
export type Way = 'press' | 'steps' | 'menu';
/** Whether the person is told here with every page closed. `first` is an iPhone, which tells only what is installed. */
export type Rings = 'on' | 'off' | 'blocked' | 'first' | 'never';
export interface Device { id: number; browser: string; system: string; is_app: boolean; is_lost: boolean; seen_at: string }

interface Asking extends Event { prompt(): Promise<{ outcome: 'accepted' | 'dismissed' }> }

const sw = navigator.serviceWorker as ServiceWorkerContainer | undefined, touched = navigator.maxTouchPoints > 1;
const isPhone = 'standalone' in navigator, isMac = /Macintosh.*Version\/(1[7-9]|[2-9]\d).*Safari/.test(navigator.userAgent) && !touched;

/** The app on this device: installed or in a tab, whether it tells the person here, and what it keeps for when there is no connection. */
@Service()
export class Installed {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  private readonly at = computed(() => `${app.id}.device.${this.api.me()?.id}`);
  /** It stands in a window of its own, not in a browser's tab. */
  readonly isApp = this.api.browser && (matchMedia('(display-mode: standalone)').matches || !!(navigator as { standalone?: boolean }).standalone);
  readonly isHand = this.api.browser && matchMedia('(pointer: coarse)').matches;
  private readonly asking = signal<Asking | undefined>(undefined);
  readonly way = computed<Way | undefined>(() => (this.isApp ? undefined : this.asking() ? 'press' : isPhone ? 'steps' : isMac ? 'menu' : undefined));
  /** This browser's number among the person's devices, 0 while they aren't told here. */
  readonly device = linkedSignal(() => (this.api.browser && Number(localStorage.getItem(this.at()))) || 0);
  private readonly allowed = signal(typeof Notification === 'undefined' ? undefined : Notification.permission);
  readonly rings = computed<Rings>(() => {
    if (isPhone && !this.isApp) return 'first';
    if (!sw || !('PushManager' in window) || !this.allowed()) return 'never';
    return this.allowed() === 'denied' ? 'blocked' : this.device() ? 'on' : 'off';
  });
  /** What was on the screen last is kept here. */
  readonly keeps = signal(false);
  /** The topic of what came last, as it comes. */
  readonly came = signal<{ topic: string } | undefined>(undefined);
  private readonly counts = signal(() => this.api.unread());
  private isOld = false;

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      const n = this.counts()();
      if (this.api.opened()) (n ? navigator.setAppBadge?.(n) : navigator.clearAppBadge?.())?.catch(() => {});
    });
    // What was drawn with no connection is read again once there is one.
    effect(() => { if (this.api.catalog.headers()?.has('X-Kept')) untracked(() => this.old()); });
    effect(() => {
      if (!this.api.opened() || !this.isOld) return;
      this.isOld = false;
      untracked(() => this.readAll());
    });
    const arrives = effect(() => { if (this.api.opened()) { arrives.destroy(); untracked(() => this.arrive()); } });
  }

  /** The number on the app's icon, where it isn't the bell's. */
  badge(count: () => number) { this.counts.set(count); }

  /** Once, as the first page of the app is there: a browser offers to install what it is told of. */
  start() {
    addEventListener('beforeinstallprompt', e => { e.preventDefault(); this.asking.set(e as Asking); });
    addEventListener('appinstalled', () => this.asking.set(undefined));
    const dark = document.documentElement.dataset['look'] === 'dark';
    for (const [rel, href] of [['manifest', `/app.webmanifest${dark ? '?dark' : ''}`], ['apple-touch-icon', '/icon-apple.png']]) document.head.append(Object.assign(document.createElement('link'), { rel, href }));
    document.head.append(Object.assign(document.createElement('meta'), { name: 'apple-mobile-web-app-title', content: app.name }));
    if (!sw) return;
    this.keeps.set(this.isKept());
    sw.addEventListener('message', ({ data }: MessageEvent<{ open?: string; came?: string; kept?: true }>) => {
      if (data.open) this.router.navigateByUrl(data.open);
      if (data.came) this.came.set({ topic: data.came });
      if (data.kept) this.old();
    });
    // A page opened on what is kept has no stream to tell it that nobody is signed in any more: by this the worker finds out, and sends it on.
    const looks = () => { if (this.isOld) this.me().catch(() => {}); };
    addEventListener('online', looks);
    document.addEventListener('visibilitychange', async () => {
      if (document.hidden) return;
      looks();
      if (this.device() && (await this.shown()).length) this.save();
    });
  }

  /** There is a connection, and somebody signed in. */
  private async arrive() {
    if (!sw) return;
    const was = await caches.match('/whose', { cacheName: 'kept' });
    if (was && (await was.text()) !== (await this.me())) this.keeps.set(!(await caches.delete('kept')));
    if (!this.device()) await (await this.subscribed())?.unsubscribe();
    await this.works();
    if (this.device()) await this.save();
    if (this.isApp && !(await caches.has('kept'))) await this.keep(true);
    else if (this.keeps() && !(await caches.match('/api/catalog', { cacheName: 'kept' }))) this.readAll();
  }

  async install() {
    const { outcome } = await this.asking()!.prompt();
    if (outcome === 'accepted') this.asking.set(undefined);
  }

  /** Asked for by a press: a browser asks the person then alone. */
  async turnOn() {
    this.allowed.set(await Notification.requestPermission());
    if (this.allowed() !== 'granted') return;
    await this.works(true);
    await this.save(true, true);
  }
  async turnOff() {
    const id = this.device();
    this.forget();
    await (await this.subscribed())?.unsubscribe();
    await firstValueFrom(this.http.delete(`/api/push/${id}`));
    await this.works();
  }

  /** What was told of these is read: it goes from this device at once. The server has it go from the others (e.TakeBack). */
  async read(...topics: string[]) { for (const one of await this.shown()) if (topics.includes(one.tag)) one.close(); }

  /** Keeps what the app names as it is read, for when there is no connection; or drops all of it. */
  async keep(on: boolean) {
    if (!on) { this.keeps.set(false); await Promise.all((await caches.keys()).map(name => caches.delete(name))); return this.works(); }
    await (await caches.open('kept')).put('/whose', new Response(await this.me()));
    await this.works();
    await this.answers();
    this.keeps.set(true);
    this.readAll();
  }

  /** What an address would answer now, where the page has heard more since it asked: on a device that keeps, this is what stays. It may be said as
   * the page is left, since the worker sees to it. */
  put(address: string, answer: unknown) { sw?.controller?.postMessage({ put: address, answer: JSON.stringify(answer) }); }

  private old() { this.isOld = true; this.api.offline.set(true); }
  private readAll() { for (const one of [this.api.catalog, this.api.who, this.api.users]) one.reload(); this.api.stir(); }
  private me() { return firstValueFrom(this.http.get<{ id: string }>('/_llocal/me')).then(me => me.id); }

  /** The app's worker, while there is something for it to do, by the name that says what. */
  private async works(rings = !!this.device()) {
    const keeps = await caches.has('kept');
    if (keeps || rings) await sw!.register(`/worker.js${keeps ? '?keeps' : ''}`, { updateViaCache: 'none' });
    else await (await sw!.getRegistration())?.unregister();
  }
  private isKept() { return !!sw!.controller?.scriptURL.endsWith('?keeps'); }
  /** Until the worker that keeps is the one this page asks by way of. */
  private answers() {
    return new Promise<void>(done => {
      const hears = () => { if (!this.isKept()) return; sw!.removeEventListener('controllerchange', hears); done(); };
      sw!.addEventListener('controllerchange', hears);
      hears();
    });
  }

  private async subscribed() { return (await (await sw!.getRegistration())?.pushManager?.getSubscription()) ?? undefined; }
  private async shown() { return (await (await sw?.getRegistration())?.getNotifications()) ?? []; }

  /** Each time the app opens: a browser may have lost it, or the person removed it from another device; and what was read elsewhere goes from here. */
  private async save(asked = false, anew = false): Promise<void> {
    const { pushManager } = await sw!.ready, was = await pushManager.getSubscription();
    if (anew) await was?.unsubscribe();
    const applicationServerKey = !was || anew ? (await firstValueFrom(this.http.get<{ key: string }>('/api/push'))).key : '';
    const { endpoint, keys } = (applicationServerKey ? await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey }) : was!).toJSON();
    const { id, again, there } = await firstValueFrom(this.http.post<{ id: number; again?: true; there: string[] }>('/api/push', { id: this.device(), endpoint, keys, is_app: this.isApp, touched, asked }));
    if (again && !anew) return this.save(asked, true);
    if (!id) { this.forget(); await (await this.subscribed())?.unsubscribe(); return this.works(); }
    localStorage.setItem(this.at(), `${id}`);
    this.device.set(id);
    for (const one of await this.shown()) if (!there.includes(one.tag)) one.close();
  }

  private forget() { localStorage.removeItem(this.at()); this.device.set(0); }
}
