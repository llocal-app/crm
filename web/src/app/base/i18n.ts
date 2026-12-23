import { computed, signal } from '@angular/core';
import { Manifest, app } from './manifest';

export type Args = Record<string, unknown>;
export interface Part { text?: string; slot?: string; bold?: string }

export const pseudo = 'en-XA', mirror = 'ar-XB';

export const lang = signal('en');
const words = signal<Record<string, string>>({});
export const rtl = (l: string) => ['ar', 'he', 'fa', 'ur', 'ps', 'yi'].includes(l.split('-')[0]);
export const dir = computed(() => (rtl(lang()) ? 'rtl' : 'ltr'));

const shared: Manifest['words'] = { pl: () => import('../words/pl.json') };
export async function useLanguage(l: string) {
  if (l === lang()) return;
  const layers = await Promise.all([shared[l], app.words[l]].map(load => load?.()));
  words.set(Object.assign({}, ...layers.map(m => m?.default)));
  lang.set(l);
  if (typeof document !== 'undefined') {
    document.documentElement.lang = l;
    document.documentElement.dir = rtl(l) ? 'rtl' : 'ltr';
  }
  try { localStorage.setItem(`${app.id}.lang`, l); } catch {}
}

/** An app's own words in place of the ones here, by their key, where its people know the thing by another name. */
const instead: Record<string, (args: Args) => string> = {};
export const says = (own: typeof instead) => { Object.assign(instead, own); };

const called = new Map<string, string>();
function own(english: string): string {
  if (!app.calls) return english;
  if (!called.has(english)) called.set(english, app.calls(english));
  return called.get(english)!;
}

export const t = (key: string, english: string, args: Args = {}): string => told(key, own(english), args);
/** What the server said: its English is in the app's words already, with a person's own among them. */
export const told = (key: string, english: string, args: Args = {}): string => instead[key]?.(args) ?? say(words()[key] ?? english, args);

export function say(pattern: string, args: Args): string {
  const l = lang(), out = render(l, pattern, args, undefined);
  return l === pseudo ? `[${out}${'~'.repeat(Math.ceil([...out].length / 3))}]` : out;
}

export function parts(key: string, english: string, args: Args = {}): Part[] {
  return t(key, english, args).split('\u0000').map((s, i) => (i % 2 ? (s[0] === '*' ? { bold: s.slice(1) } : { slot: s }) : { text: s })).filter(p => p.slot || p.text || p.bold);
}
export const slot = (name: string) => `\u0000${name}\u0000`;
export const bold = (text: unknown) => slot('*' + text);

const plurals = new Map<string, Intl.PluralRules>();
const numbers = new Map<string, Intl.NumberFormat>();
const numberIn = (l: string, percent = false) => {
  const k = l + percent;
  if (!numbers.has(k)) numbers.set(k, new Intl.NumberFormat(l, percent ? { style: 'percent', maximumFractionDigits: 0 } : { maximumFractionDigits: 2 }));
  return numbers.get(k)!;
};
const accents = Object.fromEntries([...'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ'].map((c, i) => [c, [...'ȧƀƈḓḗƒɠħīĵķŀḿƞǿƥɋřşŧŭṽẇẋẏẑȦƁƇḒḖƑƓĦĪĴĶĿḾȠǾƤɊŘŞŦŬṼẆẊẎẐ'][i]]));

function render(l: string, p: string, args: Args, hash: number | undefined): string {
  let out = '';
  for (let i = 0; i < p.length; ) {
    const c = p[i];
    if (c === '#' && hash !== undefined) { out += numberIn(l).format(hash); i++; continue; }
    if (c !== '{') { out += l === pseudo ? (accents[c] ?? c) : c; i++; continue; }
    const end = closing(p, i), [name, kind, rest] = split(p.slice(i + 1, end));
    i = end + 1;
    const v = args[name] ?? (name === 'app' ? app.noun() : undefined);
    if (!kind) out += typeof v === 'number' ? numberIn(l).format(v) : String(v ?? '');
    else if (kind === 'number') out += numberIn(l, rest === 'percent').format(v as number);
    else if (kind === 'lower') out += String(v).charAt(0).toLocaleLowerCase(l) + String(v).slice(1);
    else if (kind === 'upper') out += String(v).charAt(0).toLocaleUpperCase(l) + String(v).slice(1);
    else if (kind === 'select') { const o = options(rest); out += render(l, o[String(v)] ?? o['other'], args, hash); }
    else if (kind === 'plural') {
      const n = v as number, o = options(rest);
      if (!plurals.has(l)) plurals.set(l, new Intl.PluralRules(l));
      out += render(l, o['=' + n] ?? o[plurals.get(l)!.select(n)] ?? o['other'], args, n);
    } else throw new Error(`No type ${kind} in ${p}`);
  }
  return out;
}

function split(arg: string): [string, string, string] {
  const a = arg.indexOf(','), b = a < 0 ? -1 : arg.indexOf(',', a + 1);
  if (a < 0) return [arg.trim(), '', ''];
  return [arg.slice(0, a).trim(), (b < 0 ? arg.slice(a + 1) : arg.slice(a + 1, b)).trim(), b < 0 ? '' : arg.slice(b + 1).trim()];
}

function closing(p: string, open: number): number {
  for (let i = open, depth = 0; i < p.length; i++) {
    if (p[i] === '{') depth++;
    else if (p[i] === '}' && --depth === 0) return i;
  }
  throw new Error(`Unclosed { in ${p}`);
}

function options(s: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (let i = 0; i < s.length; ) {
    const open = s.indexOf('{', i);
    if (open < 0) break;
    const end = closing(s, open);
    out[s.slice(i, open).trim()] = s.slice(open + 1, end);
    i = end + 1;
  }
  return out;
}
