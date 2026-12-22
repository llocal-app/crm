import { app } from '../manifest';
import { Doc } from './doc';

export interface Draft { doc: Doc; was?: Doc | null }

const at = (key: string) => `${app.id}.draft.${key}`;

export const drafted = (key: string): Draft | undefined => JSON.parse(localStorage.getItem(at(key)) ?? 'null') ?? undefined;
export const draft = (key: string, kept: Draft) => localStorage.setItem(at(key), JSON.stringify(kept));
export const undraft = (key: string) => localStorage.removeItem(at(key));
