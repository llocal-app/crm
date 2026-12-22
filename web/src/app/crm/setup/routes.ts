import { Routes } from '@angular/router';
import { t } from '../../base/i18n';

export const routes: Routes = [
  { path: 'erase', title: () => t('setup.page.erase', 'Erase a person'), loadComponent: () => import('../../setup-erase').then(m => m.SetupErase) },
  { path: 'forms', title: () => t('setup.page.forms', 'Forms'), loadComponent: () => import('../../setup-forms').then(m => m.SetupForms) },
  { path: 'scoring', title: () => t('setup.page.scoring', 'Lead scoring'), loadComponent: () => import('../../setup-scoring').then(m => m.SetupScoring) },
  { path: 'promises', title: () => t('setup.page.promises', 'Response times'), loadComponent: () => import('../../setup-support').then(m => m.SetupPromises) },
  { path: 'hours', title: () => t('setup.page.hours', 'Business hours'), loadComponent: () => import('../../setup-hours').then(m => m.SetupHours) },
  { path: 'mail', title: () => t('setup.page.mail', 'Support mail'), loadComponent: () => import('../../setup-support').then(m => m.SetupMail) },
  { path: 'skills', title: () => t('setup.page.skills', 'Skills'), loadComponent: () => import('../../setup-skills').then(m => m.SetupSkills) },
  { path: 'prospecting', title: () => t('setup.page.prospecting', 'Prospecting'), loadComponent: () => import('../../setup-prospecting').then(m => m.SetupProspecting) },
  { path: 'connections', title: () => t('setup.page.connections', 'Connections'), loadComponent: () => import('../../connections').then(m => m.SetupConnections) },
  { path: 'alerts', title: () => t('setup.page.alerts', 'Alert log'), loadComponent: () => import('../../slack').then(m => m.SetupAlerts) },
  { path: 'capture', title: () => t('setup.page.capture', 'Activity capture'), loadComponent: () => import('../../setup-capture').then(m => m.SetupCapture) },
  { path: 'import/:id/rebuild', title: () => t('setup.page.rebuild', 'To rebuild'), loadComponent: () => import('../../setup-rebuild').then(m => m.SetupRebuild) },
];
