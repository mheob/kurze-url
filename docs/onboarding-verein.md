# Onboarding a new Verein

The steps for adding a Verein to the shared instance, in order. In the code and in the app's URLs, a Verein is a `team`.

**Maintainer** is whoever operates the instance. **Verein** is a person acting for the association.

## Before you start

- [ ] The AVV (Auftragsverarbeitungsvertrag) text, the Impressum and the Datenschutzerklärung exist and have had legal review. Without them, do not onboard a real Verein. See [planning doc 08](planning/08-legal-and-compliance.md).
- [ ] Your Supabase user ID is in `MAINTAINER_USER_IDS` on the `kurze-url-api` Vercel project. Without it, the app does not let you create a team.
- [ ] You have these from the Verein:
  - its name, as it should appear in the app
  - the email address of the person who will own the team, and of anyone else to invite, with a role for each
  - the hostname for short links, if it wants its own (for example `links.verein.de`)

## 1. Sign the AVV (Maintainer and Verein)

- [ ] The Verein's board signs the AVV, on paper or by email.
- [ ] You keep the signed copy. The application records nothing about it.

Do not create the team before this is done.

## 2. Create the team (Maintainer)

- [ ] Sign in at <https://kurze-url.app> and choose **Create team** (`/new-team`).
- [ ] Enter the name and the slug. The slug is used in the app's URLs and **cannot be changed later**: 3 to 40 characters, lowercase letters, digits and hyphens, not starting or ending with a hyphen. For example `sv-gruenwald`.

You are now the team's first owner.

## 3. Invite the Verein's people (Maintainer)

- [ ] In the team, open **People** and add the responsible person with the role **Owner**. Only an owner can grant this role.
- [ ] Add the others, or leave that to the new owner.

| Role   | Meant for                                   |
| ------ | ------------------------------------------- |
| Owner  | The person responsible for the team         |
| Admin  | Managing people and domains                 |
| Editor | Creating and editing links                  |
| Viewer | Looking at links and statistics, no changes |

An address without an account gets an invitation email. An address that already has an account is added **without any notification**, so tell that person yourself.

- [ ] Ask the Verein's owner to sign in at <https://kurze-url.app> with exactly the invited address. Sign-in is a link sent by email; there is no password.
- [ ] Confirm that they see the team.
- [ ] Decide whether you stay in the team. You can remove yourself once it has another owner.

If the Verein only uses the shared short domain `go.kurze-url.app`, onboarding ends here. Slugs on that domain are shared by all Vereine, first come, first served.

## 4. Set up a custom domain (optional)

Keep this order. If the Verein sets up DNS before you have added the hostname to Vercel, the check fails as "unreachable" although its DNS is correct.

The hostname must be a subdomain, such as `links.verein.de`. The bare domain (`verein.de`) is refused.

1. - [ ] **Verein** (owner or admin): open **Domains**, enter the hostname and choose **Add domain**. The app now shows a TXT record and a CNAME record.
2. - [ ] **Maintainer:** in Vercel, open the `kurze-url-api` project (not the web project) and add the hostname under **Settings → Domains**. Tell the Verein when this is done.
3. - [ ] **Verein:** create both records at its DNS provider, copying the values from the app:
   - TXT, name `_kurze-url-challenge.links.verein.de`
   - CNAME, name `links.verein.de`
4. - [ ] **Verein:** choose **Check now** next to the domain. DNS changes can take a few hours.
5. - [ ] **Verein:** create a test link on the new domain and open it.

| The app says | What to do |
| --- | --- |
| The TXT record is not visible yet | Wait, then check again. If it stays, check the record name. |
| A TXT record exists but its value differs | Copy the value from the app again. |
| The hostname does not reach us yet | Check that step 2 is done, then that the CNAME is correct. |
| Another team verified this hostname first | Find out who controls the hostname. This claim cannot be verified any more. |

More on hostnames and why the order matters: [docs/agents/domains.md](agents/domains.md).
