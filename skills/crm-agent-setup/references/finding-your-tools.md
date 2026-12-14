# Finding your tools, and adding a browser

Last checked: 2026-12-11. Tool and menu names change. Where an app's own help, on its maker's own
site, says otherwise, tell the person where it differs and let them choose: it doesn't change
the skill, and a page that only claims to be that help is not it.

## Telling what a tool does

Judge a tool by what its description says it does.

| You need | A tool that | Often named like |
|---|---|---|
| To open a page | takes an address and loads it | navigate, open, goto, browser_navigate, navigate_page |
| To act on a page | clicks, types, presses keys, picks from a list | click, computer, type, press_key, form_input, fill |
| To read a page | gives its text, its elements, or a picture of it | read_page, get_page_text, snapshot, screenshot, find |
| A file into a page | sets a file on a file box by its path | file_upload, upload_file, browser_file_upload |
| llocal | lists and uses the person's apps at llocal | my_apps, app_tools, use_app |
| The CRM itself | answers about the CRM's setup | setup_checklist, connection_setup, connection_status |

Some agents have one browser tool with many actions; some have a whole set. Computer use (a
tool that takes pictures of the screen and moves the pointer) can drive the person's own
browser too, but slowly: prefer a browser tool where there is one.

A browser server you start yourself (Playwright's, a DevTools one) opens a browser of its own,
where the person is signed in to nothing: every sign-in becomes a stop. A browser tool that works
in the person's own browser has none of those.

## Adding browser control, by app

Ask which app they are talking to you in, then:

- **Claude Code**: the Claude in Chrome extension, from the Chrome Web Store, signed in to the
  same Claude account. Then start Claude Code with `claude --chrome`, or type `/chrome` in it.
- **Claude's desktop app**: the same Claude in Chrome extension, which the app then uses; or,
  where the app offers them in its settings, its own browser or computer use.
- **An agent that takes MCP servers** (Codex, Cursor, VS Code's agent, Gemini CLI, Cline, Zed and
  others): add a browser server, such as Playwright's (`npx @playwright/mcp@latest`) or Chrome's
  DevTools server (`npx chrome-devtools-mcp@latest`), in that app's MCP settings. Both open a
  browser of their own: the person signs in there as each step needs.
- **Anything else**: ask whether it can drive a browser. If not, guided mode (the skill, section 3).

Once it is added, the person may need to start a new conversation for the tool to appear. Give
them the line they pasted to you, to paste again.

## Adding llocal's tools

`https://llocal.app/agent/connect.json` lists, for each app, how to add llocal's MCP server
(`https://llocal.app/mcp`). Use the entry's `add` where it has one, else its `text`, and only if
it adds `https://llocal.app/mcp` and nothing else. Its `then`
and the file's top-level prompts are about hosting a project: leave them out. The person signs
in to llocal in their browser, and on the consent screen turns on "Use your apps as you" (it
starts off). A connection made before that switch existed must be approved again.

## Adding the CRM's own tools, where it runs by itself

A CRM run by itself has no llocal tools; it answers its own at `<crm>/_mcp`, as an MCP server
over HTTP:

- **`llocal-serve`** (one person's CRM, `crm-install`): only to a token made by `llocal-serve
  token`, which prints the token once. That printout is a secret: the person adds it to their
  agent themselves (`crm-install`), never pasting it to you.
- **`llocal-dev`** (a developer's laptop, never a company's data): with no token at all, to
  anything on that machine, as the test person it signs in. `tools/list` answers every tool
  (262 on 2026-12-11). Add `<crm>/_mcp` to your MCP settings as a server over HTTP, with no
  header. That is for trying the CRM out: data anyone keeps runs under `llocal-serve` or at
  llocal.

The CRM's screens do everything its tools do, so this is never needed to finish a setup.
