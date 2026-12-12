-- Slack in and out. In: each conversation the company's app is in, read by the tick a slice at a
-- time from where it got to; a channel shared with another company is its account's by its
-- outside members' email domains, any channel an Admin's pick. Each message read is kept beside
-- its item, so an edit and a delete reach it. Out: every alert posted, whether Slack took it.

CREATE TABLE slack_channel (
  id          TEXT PRIMARY KEY,               -- Slack's own id: C.., G..
  kind        TEXT NOT NULL CHECK (kind IN ('shared', 'internal', 'mpim')),   -- shared with another company, the company's own, a group message
  name        TEXT NOT NULL DEFAULT '',
  is_private  INTEGER NOT NULL DEFAULT 0 CHECK (is_private IN (0, 1)),
  is_member   INTEGER NOT NULL DEFAULT 0 CHECK (is_member IN (0, 1)),   -- the app is in it: only then can it read or post to a private one
  outside     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(outside)),   -- JSON: the outside members' addresses, as last checked
  account_id  INTEGER REFERENCES account(id) ON DELETE SET NULL,
  reason      TEXT CHECK (reason IN ('domain', 'put', 'off')),   -- domain: its outside members'; put: an Admin's pick; off: an Admin said never read it
  tied_by     INTEGER REFERENCES _user(id),
  user_id     INTEGER REFERENCES _user(id),   -- whose list a stranger's first message waits on; a group message's person here
  read_to     TEXT NOT NULL DEFAULT '',       -- Slack's ts of the newest message a whole pass read
  pass_from   TEXT NOT NULL DEFAULT '',       -- the pass under way reads from this ts ..
  pass_to     TEXT NOT NULL DEFAULT '',       -- .. to this one
  place       TEXT NOT NULL DEFAULT '',       -- Slack's cursor inside the pass
  pass        INTEGER NOT NULL DEFAULT 0,     -- the passes begun: what each message was last seen in
  recheck     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(recheck)),   -- JSON: threads an event named, read again at the next slice
  error       TEXT NOT NULL DEFAULT '',
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  checked_at  TEXT CHECK (checked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', checked_at)),   -- its members, last asked
  seen_at     TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))   -- last listed by Slack
) STRICT, WITHOUT ROWID;
CREATE INDEX slack_channel_account ON slack_channel (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX slack_channel_tied ON slack_channel (tied_by) WHERE tied_by IS NOT NULL;
CREATE INDEX slack_channel_user ON slack_channel (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE slack_message (
  item_id     INTEGER PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
  channel_id  TEXT NOT NULL REFERENCES slack_channel(id),
  ts          TEXT NOT NULL,                  -- Slack's: '1733829000.000100'
  thread_ts   TEXT NOT NULL,                  -- its thread's first message; its own ts when it starts one
  replies     TEXT NOT NULL DEFAULT '',       -- a thread's first: its reply count and latest reply as last read
  pass        INTEGER NOT NULL
) STRICT;
CREATE INDEX slack_message_channel ON slack_message (channel_id, ts);

CREATE TABLE slack_alert (
  id         INTEGER PRIMARY KEY,
  record_id  INTEGER REFERENCES record(id) ON DELETE SET NULL,
  flow_id    INTEGER REFERENCES flow(id) ON DELETE SET NULL,
  sent_by    INTEGER REFERENCES _user(id),    -- who posted it by hand or through their agent; NULL: a flow
  through    TEXT,                            -- the AI connection it came through, if one
  sent_to    TEXT NOT NULL,                   -- the channel's id, or the person's in Slack
  sent_to_name TEXT NOT NULL DEFAULT '',      -- #deals, or the colleague
  state      TEXT NOT NULL CHECK (state IN ('sent', 'failed', 'held')),   -- held: one was sent for the record within the flow's period
  error      TEXT NOT NULL DEFAULT '',        -- why Slack did not take it, in plain words
  ts         TEXT,                            -- Slack's ts for the message it took
  sent_at    TEXT NOT NULL CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at))
) STRICT;
CREATE INDEX slack_alert_sent ON slack_alert (sent_at);
CREATE INDEX slack_alert_once ON slack_alert (flow_id, record_id, sent_to, sent_at) WHERE flow_id IS NOT NULL;
CREATE INDEX slack_alert_record ON slack_alert (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX slack_alert_by ON slack_alert (sent_by) WHERE sent_by IS NOT NULL;

-- Ready-made alerts, switched off until a channel is chosen. A company that has a flow of the
-- name keeps its own.
INSERT INTO flow (name, object_id, template)
  SELECT CASE WHEN EXISTS (SELECT 1 FROM flow WHERE name = n.name) THEN n.name || ' (ready-made)' ELSE n.name END, o.id, n.template
  FROM (SELECT 'Deal won, in Slack' AS name, 'opportunity' AS object, 'slack_won' AS template
    UNION ALL SELECT 'Deal gone quiet, in Slack', 'opportunity', 'slack_quiet'
    UNION ALL SELECT 'Case near its promise, in Slack', 'case', 'slack_promise'
    UNION ALL SELECT 'New lead from a form, in Slack', 'lead', 'slack_form_lead'
    UNION ALL SELECT 'First word in a shared channel, in Slack', 'account', 'slack_first_word') n
  JOIN _object o ON o.name = n.object;
INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, runs, steps)
  SELECT f.id, 1, v.trigger_kind, v.detail, v.criteria, v.runs, v.steps FROM flow f JOIN (
    SELECT 'slack_won' AS template, 'changed' AS trigger_kind, '{}' AS detail, 'ISCHANGED(StageName) && IsWon' AS criteria, 'each' AS runs,
      '[{"do":"tell","slack":"","message":"Won: {{Name}}, {{Amount}}"}]' AS steps
    UNION ALL SELECT 'slack_quiet', 'date_near', '{"field":"last_activity_at","days":-14,"hour":9}', 'NOT(IsClosed)', 'each',
      '[{"do":"tell","slack":"","once_per":"week","message":"{{Name}} has been quiet for two weeks"}]'
    UNION ALL SELECT 'slack_promise', 'response_time', '{"warning":true}', '', 'each',
      '[{"do":"tell","slack":"","once_per":"hour","message":"Case {{CaseNumber}} is close to its promise: {{Subject}}"}]'
    UNION ALL SELECT 'slack_form_lead', 'made', '{}', 'ISPICKVAL(LeadSource, "Web")', 'each',
      '[{"do":"tell","slack":"","message":"New lead from a form: {{Name}}, {{Company}}"}]'
    UNION ALL SELECT 'slack_first_word', 'activity', '{"kinds":["chat_in"]}', '', 'once',
      '[{"do":"tell","slack":"","message":"{{Name}} wrote in their shared channel for the first time"}]'
  ) v ON v.template = f.template;
