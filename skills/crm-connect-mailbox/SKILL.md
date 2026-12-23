---
name: crm-connect-mailbox
description: Connect any mailbox to llocal CRM with its address and a password (Gmail with an app password, iCloud, Yahoo, Fastmail, Zoho or a host of one's own, by IMAP and SMTP), and have it write as an address at one's own domain through a sending server such as Amazon SES. The person makes and pastes every password; the agent never sees one. Use when asked to connect a mailbox by IMAP, with an app password, at any provider but Google Workspace or Microsoft 365.
license: MIT
metadata:
  crm-version: "0.11.0"
  checked: "2026-12-23"
---

# Connect a mailbox with a password

Written for llocal CRM 0.11.0. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file) and keep its rules.

**The password.** You never ask for it, read it, type it or look at the screen while it shows. Open
the provider's page that makes it and the CRM page it goes into in two tabs, scrolled to the right
place. The person makes it, copies it and pastes it. If they send it to you, don't repeat it or use
it: tell them to end it at the provider and make another.

## Say first

- The password opens the whole mailbox. The CRM only reads it and sends from it, but the password
  itself could do more, until it is ended at the provider.
- One person with a gmail.com address has a narrower road: Google's Personal type, which lets the CRM
  read and send and nothing else, and brings the calendar (`crm-connect-google`). Let them choose.
- It brings mail alone, no calendar.
- Google Workspace and Microsoft 365 sign in on their own page: `crm-connect-google`,
  `crm-connect-microsoft`. Outlook.com takes no password.

## Connect

1. Open `<crm>/connections` (a support mailbox: `<crm>/setup/connections`, Support inbox, as an Admin).
   With other systems set up, press **With a password**. Not there: an Admin has switched mailboxes by
   password off, or the CRM has no key yet (`connection_status`: `passwords`, `sealing`).
2. Type the address and press **Next**. The CRM finds its servers, or says which road it takes instead.
   For a host it doesn't know it tries the usual names. Asked for the incoming and outgoing server, find them in the
   provider's own help (`references/providers.md`). Reading is on port 993, sending on 465 or, written after the name,
   587: `smtp.example.com:587`. No other port is taken.
3. Open the provider's page with the button there, or as `references/providers.md` says. Most make an **app password**, and only once two-step
   sign-in is on: that is the person's to turn on. The person names it for the CRM, copies it and pastes it.
4. The person presses **Connect**. Nothing is kept until both servers took it.

**Refused.** The CRM tries a password once. Have the person look for the usual causes before another: their
ordinary password in place of an app password, or IMAP switched off in the provider's settings. After a server
refused five of one person's in an hour the CRM asks it no more for the rest of it, and a provider that says there were too many is left
alone for 15 minutes, so that it doesn't shut the CRM out.

**An address that was someone else's here**, connected or not, is refused. An Admin may pass on one that nobody has
any more.

**Forwarded.** Mail at a domain on Cloudflare's Email Routing goes on to another mailbox. Connect that one,
then add the address to it.

## Write as an address of one's own

On the mailbox's card, beside **Writes as**, press **Address**: the address, and the name on it. If the
mailbox's own server may send as it, that is all. Gmail takes any and puts the mailbox's own address in place of one it
doesn't know, so first have the person add it in Gmail's settings, Accounts, **Send mail as**; the CRM looks at the first
letter and stops using an address Gmail replaced. Otherwise tick **It sends through a server of its own**. For
Amazon SES the person makes SMTP credentials that may send as this one address alone, and pastes them; the
server is `email-smtp.<region>.amazonaws.com:587`. New mail then goes from it, and an answer from the address
that was written to.

## Check and undo

`connection_status` says `connected` and when mail was last read. Have the person write one mail to
themselves from a record and see it arrive. Undo: **Disconnect** on the card, which deletes the password, then
end it at the provider: until then a restored backup of the CRM would bring it back.

## End with its page

Give the person `<crm>/connections` as a link, and open it in the browser you drive, if you drive one: the
mailbox's card says **Working**.
