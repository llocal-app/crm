import { Routes } from '@angular/router';
import { t } from './base/i18n';
import { list } from './base/routes';

export const routes: Routes = [
  { path: '', title: () => t('route.home', 'Home'), loadComponent: () => import('./home').then(m => m.Home) },
  { path: 'o/case', title: () => t('route.cases', 'Cases'), loadComponent: () => import('./desk').then(m => m.Desk) },
  { path: 'o/case/views', loadComponent: list, data: { object: 'case' } },
  { path: 'o/case/:id', loadComponent: () => import('./case').then(m => m.CasePage) },
  { path: 'o/article', title: () => t('route.knowledge', 'Knowledge'), loadComponent: () => import('./knowledge').then(m => m.Knowledge) },
  { path: 'o/article/:id', loadComponent: () => import('./article').then(m => m.ArticlePage) },
  { path: 'forecast', title: () => t('route.forecast', 'Forecast'), loadComponent: () => import('./forecast').then(m => m.ForecastPage) },
  { path: 'tasks', title: () => t('route.tasks', 'Tasks'), loadComponent: () => import('./tasks').then(m => m.Tasks) },
  { path: 'calendar', title: () => t('route.calendar', 'Calendar'), loadComponent: () => import('./calendar').then(m => m.Calendar) },
  { path: 'company-data', title: () => t('route.company_data', 'Company data'), loadComponent: () => import('./company-data').then(m => m.CompanyData) },
  { path: 'company-data/:id', title: () => t('route.company_data', 'Company data'), loadComponent: () => import('./company-data').then(m => m.CompanyData) },
  { path: 'connections', title: () => t('route.mailbox', 'My mailbox'), loadComponent: () => import('./connections').then(m => m.Connections) },
  { path: 'joined', title: () => t('setup.page.connections', 'Connections'), loadComponent: () => import('./connections').then(m => m.Joined) },
  { path: 'unfiled', title: () => t('route.unfiled', 'From outside'), loadComponent: () => import('./unfiled').then(m => m.Unfiled) },
  { path: 'saved-replies', loadComponent: () => import('./saved-replies').then(m => m.SavedReplies) },
  { path: 'templates', title: () => t('route.templates', 'Templates'), loadComponent: () => import('./templates').then(m => m.Templates) },
  { path: 'prospecting', title: () => t('route.prospecting', 'Prospecting'), loadComponent: () => import('./prospecting').then(m => m.Prospecting) },
  { path: 'sequences', title: () => t('route.sequences', 'Sequences'), loadComponent: () => import('./sequences').then(m => m.Sequences) },
  { path: 'booking', title: () => t('route.booking', 'Booking pages'), loadComponent: () => import('./booking').then(m => m.Booking) },
];
