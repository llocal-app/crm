import { Component, ViewEncapsulation, effect, inject, untracked } from '@angular/core';
import { Router, RouterOutlet, Routes } from '@angular/router';
import { Api } from './api';
import { Toasts } from './ui';

/**
 * Setup's pages, each behind this frame, which brings Setup's styles once for all of them.
 * While the catalog loads the page draws its own shape; Setup is an Admin's, so anyone else
 * is then taken home and told why.
 */
@Component({ selector: 'app-setup-frame', styleUrls: ['./crm/setup.css', './crm/flows.css'], encapsulation: ViewEncapsulation.None, imports: [RouterOutlet], template: `@if (api.admin() !== false) {<router-outlet />}` })
export class SetupFrame {
  protected readonly api = inject(Api);
  constructor() {
    const router = inject(Router), toasts = inject(Toasts);
    effect(() => {
      if (this.api.admin() !== false) return;
      untracked(() => {
        toasts.show('Setup is for an Admin. Ask yours to change what you need.');
        router.navigateByUrl('/');
      });
    });
  }
}

export const routes: Routes = [
  {
    path: '',
    component: SetupFrame,
    children: [
      { path: '', title: 'Setup', loadComponent: () => import('./setup').then(m => m.Setup) },
      { path: 'objects', title: 'Object Manager', loadComponent: () => import('./setup-objects').then(m => m.SetupObjects) },
      { path: 'objects/:object', title: 'Object Manager', loadComponent: () => import('./setup-objects').then(m => m.SetupObjects) },
      { path: 'flows', title: 'Flows', loadComponent: () => import('./setup-flows').then(m => m.SetupFlows) },
      { path: 'flows/work', title: 'Work', loadComponent: () => import('./setup-flows').then(m => m.SetupWork) },
      { path: 'flows/webhooks', redirectTo: 'api' },
      { path: 'flows/:id', title: 'Flow', loadComponent: () => import('./setup-flow').then(m => m.SetupFlow) },
      { path: 'work', redirectTo: 'flows/work' },
      { path: 'approvals', redirectTo: () => inject(Router).parseUrl('/setup/flows?only=approvals') },
      { path: 'webhooks', redirectTo: 'api' },
      { path: 'api', title: 'API and webhooks', loadComponent: () => import('./setup-outside').then(m => m.SetupOut) },
      { path: 'api/in', title: 'API and webhooks', loadComponent: () => import('./setup-outside').then(m => m.SetupIn) },
      { path: 'api/keys', title: 'API and webhooks', loadComponent: () => import('./setup-outside').then(m => m.SetupKeys) },
      { path: 'pipelines', title: 'Pipelines', loadComponent: () => import('./setup-pipelines').then(m => m.SetupPipelines) },
      { path: 'people', title: 'People', loadComponent: () => import('./setup-people').then(m => m.SetupPeople) },
      { path: 'people/:id', title: 'People', loadComponent: () => import('./setup-people').then(m => m.SetupPerson) },
      { path: 'access', title: 'Access', loadComponent: () => import('./setup-access').then(m => m.SetupAccess) },
      { path: 'company', title: 'Company', loadComponent: () => import('./setup-company').then(m => m.SetupCompany) },
      { path: 'storage', title: 'Storage', loadComponent: () => import('./setup-storage').then(m => m.SetupStorage) },
      { path: 'erase', title: 'Erase a person', loadComponent: () => import('./setup-erase').then(m => m.SetupErase) },
      { path: 'audit', title: 'Audit trail', loadComponent: () => import('./setup-audit').then(m => m.SetupAudit) },
      { path: 'scoring', title: 'Lead scoring', loadComponent: () => import('./setup-scoring').then(m => m.SetupScoring) },
      { path: 'duplicates', title: 'Duplicate rules', loadComponent: () => import('./setup-same').then(m => m.SetupSame) },
      { path: 'forms', title: 'Forms', loadComponent: () => import('./setup-forms').then(m => m.SetupForms) },
      { path: 'promises', title: 'Response times', loadComponent: () => import('./setup-support').then(m => m.SetupPromises) },
      { path: 'hours', title: 'Business hours', loadComponent: () => import('./setup-hours').then(m => m.SetupHours) },
      { path: 'mail', title: 'Support mail', loadComponent: () => import('./setup-support').then(m => m.SetupMail) },
      { path: 'skills', title: 'Skills', loadComponent: () => import('./setup-skills').then(m => m.SetupSkills) },
      { path: 'prospecting', title: 'Prospecting', loadComponent: () => import('./setup-prospecting').then(m => m.SetupProspecting) },
      { path: 'agent', title: 'Bring your agent', loadComponent: () => import('./setup-agent').then(m => m.SetupAgent) },
      { path: 'connections', title: 'Connections', loadComponent: () => import('./connections').then(m => m.SetupConnections) },
      { path: 'alerts', title: 'Alert log', loadComponent: () => import('./slack').then(m => m.SetupAlerts) },
      { path: 'capture', title: 'Activity capture', loadComponent: () => import('./setup-capture').then(m => m.SetupCapture) },
      { path: 'import', title: 'Import', loadComponent: () => import('./setup-import').then(m => m.SetupImport) },
      { path: 'import/from/:from', title: 'Import', loadComponent: () => import('./setup-pull').then(m => m.SetupPull) },
      { path: 'import/:id/rebuild', title: 'To rebuild', loadComponent: () => import('./setup-rebuild').then(m => m.SetupRebuild) },
      { path: 'import/:id', title: 'Import', loadComponent: () => import('./setup-move').then(m => m.SetupMove) },
      { path: 'export', title: 'Export', loadComponent: () => import('./setup-export').then(m => m.SetupExport) },
      { path: 'bin', title: 'Recycle Bin', loadComponent: () => import('./setup-removed').then(m => m.SetupRemoved) },
      { path: 'removed', redirectTo: 'bin' },
      { path: 'about', title: 'About', loadComponent: () => import('./setup-about').then(m => m.SetupAbout) },
    ],
  },
];
