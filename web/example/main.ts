import { inject } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';
import type { Routes } from '@angular/router';
import { configure } from '../src/app/base/config';
import type { Manifest } from '../src/app/base/manifest';
import { Rail } from '../src/app/base/shell/rail';
import { Shell } from '../src/app/base/shell/shell';
import { Radio } from './radio';

declare module '../src/app/base/marks/marks-shell' {
  interface OwnMeanings { harbor: true }
}

const harbor: Manifest = {
  id: 'harbor',
  name: 'Harbor',
  noun: () => 'Harbor',
  mark: 'harbor',
  glyphs: [['anchor', ['harbor']]],
  words: {},
  apps: { harbor: { label: () => 'Harbor', dock: [] } },
  objects: { boat: { hue: 222 } },
  brings: {},
  more: ['boat'],
  mine: [{ label: () => 'My settings', link: ['/settings'] }],
  awake: true,
  rail: {
    places: [
      { label: () => 'Radio', link: ['/'], covers: ['/radio'], glyph: 'home', list: () => import('./channels').then(m => m.Channels), count: () => inject(Radio).waits() },
      { label: () => 'Boats', link: ['/o', 'boat'], glyph: 'company', count: () => inject(Radio).waits() > 0 },
      { label: () => 'Tides', link: ['/tides'], glyph: 'date', wide: true, list: () => import('./tides').then(m => m.Days) },
      { label: () => 'Log', link: ['/reports'], glyph: 'doc' },
    ],
    panes: { who: () => import('./channel').then(m => m.Who) },
    makes: [
      { label: () => 'Boat', glyph: 'company', run: () => inject(Shell).new('boat') },
      { label: () => 'Call', glyph: 'bell', run: () => inject(Radio).say(1, 'All boats, all boats') },
    ],
  },
  setup: ['objects', 'access', 'people', 'company', 'about'],
  setupRoutes: () => Promise.resolve([]),
  parts: { setup: () => import('./setup') },
};

const channel = () => import('./channel').then(m => m.Channel);
const routes: Routes = [
  { path: '', title: () => 'Radio', pathMatch: 'full', loadComponent: () => import('./channel').then(m => m.Nobody), data: { fills: true } },
  { path: 'radio/:id', title: () => 'Radio', loadComponent: channel, data: { fills: true } },
  { path: 'settings', title: () => 'My settings', loadComponent: () => import('./channel').then(m => m.Settings) },
  { path: 'tides', title: () => 'Tides', loadComponent: () => import('./tides').then(m => m.Tides), data: { fills: true } },
];

bootstrapApplication(Rail, configure(harbor, routes)).catch(err => console.error(err));
