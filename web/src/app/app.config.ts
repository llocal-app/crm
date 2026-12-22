import { routes } from './app.routes';
import { configure } from './base/config';
import { crm } from './crm/manifest';

export const appConfig = configure(crm, routes);
