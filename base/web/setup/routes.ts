import { Component, ViewEncapsulation, effect, inject, untracked } from '@angular/core';
import { Router, RouterOutlet, Routes } from '@angular/router';
import { Api } from '../api';
import { t } from '../i18n';
import { Toasts } from '../../ui';

/**
 * Setup's pages, each behind this frame, which brings Setup's styles once for all of them.
 * While the catalog loads the page draws its own shape; Setup is an Admin's, so anyone else
 * is then taken home and told why.
 */
@Component({ selector: 'app-setup-frame', styleUrls: ['./setup.css', '../flows/flows.css'], encapsulation: ViewEncapsulation.None, imports: [RouterOutlet], template: `@if (api.admin() !== false) {<router-outlet />}` })
export class SetupFrame {
  protected readonly api = inject(Api);
  constructor() {
    const router = inject(Router), toasts = inject(Toasts);
    effect(() => {
      if (this.api.admin() !== false) return;
      untracked(() => {
        toasts.show(t('setup.admins_only', 'Setup is for an Admin. Ask yours to change what you need.'));
        router.navigateByUrl('/');
      });
    });
  }
}

export const setupRoutes = (own: Routes): Routes => [
  {
    path: '',
    component: SetupFrame,
    children: [
      ...own,
      { path: '', title: () => t('shell.setup', 'Setup'), loadComponent: () => import('./setup').then(m => m.Setup) },
      { path: 'objects', title: () => t('setup.page.objects', 'Object Manager'), loadComponent: () => import('./objects').then(m => m.SetupObjects) },
      { path: 'objects/:object', title: () => t('setup.page.objects', 'Object Manager'), loadComponent: () => import('./objects').then(m => m.SetupObjects) },
      { path: 'flows', title: () => t('setup.page.flows', 'Flows'), loadComponent: () => import('../flows/flows').then(m => m.SetupFlows) },
      { path: 'flows/work', title: () => t('setup.page.work', 'Work'), loadComponent: () => import('../flows/flows').then(m => m.SetupWork) },
      { path: 'flows/webhooks', redirectTo: 'api' },
      { path: 'flows/:id', title: () => t('setup.page.flow', 'Flow'), loadComponent: () => import('../flows/flow').then(m => m.SetupFlow) },
      { path: 'work', redirectTo: 'flows/work' },
      { path: 'approvals', redirectTo: () => inject(Router).parseUrl('/setup/flows?only=approvals') },
      { path: 'webhooks', redirectTo: 'api' },
      { path: 'api', title: () => t('setup.page.api', 'API and webhooks'), loadComponent: () => import('./outside').then(m => m.SetupOut) },
      { path: 'api/in', title: () => t('setup.page.api', 'API and webhooks'), loadComponent: () => import('./outside').then(m => m.SetupIn) },
      { path: 'api/keys', title: () => t('setup.page.api', 'API and webhooks'), loadComponent: () => import('./outside').then(m => m.SetupKeys) },
      { path: 'pipelines', title: () => t('setup.page.pipelines', 'Pipelines'), loadComponent: () => import('./pipelines').then(m => m.SetupPipelines) },
      { path: 'people', title: () => t('setup.page.people', 'People'), loadComponent: () => import('./people').then(m => m.SetupPeople) },
      { path: 'people/:id', title: () => t('setup.page.people', 'People'), loadComponent: () => import('./people').then(m => m.SetupPerson) },
      { path: 'access', title: () => t('setup.page.access', 'Access'), loadComponent: () => import('./access').then(m => m.SetupAccess) },
      { path: 'company', title: () => t('setup.page.company', 'Company'), loadComponent: () => import('./company').then(m => m.SetupCompany) },
      { path: 'storage', title: () => t('setup.page.storage', 'Storage'), loadComponent: () => import('./storage').then(m => m.SetupStorage) },
      { path: 'audit', title: () => t('setup.page.audit', 'Audit trail'), loadComponent: () => import('./audit').then(m => m.SetupAudit) },
      { path: 'duplicates', title: () => t('setup.page.duplicates', 'Duplicate rules'), loadComponent: () => import('../same/setup').then(m => m.SetupSame) },
      { path: 'forms', title: () => t('setup.page.forms', 'Forms'), loadComponent: () => import('./forms').then(m => m.SetupForms) },
      { path: 'agent', title: () => t('setup.page.agent', 'Bring your agent'), loadComponent: () => import('../agent/setup').then(m => m.SetupAgent) },
      { path: 'import', title: () => t('setup.page.import', 'Import'), loadComponent: () => import('../import/import').then(m => m.SetupImport) },
      { path: 'import/from/:from', title: () => t('setup.page.import', 'Import'), loadComponent: () => import('../import/pull').then(m => m.SetupPull) },
      { path: 'import/:id', title: () => t('setup.page.import', 'Import'), loadComponent: () => import('../import/move').then(m => m.SetupMove) },
      { path: 'export', title: () => t('setup.page.export', 'Export'), loadComponent: () => import('../import/export').then(m => m.SetupExport) },
      { path: 'bin', title: () => t('route.bin', 'Recycle Bin'), loadComponent: () => import('./removed').then(m => m.SetupRemoved) },
      { path: 'removed', redirectTo: 'bin' },
      { path: 'about', title: () => t('setup.page.about', 'About'), loadComponent: () => import('./about').then(m => m.SetupAbout) },
    ],
  },
];
