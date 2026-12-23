import type { Type } from '@angular/core';
import type { Args, Part } from '../i18n';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import type { Credentials, ImportCheck, ImportRun } from '../setup/api';

declare module '../parts' {
  interface Places { move: MoveKind }
}

/** Opens is a page made from what is typed in the box, as one that gives a token to the key above it. */
export interface Box { key: keyof Credentials; label: Said; tip?: Said; secret?: boolean; hint?: string; opens?: { label: Said; at: (typed: string) => string | undefined } }
export interface Way { make: Said; steps: () => string[]; note: Said; boxes: Box[]; opens?: { label: Said; at: (address: string) => string | undefined; anywhere?: boolean }; other?: Said }
export interface Vendor {
  name: Said;
  ways: Way[];
  /** What comes, and what it is here where that is another thing. */
  brings: [theirs: Said, here?: Said][];
  stays: Said;
  rebuild: Said;
  reads: Said;
  /** What its pull is at, by the name of each step. */
  steps?: Record<string, Said>;
  /** What becomes of what it pulls. */
  then?: Said;
  file?: { name: Said; what: Said; ask: Said; how: (ask: Args[string]) => Part[]; go: Said; whose: Said; which: Said; another: Said };
  archived?: { of: string; there: (n: string, active: string, archived: string) => string; counted: (n: number) => string };
}
export interface MoveKind {
  vendors: Record<string, Vendor>;
  open: (n: number) => string;
  joined: Said;
  parts: Record<string, [Meaning, Said]>;
  /** Objects whose number says nothing to whoever moves a company. */
  uncounted?: string[];
  /** What else a file may be, beside a sheet and a bundle, and how its name ends. */
  takes?: { name: Said; what: Said; ends: string }[];
  /** What an app shows of a pull that waits for somebody, and of what it counted for itself in a check. Each takes the plan. */
  waits?: () => Promise<Type<unknown>>;
  counts?: () => Promise<Type<unknown>>;
  /** How long a pull under way takes. */
  about?: (run: ImportRun) => string;
  /** Where what came is seen: a link, and what to call it. */
  seen?: (check: ImportCheck) => { label: string; link: string[] } | undefined;
  same: { title: Said; info: Said; what: Said; line: (n: number, from: string) => string; is: (name: string, here: string) => string; isnt: (name: string) => string };
}
export const own = () => partOf('move', '*')!;
export const vendor = (id: string): Vendor | undefined => own().vendors[id];
