import { Routes } from '@angular/router';

// Each screen: its path and its file. None is written for one object: a list, a board and a
// record page serve whatever the catalog describes, named in the address.
export const routes: Routes = [
  { path: '', title: 'Home', loadComponent: () => import('./home').then(m => m.Home) },
  // The support desk has screens of its own: the queue, a case, knowledge.
  { path: 'o/case', title: 'Cases', loadComponent: () => import('./desk').then(m => m.Desk) },
  // Views of one's own over cases: the list every object has, its filters, columns, sort and Save as new.
  { path: 'o/case/views', loadComponent: () => import('./base/list/list').then(m => m.List), data: { object: 'case' } },
  { path: 'o/case/:id', loadComponent: () => import('./case').then(m => m.CasePage) },
  { path: 'o/article', title: 'Knowledge', loadComponent: () => import('./knowledge').then(m => m.Knowledge) },
  { path: 'o/article/:id', loadComponent: () => import('./article').then(m => m.ArticlePage) },
  { path: 'o/:object', loadComponent: () => import('./base/list/list').then(m => m.List) },
  { path: 'o/:object/:id', loadComponent: () => import('./base/record/record').then(m => m.RecordPage) },
  { path: 'forecast', title: 'Forecast', loadComponent: () => import('./forecast').then(m => m.ForecastPage) },
  { path: 'tasks', title: 'Tasks', loadComponent: () => import('./tasks').then(m => m.Tasks) },
  { path: 'calendar', title: 'Calendar', loadComponent: () => import('./calendar').then(m => m.Calendar) },
  { path: 'reports', title: 'Reports', loadComponent: () => import('./base/reports/reports').then(m => m.Reports) },
  { path: 'reports/:id', title: 'Report', loadComponent: () => import('./base/reports/report').then(m => m.ReportPage) },
  { path: 'dashboards', title: 'Dashboards', loadComponent: () => import('./base/reports/dashboards').then(m => m.Dashboards) },
  { path: 'dashboards/:id', title: 'Dashboards', loadComponent: () => import('./base/reports/dashboards').then(m => m.Dashboards) },
  { path: 'search', title: 'Search', loadComponent: () => import('./base/shell/search').then(m => m.Search) },
  { path: 'duplicates', title: 'Duplicates', loadComponent: () => import('./base/same/duplicates').then(m => m.Duplicates) },
  // What the person's own AI agent filled in, run by run, and one run's page, live while it works.
  { path: 'company-data', title: 'Company data', loadComponent: () => import('./company-data').then(m => m.CompanyData) },
  { path: 'company-data/:id', title: 'Company data', loadComponent: () => import('./company-data').then(m => m.CompanyData) },
  { path: 'bin', title: 'Recycle Bin', loadComponent: () => import('./base/shell/bin').then(m => m.Bin) },
  { path: 'connections', title: 'My mailbox', loadComponent: () => import('./connections').then(m => m.Connections) },
  { path: 'joined', title: 'Connections', loadComponent: () => import('./connections').then(m => m.Joined) },
  { path: 'unfiled', title: 'From outside', loadComponent: () => import('./unfiled').then(m => m.Unfiled) },
  { path: 'saved-replies', loadComponent: () => import('./saved-replies').then(m => m.SavedReplies) },
  { path: 'templates', title: 'Templates', loadComponent: () => import('./templates').then(m => m.Templates) },
  { path: 'prospecting', title: 'Prospecting', loadComponent: () => import('./prospecting').then(m => m.Prospecting) },
  { path: 'sequences', title: 'Sequences', loadComponent: () => import('./sequences').then(m => m.Sequences) },
  { path: 'booking', title: 'Booking pages', loadComponent: () => import('./booking').then(m => m.Booking) },
  { path: 'setup', loadChildren: () => import('./base/setup/routes').then(m => m.routes) },
  { path: '**', title: 'Not found', loadComponent: () => import('./base/setup/setup').then(m => m.Lost) },
];
