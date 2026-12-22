import type { Type } from '@angular/core';
import type { Routes } from '@angular/router';
import { t } from './i18n';
import { app } from './manifest';

const screen = (place: string, load: () => Promise<Type<unknown>>) => () => Promise.all([load(), app.parts[place]?.()]).then(([page]) => page);

export const list = screen('list', () => import('./list/list').then(m => m.List));

export const shared: Routes = [
  { path: 'o/:object', loadComponent: list },
  { path: 'o/:object/:id', loadComponent: screen('record', () => import('./record/record').then(m => m.RecordPage)) },
  { path: 'reports', title: () => t('route.reports', 'Reports'), loadComponent: () => import('./reports/reports').then(m => m.Reports) },
  { path: 'reports/:id', title: () => t('route.report', 'Report'), loadComponent: screen('report', () => import('./reports/report').then(m => m.ReportPage)) },
  { path: 'dashboards', title: () => t('route.dashboards', 'Dashboards'), loadComponent: screen('report', () => import('./reports/dashboards').then(m => m.Dashboards)) },
  { path: 'dashboards/:id', title: () => t('route.dashboards', 'Dashboards'), loadComponent: screen('report', () => import('./reports/dashboards').then(m => m.Dashboards)) },
  { path: 'search', title: () => t('route.search', 'Search'), loadComponent: screen('search', () => import('./shell/search').then(m => m.Search)) },
  { path: 'duplicates', title: () => t('route.duplicates', 'Duplicates'), loadComponent: screen('same', () => import('./same/duplicates').then(m => m.Duplicates)) },
  { path: 'bin', title: () => t('route.bin', 'Recycle Bin'), loadComponent: () => import('./shell/bin').then(m => m.Bin) },
  { path: 'setup', loadChildren: () => Promise.all([import('./setup/routes'), app.setupRoutes(), app.parts['setup']?.()]).then(([m, own]) => m.setupRoutes(own)) },
  { path: '**', title: () => t('route.lost', 'Not found'), loadComponent: () => import('./setup/setup').then(m => m.Lost) },
];
