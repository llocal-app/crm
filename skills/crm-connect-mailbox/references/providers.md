# Where each provider makes a password for an app

Written 2026-12-23 from what is known of the providers' help pages. Nobody has walked these with this CRM yet, so
trust the screen over it. The person signs in and presses; you never see the password.

| Provider | Where | What must be so first |
|---|---|---|
| Gmail | `https://myaccount.google.com/apppasswords` | 2-Step Verification is on. An account that signs in with security keys alone, or in Advanced Protection, can't make one |
| iCloud Mail | `https://account.apple.com/account/manage`, App-Specific Passwords | Two-factor authentication is on |
| Yahoo, AOL | the account's Security page, app password | |
| Fastmail | Settings, Privacy & Security, app passwords | A plan with IMAP |
| Zoho Mail | Zoho Accounts, Security, app passwords; IMAP switched on in Mail's settings | A plan with IMAP. Outside the US the servers end as the account's address does: `imappro.zoho.eu` |
| A host of one's own | its control panel's mail page, which also names its servers | The mailbox's ordinary password, over TLS on ports 993 and 465 or 587 |
| Outlook.com, Hotmail | none: Microsoft takes no password | |

## Amazon SES, for an address at a domain of one's own

| Goal | Where |
|---|---|
| The domain may send | SES, Identities: the domain is verified, and the account is out of the sandbox |
| A key for one address | SES, SMTP settings, Create SMTP credentials: it makes an IAM user. In IAM, limit that user's policy to `ses:SendRawEmail` with the condition `ses:FromAddress` equal to the address |
| The server | `email-smtp.<region>.amazonaws.com:587` |

The user name is not the address: it goes in its own box.
