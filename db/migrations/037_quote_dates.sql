-- A quote is good from the day it is prepared: never until a day before it.
INSERT INTO _validation_rule (object_id, name, criteria, message, field_id) VALUES
  (14, 'Good until is on or after the day it is prepared', 'expiration_date < DATEVALUE(BLANKVALUE(CreatedDate, NOW()))', 'Good until can’t be before the day the quote is prepared.', 1406);
