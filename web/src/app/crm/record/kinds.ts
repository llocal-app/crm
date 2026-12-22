import { add } from '../../base/parts';
import { Account } from './account';
import { Deal } from './deal';
import { Lead } from './lead';
import { Meeting } from './meeting';
import { Contact } from './person';
import { Quote } from './quote';
import { Sold } from './sold';

add('record', '*', Sold);
add('record', 'lead', Lead);
add('record', 'contact', Contact);
add('record', 'account', Account);
add('record', 'opportunity', Deal);
add('record', 'quote', Quote);
add('record', 'event', Meeting);
