-- Of the mail a person's mailbox has with people the CRM doesn't know, only what is to or from one of these is kept:
-- ["ada@pine.example", "*@pine.example"]. NULL: all of it.
ALTER TABLE mailbox ADD COLUMN strangers TEXT;
