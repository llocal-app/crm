# Microsoft Entra: the click path

From the CRM's own Connections guide and Microsoft's documents read on 2026-12-06 (the CRM's
`docs/integrations/MICROSOFT.md` has the calls and pages); the permissions' ids read from Microsoft Graph's
permissions reference (learn.microsoft.com/en-us/graph/permissions-reference) on 2026-12-09. Not
yet run end to end in a real tenant by an agent.

| Goal | Where | What to press |
|---|---|---|
| The registration | `https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade` | New registration; Name; Accounts in this organizational directory only; Redirect URI: Web, the return address; Register |
| The two IDs | the app's Overview | Directory (tenant) ID, Application (client) ID |
| Permissions | API permissions | Add a permission; Microsoft Graph; Delegated permissions; tick each; Add permissions |
| Consent | API permissions | Grant admin consent for <organisation>; Yes |
| Certificate | Certificates & secrets | Certificates; Upload certificate; the file; Add |
| Redirect URI, later | Authentication | Web; the return address |

## The permissions, by id

All Microsoft Graph (`00000003-0000-0000-c000-000000000000`), all delegated (`Scope`). Graph's
reference says none of them needs admin consent by itself; a company whose settings limit what
people may consent to needs the admin's grant, which is why the skill asks for it.

| Permission | Id |
|---|---|
| openid | `37f7f235-527c-4136-accd-4a02d197296e` |
| email | `64a6cdd6-aab1-4aaf-94b8-3cc8405e90d0` |
| offline_access | `7427e0e9-2fba-42fe-b0c0-848c9e6a8182` |
| User.Read | `e1fe6dd8-ba31-4d61-89e7-88639da4683d` |
| Mail.ReadWrite | `024d486e-b451-40bb-833d-3e66d98c5c73` |
| Mail.Send | `e383f46e-2787-4529-855e-0e479a3ffac0` |
| Calendars.ReadWrite | `1ec239c2-d7c9-4623-a91a-a9775856bb36` |

`manifests/permissions.json` is the same, as Entra's manifest writes it under
`requiredResourceAccess`. A test in the CRM's repository holds it to the permissions the CRM asks
for.

The CRM gives the certificate as PEM (`crm-certificate.pem`). Which file types the portal's upload
takes isn't on Microsoft's pages; if it refuses PEM, tell the person.
