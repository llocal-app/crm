-- A sequence's task step says what kind of task it makes (a call to make, a mail to write by hand): a value of the task's Type.
ALTER TABLE sequence_step ADD COLUMN task_type TEXT;
