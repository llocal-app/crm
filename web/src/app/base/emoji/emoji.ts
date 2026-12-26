import { HttpClient } from '@angular/common/http';
import { Component, ElementRef, Service, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { fold } from '../format';
import { lang } from '../i18n';

/** One of the company's own: a picture, or what else it is a name for. */
export interface Own { name: string; means?: string; picture?: string; still?: string; created_at: string; created_by: number | null; 'created_by.name': string | null }
/** One to choose: what it puts among words, 🎉 or :party:, what it is called, and the words it is found by. */
export interface Smile { is: string; names: string[]; label: string; words: string[]; toned: boolean; own?: Own }

export const kinds = ['people', 'nature', 'food', 'activity', 'travel', 'objects', 'symbols', 'flags'] as const;
export const tones = ['', '🏻', '🏼', '🏽', '🏾', '🏿'];
const usual = ['👍', '❤️', '🎉', '😄', '👀', '✅', '🙏', '🚀'];
const said: Record<string, () => Promise<{ default: string }>> = { pl: () => import('./words-pl.json') };
const written = /:([\p{L}\p{N}_+'-]{1,100}):/gu;
const faded = 0.95;

const skinned = (is: string, tone: number) => (tone ? is.replace(/(?<!\u200d(?=🤝))\p{Emoji_Modifier_Base}\ufe0f?/gu, one => one.replace('\ufe0f', '') + tones[tone]) : is);
const words = (text: string) => text.split(/[\s_|-]+/).filter(Boolean);

/** The latest set this device draws: a face it lacks takes the colour of the pen. */
function newest() {
  const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;
  const inked = (face: string, ink: string) => { pen.clearRect(0, 0, 32, 32); pen.fillStyle = ink; pen.font = '20px sans-serif'; pen.fillText(face, 0, 24); return pen.getImageData(0, 0, 32, 32).data.join(); };
  return Object.entries({ '🫨': 15, '🫩': 16, '🫪': 17, '🫫': 18 }).reduce((last, [face, set]) => (inked(face, 'black') === inked(face, 'white') ? set : last), 14);
}

function read(faces: string, there?: string): Smile[][] {
  const last = newest(), lines = faces.split('\n'), folded = fold(faces).split('\n'), labels = there?.split('\n'), found = there ? fold(there).split('\n') : [], groups: Smile[][] = [[]];
  lines.forEach((line, i) => {
    if (!line) return void groups.push([]);
    const [, is, tone, set, names] = /^([^ ~^]+)(~?)(?:\^(\d+))? ([^|]*)/.exec(line)!, called = names.split(' ');
    if (Number(set ?? 0) <= last) groups.at(-1)!.push({ is, toned: !!tone, names: called, label: labels?.[i].split('|')[0] ?? called[0].replaceAll('_', ' '), words: words(folded[i].slice(folded[i].indexOf(' ')) + ' ' + (found[i] ?? '')) });
  });
  return groups;
}

// The rules of typing stand outside any page, and read what has come by the time they are asked.
let named: (name: string, used: boolean) => string | undefined = () => undefined;
/** What a name between colons puts: 🎉 for tada, :party: for one of the company's own. Used is it being typed there and then. */
export const emojiNamed = (name: string, used = false) => named(name, used);

@Service()
export class Emojis {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly groups = signal<Smile[][]>([]);
  readonly own = signal<Own[]>([]);
  readonly tone = signal(0);
  private readonly used = signal<Record<string, number>>({});
  private asked = false;
  private changed = false;
  private reading?: { lang: string; done: Promise<void> };

  private readonly means = computed(() => new Map<string, string>(this.own().map(o => [o.name, o.means ?? `:${o.name}:`])));
  private readonly pictures = computed(() => new Map(this.own().flatMap(o => (o.picture ? [[`:${o.name}:` as string, o] as const] : []))));
  /** Each group as it is shown, the company's own at the end, all with the other names the company gave them. */
  readonly all = computed(() => {
    const also = new Map<string, string[]>();
    for (const { name, means } of this.own()) if (means) also.set(means, [...(also.get(means) ?? []), name]);
    const named = (s: Smile): Smile => { const more = also.get(s.is); return more ? { ...s, names: [...s.names, ...more], words: [...s.words, ...more.flatMap(n => words(fold(n)))] } : s; };
    const own = [...this.pictures()].map(([is, o]): Smile => ({ is, own: o, names: [o.name], label: o.name.replaceAll('_', ' '), words: words(fold(o.name)), toned: false }));
    return [...this.groups().map(group => (also.size ? group.map(named) : group)), own.map(named)];
  });
  private readonly byName = computed(() => new Map(this.all().flat().flatMap(s => s.names.map(n => [n, s] as const))));
  private readonly byFace = computed(() => new Map(this.all().flat().map(s => [bare(s.is), s])));

  constructor() {
    named = (name, used) => {
      const [plain, tone] = name.toLowerCase().split('::skin-tone-'), one = this.byName().get(plain);
      if (one && used) this.use(one.is);
      return one && (tone ? skinned(one.is, Number(tone) - 1) : this.put(one));
    };
    effect(() => { const mine = this.api.me()?.emoji; if (mine && !this.changed) untracked(() => { this.tone.set(mine.tone ?? 0); this.used.set(mine.used ?? {}); }); });
    this.api.onChange(object => { if (this.asked && (object === 'emoji' || object === '*')) this.learn(); });
    document.addEventListener('visibilitychange', () => { if (document.hidden && this.changed) this.tell(); });
  }

  /** Has all there is to choose from come, in the reader's language: everyone's are a part of the app of their own. */
  load() {
    this.ask();
    const into = lang();
    if (this.reading?.lang !== into) {
      const done = Promise.all([import('./faces.json'), said[into]?.()]).then(([faces, there]) => this.groups.set(read(faces.default, there?.default)));
      this.reading = { lang: into, done };
      done.catch(() => (this.reading = undefined));
    }
    return this.reading!.done;
  }

  /** The company's own by what stands for it, a :name: of any it has. */
  picture(is: string): Own | undefined { this.ask(); return this.pictures().get(this.means().get(is.slice(1, -1)) ?? is); }

  /** What stands for an emoji on a page: itself, or the picture of one of the company's own. */
  readonly face = (is: string): Element | string => { const own = is[0] === ':' ? this.picture(is) : undefined; return own ? pictured(own) : is; };

  /** Where a plain text has the names of the company's own, and what each stands for. */
  found(text: string) {
    return [...text.matchAll(written)].flatMap(m => { this.ask(); const is = this.means().get(m[1]); return is ? [{ key: m[0], at: m.index, is }] : []; });
  }

  /** What a name puts, or the emoji somebody gave in place of one. */
  named(name: string): string | undefined { return (this.byName().get(name.toLowerCase()) ?? this.of(name))?.is; }
  put(s: Smile) { return s.toned ? skinned(s.is, this.tone()) : s.is; }
  private of(is: string) { return this.byFace().get(bare(is)); }
  label(is: string) { return this.of(is)?.label ?? is; }

  /** What this person uses most, and then what most people do. */
  often(most: number): string[] {
    const mine = Object.entries(this.used()).sort(([, a], [, b]) => b - a).map(([is]) => is).filter(is => is[0] !== ':' || this.picture(is));
    return [...new Set([...mine, ...usual])].slice(0, most);
  }
  oftenOf(most: number) { return this.often(most).flatMap(is => this.of(is) ?? []); }

  use(is: string) {
    const one = this.of(is)?.is ?? is, was = Object.entries(this.used()).map(([face, n]) => [face, Math.round(n * faded * 100) / 100] as const);
    this.used.set({ ...Object.fromEntries(was.filter(([, n]) => n >= faded / 20)), [one]: (Object.fromEntries(was)[one] ?? 0) + 1 });
    this.changed = true;
  }
  skin(tone: number) { this.tone.set(tone); this.changed = true; }

  async find(typed: string, most = 48): Promise<Smile[]> {
    await this.load();
    const q = fold(typed.trim()), asked = words(q);
    if (!asked.length) return this.oftenOf(most);
    const whole = q.replace(/\s+/g, '_'), often = this.used();
    const rank = ({ names, words }: Smile) => {
      if (names.some(n => n === whole)) return 0;
      if (names.some(n => n.startsWith(whole))) return 1;
      return asked.every(a => words.some(w => w.startsWith(a))) ? 2 : names.some(n => n.includes(whole)) ? 3 : 4;
    };
    return this.all().flat().map(s => ({ s, at: rank(s), n: often[s.is] ?? 0 })).filter(({ at }) => at < 4).sort((a, b) => a.at - b.at || b.n - a.n).slice(0, most).map(({ s }) => s);
  }

  async add(one: { name: string; means?: string; picture?: string; still?: string }) { await firstValueFrom(this.http.post('/api/emoji', one)); await this.learn(); }
  async remove(name: string) { await firstValueFrom(this.http.delete(`/api/emoji/${encodeURIComponent(name)}`)); await this.learn(); }

  private ask() {
    if (this.asked) return;
    this.asked = true;
    queueMicrotask(() => this.learn().catch(() => (this.asked = false)));
  }
  private async learn() { this.own.set(await firstValueFrom(this.http.get<Own[]>('/api/emoji'))); }
  private tell() {
    this.changed = false;
    this.http.patch('/api/me/settings', { emoji: { tone: this.tone(), used: this.used() } }, { keepalive: true }).subscribe({ error: () => (this.changed = true) });
  }
}

const bare = (is: string) => is.replace(/[🏻-🏿\ufe0f]/gu, '');

/** The picture of one of the company's own, whose name is still there for whoever copies it, looks for it or can't see it. */
export function pictured({ name, picture, still }: Own) {
  const el = document.createElement('span');
  el.className = 'emoji';
  el.textContent = el.title = `:${name}:`;
  el.style.setProperty('--at', `url("${picture}")`);
  if (still) el.style.setProperty('--still', `url("${still}")`);
  return el;
}

/** An emoji wherever one stands by itself, as a reaction does. */
@Component({ selector: 'app-emoji', template: '', styleUrl: './emoji.css', encapsulation: ViewEncapsulation.None })
export class Emoji {
  readonly is = input.required<string>();
  constructor() {
    const emojis = inject(Emojis), host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    effect(() => host.replaceChildren(emojis.face(this.is())));
  }
}
