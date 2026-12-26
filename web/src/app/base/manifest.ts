import type { Type } from '@angular/core';
import type { Params, Routes } from '@angular/router';
import type { Api } from './api';
import type { Meaning } from './marks/marks-shell';

export type Said = () => string;

export interface Page { label: Said; link: string[]; glyph?: Meaning; query?: Params; covers?: string[]; when?: (api: Api) => boolean }

/** A place of the bar at the far left. */
export interface RailPlace extends Page {
  glyph: Meaning;
  /** What waits for the person there; true where there is only something new. It may inject, and reads signals. */
  count?: () => number | boolean;
  /** What stands in the second column there; on a phone it is the screen at the place's own address. */
  list?: () => Promise<Type<unknown>>;
  /** Its list has lines of more than one row. */
  wide?: boolean;
}
/** Something New makes there. `run` may inject. */
export interface RailMake { label: Said; glyph: Meaning; run: () => void; when?: (api: Api) => boolean }

export interface Facts {
  glyph?: Meaning;
  hue?: number;
  page?: string[];
  label?: Said;
  exact?: boolean;
  bare?: boolean;
  /** Called by its key as well as its title. */
  keyed?: boolean;
  person?: boolean;
  /** The field that, once filled, says a record is over wherever its stage stands. */
  over?: string;
  path?: { field: string; at: string; won: Said; lost: { value: string; reason: string; word: Said; act: Said; form: Said; ask: (name: string) => string } };
  total?: { field: string; glyph: Meaning; why: Said };
  intake?: Record<string, string>;
}

export interface Manifest {
  id: string;
  name: string;
  noun: Said;
  mark: Meaning;
  wordless?: boolean;
  glyphs: readonly (readonly [string, readonly string[]])[];
  words: Partial<Record<string, () => Promise<{ default: Record<string, string> }>>>;
  /** The English said here in the app's own words, where its people know a thing by another name. */
  calls?: (english: string) => string;
  apps: Record<string, { label: Said; dock: string[]; leads?: string; tabs?: (api: Api) => Page[] }>;
  makes?: { object: string; label: Said; run: () => void };
  beside?: () => Promise<Type<unknown>>;
  /** What stands in the frame of an app that starts with Rail (`shell/rail.ts`) in place of App: the first three places are a phone's dock. */
  rail?: {
    places: RailPlace[];
    /** What may stand beside a page, by the name an address says it with: ?thread=17 has the one called thread, whose input `of` is 17. */
    panes?: Record<string, () => Promise<Type<unknown>>>;
    makes?: RailMake[];
    /** The person's picture at the bar's foot, and what it opens, where the app has its own. */
    face?: Type<unknown>;
    mine?: () => Promise<Type<unknown>>;
  };
  results?: (q: string) => { link: string[]; query: Params };
  objects: Record<string, Facts>;
  tones?: Record<string, string>;
  brings: Record<string, string>;
  more: (string | Page)[];
  mine: Page[];
  /** What the bell calls the notices it keeps apart from those for the person themselves, where the app has such. */
  apart?: Said;
  /** Where someone chooses what they are told of. */
  hears?: { link: string[]; query?: Params };
  /** Its pages go on listening while they are hidden. */
  awake?: boolean;
  setup: (string | [string, Said, Meaning?])[];
  setupRoutes: () => Promise<Routes>;
  parts: Record<string, () => Promise<unknown>>;
}

export let app: Manifest;
export const defineApp = (manifest: Manifest) => { app = manifest; };
