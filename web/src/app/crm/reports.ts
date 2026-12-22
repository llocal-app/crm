import { t } from '../base/i18n';
import { add } from '../base/parts';
import '../base/reports/api';

add('report', '*', { boards: { sales: 'sales', service: 'support' } });
add('report', 'opportunity', { quota: 'amount' });
add('report', 'case', { hours: () => t('report.case_hours', 'Counted in business hours only, from when each case came in') });
