import { computed, signal } from '@angular/core';

// The words of every screen, in the person's language. A message is written once, where it is
// used, as its key and its English: t('bell.title', 'Notifications'). The English stays in the
// code, so English costs the first load nothing; another language's catalog (i18n/<lang>.json
// at the repository's root, which the server reads too) is fetched only when it is chosen, once.
// Patterns are ICU's MessageFormat: {name}, {n, number}, {n, number, percent}, {s, lower},
// {n, plural, =0 {…} one {# …} other {# …}}, {s, select, a {…} other {…}}. Dates, times and
// money are formatted with format.ts first and passed in as text.

export type Args = Record<string, unknown>;
/** A piece of a sentence: its words, or the place an element goes (parts). */
export interface Part { text?: string; slot?: string }

/** The pseudo-locales: English accented and a third longer, and English right to left. */
export const pseudo = 'en-XA', mirror = 'ar-XB';

const sources: Partial<Record<string, () => Promise<{ default: Record<string, string> }>>> = {
  pl: () => import('../../../../i18n/pl.json'),
};

/** The language every screen is in; it changes only once its catalog is here. */
export const lang = signal('en');
const words = signal<Record<string, string>>({});
export const rtl = (l: string) => ['ar', 'he', 'fa', 'ur', 'ps', 'yi'].includes(l.split('-')[0]);
export const dir = computed(() => (rtl(lang()) ? 'rtl' : 'ltr'));

const fetched = new Map<string, Promise<Record<string, string>>>();
/** Shows the CRM in a language: what is on the screen stays as it is until the catalog arrives. */
export async function useLanguage(l: string) {
  if (l === lang()) return;
  const source = sources[l];
  if (source && !fetched.has(l)) fetched.set(l, source().then(m => m.default));
  const got = source ? await fetched.get(l)! : {};
  words.set(got);
  lang.set(l);
  if (typeof document !== 'undefined') {
    document.documentElement.lang = l;
    document.documentElement.dir = rtl(l) ? 'rtl' : 'ltr';
  }
  try { localStorage.setItem('crm.lang', l); } catch {}
}

/** A message in the person's language. */
export const t = (key: string, english: string, args: Args = {}) => say(words()[key] ?? english, args);

/** A pattern the server sent in the person's language (X-Said), with its values formatted here. */
export function say(pattern: string, args: Args): string {
  const l = lang(), out = render(l, pattern, args, undefined);
  return l === pseudo ? `[${out}${'~'.repeat(Math.ceil([...out].length / 3))}]` : out;
}

/**
 * A message whose arguments include elements: each argument passed as slot('name') comes back
 * as { slot: 'name' } at its place in the sentence, the words around it as { text }.
 */
export function parts(key: string, english: string, args: Args = {}): Part[] {
  return t(key, english, args).split('\u0000').map((s, i) => (i % 2 ? { slot: s } : { text: s })).filter(p => p.slot || p.text);
}
export const slot = (name: string) => `\u0000${name}\u0000`;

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
    const v = args[name];
    if (!kind) out += typeof v === 'number' ? numberIn(l).format(v) : String(v ?? '');
    else if (kind === 'number') out += numberIn(l, rest === 'percent').format(v as number);
    else if (kind === 'lower') out += String(v).charAt(0).toLocaleLowerCase(l) + String(v).slice(1);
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
