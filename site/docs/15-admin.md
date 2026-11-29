# The admin screen

What an admin sees of the system: the app at a glance, what the Worker is bound to, and what its databases hold. It is one of charter's [screens](13-screens-and-themes.md), for an app that has [people who sign in](14-sign-in.md).

```sh
go tool charter add screen:admin
```

```go
admin screens.Admin `route:"/admin Admin"`
```

```gsx
<screens.AdminLink/>
```

The link goes in your header. It is there for whoever may open the pages, and for no one else. The pages need the scope that manages people (`admin`): nobody is sent to sign in, and someone signed in without it gets a 403, by the same rule as every other page.

## The pages

| Page | Shows |
|---|---|
| Overview | The app's name; the charter and Go versions it was built with, and its own commit; how many people there are of each role; the invitations that still wait, each with a button that cancels it; the app's own facts |
| People | The [people page](14-sign-in.md#the-first-admin-and-inviting-people): roles, invitations, removing a person |
| System | Each binding the Worker has, and what kind it is; its variables and secrets, by name, with whether each is set |
| Database | Each database's tables with how many rows they have, and the migrations that ran |
| Messages | Whether the app writes to people (and from which address), draws its pages as PDFs, and sends a page with a message, with why not when it cannot; a page tried as a PDF, or sent to the admin themselves; the last messages the app wrote, each with what it was and how it ended |

### Messages

What an app writes to people and its pages as documents are done out of sight, a message's page by a queue ([a page as a PDF, and as a message](04-pages.md#a-page-as-a-pdf-and-as-a-message)). This page is where that is seen.

| Part | What it answers |
|---|---|
| Whether it can | Each of the three is optional and missing one says nothing by itself: an app under `workers.dev` has no address to write from, one without a `browser` binding draws nothing, one without the queue sends a message's words. Here each says yes, or no and why |
| Try a page | The path of a page of the app: `PDF` is that page as a PDF, drawn as you; "Send it to me" sends it as what a message shows, to the address you get back in by. How a letter you are writing is looked at in a mail program, and what "I never got it" is checked with |
| Sent | The last hundred messages, newest first: its subject, whom it went to, what it was (words, a page, a PDF) and how it ended (waiting for its page, sent, sent as words because its page could not be drawn, not sent), with what went wrong when something did |

A message's words are never kept, nor the link in it, and of whom it went to only the first letter and the domain (`g…@example.org`): the page is one other people look at over your shoulder. The last 500 are kept, in the table `messages`, which `add screen:sign-in` writes with the others.

Each page asks only for what it shows. Nothing here changes anything, but an invitation that is cancelled.

**It is what the Worker really has.** The bindings are read from the Worker's own environment as it runs, not from `wrangler.jsonc`: what is listed is what is bound. A database, a KV namespace and a bucket have a Check button, which asks one small thing (a `SELECT 1`, a key that is not there) and says whether it answered and how fast. It asks when you press it, never when the page loads.

**A value is never shown.** A variable and a secret are listed by name, with "set" or "not set". An invitation is listed by what it is to and when it ends, never by its code, which is the invitation.

## The app's own facts

What an admin wants to know of your app goes on the overview, as lines you name:

```go
(&app.App{
	Facts: []app.Fact{
		{Label: locales.FactsNotes, Value: func(ctx context.Context) (any, error) {
			report, err := api.Report(ctx)
			return report.Notes, err
		}},
	},
}).Run()
```

Each is asked when the page is. A number is written as the reader's language writes one, a `time.Time` as a date, anything else as it prints.

## From a program

The pages are functions of `api.Auth`, which check the caller as the pages do: `auth.Overview(r)`, `auth.System(r)`, `auth.Probe(r, binding)`, `auth.Databases(r)`, `auth.Messages(r)`, `auth.CancelInvitation(r, id)`. Their answers are plain values with JSON names, so an operation of your contract can give a program the same thing a page gives a person.

## What it does not do

- **Logs and errors.** A Worker keeps none itself: `go tool charter run logs` follows them live.
- **Anything on Cloudflare.** Deleting a resource and changing a secret are commands ([deploying](10-deploy.md)), each asked twice.
