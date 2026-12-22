import type { Args, Part } from '../i18n';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import type { Credentials } from '../setup/api';

declare module '../parts' {
  interface Places { move: MoveKind }
}

export interface Box { key: keyof Credentials; label: Said; tip?: Said; secret?: boolean; hint?: string }
export interface Way { make: Said; steps: () => string[]; note: Said; boxes: Box[]; opens?: { label: Said; at: (address: string) => string | undefined }; other?: Said }
export interface Vendor {
  name: Said;
  ways: Way[];
  brings: [theirs: Said, here: Said][];
  stays: Said;
  rebuild: Said;
  reads: Said;
  file?: { name: Said; what: Said; ask: Said; how: (ask: Args[string]) => Part[]; go: Said; whose: Said; which: Said; another: Said };
  archived?: { of: string; there: (n: string, active: string, archived: string) => string; counted: (n: number) => string };
}
export interface MoveKind {
  vendors: Record<string, Vendor>;
  open: (n: number) => string;
  joined: Said;
  parts: Record<string, [Meaning, Said]>;
  same: { title: Said; info: Said; what: Said; line: (n: number, from: string) => string; is: (name: string, here: string) => string; isnt: (name: string) => string };
}
export const own = () => partOf('move', '*')!;
export const vendor = (id: string): Vendor | undefined => own().vendors[id];
