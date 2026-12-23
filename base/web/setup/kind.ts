import type { Signal, Type } from '@angular/core';
import type { Params } from '@angular/router';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import type { SetupPipeline, SetupStage } from './api';

declare module '../parts' {
  interface Places { setup: SetupKind; stages: Stages }
}

export interface Need { tone: 'bad' | 'ask' | 'off'; glyph: Meaning; what: string; detail: string; act: string; link: string[]; query?: Params }
export interface Area { label: Said; glyph?: Meaning; thing?: Said; where?: Said; link?: string[]; quiet?: boolean }

export interface Stages {
  categories: [string, Said][];
  ends: string[];
  done: string;
  fresh: () => { first: Partial<SetupStage>; middle: Partial<SetupStage>; last: Partial<SetupStage>[] };
  odds?: { title: Said; bands: [string, Said][]; no: Said; press: (stage: string, p: number) => string; stalls: Said; drops: (stage: string, p: number) => string };
}

export interface SetupKind {
  core: string[];
  starts: { objects: string; role: string; pipelines?: string; [page: string]: string | undefined };
  queues: { on: string[]; info: Said };
  shared?: { name: string; on: string[]; label: Said };
  hours?: { info: Said; all: Said; link: string };
  year?: Said;
  /** The tiles of Setup's home, in their order: those here, and the app's own. The small say one thing. */
  home: ('agent' | 'objects' | 'flows' | 'pipelines' | 'access' | 'storage' | 'same' | 'company' | 'audit' | 'bin' | (string & {}))[];
  small?: string[];
  tiles: Record<string, Type<unknown>>;
  needs?: (pipes: Signal<SetupPipeline[] | undefined>) => Signal<Need[] | undefined>;
  company?: Type<unknown>;
  person?: Type<unknown>;
  erase?: { label: Said; why: Said; link: string[] };
  areas: Record<string, Area>;
  words: Record<string, Said>;
}

export const own = () => partOf('setup', '*')!;
export const startOn = <T extends { name: string }>(page: string, objects: T[]) => objects.find(o => o.name === own().starts[page]) ?? objects[0];
