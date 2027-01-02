# Ask the assistant

Ask about Quader and your projects, and let the assistant open a page or fill in a form that you check and save.

![The assistant's panel beside the form of a new npm repository: a question, the form filled in, and the answer](../shots/assistant-panel.light.webp)

- **Who:** the users and visitors an administrator lets in ([Assistant](../administer/assistant.md))
- **Where:** **Assistant** in the top bar opens the panel beside the page; without it, the assistant is off or not for you

## What it does

| You ask | The assistant |
|---|---|
| How something works, such as pointing npm at a repository | Answers, with the commands and links to the pages |
| About the page you are on: "what is this repository?", "why is this empty?" | Knows the page and the pages you opened since your last question, and reads what it needs |
| What your projects and repositories hold | Reads them with your own rights: what you cannot read, it cannot read either |
| To go somewhere | Opens the page and says which one it opened |
| To create a repository or a project | Fills in the form of a new repository, or the dialog of a new project, and leaves it to you |
| To change a repository, a project, a package, your tokens or your profile | Opens the page or the dialog and fills in its fields, such as a repository's settings, a version's deprecation or a project's members, and leaves it to you |
| To change a setting of the administration area | Fills in the settings, a limit, a user, a group, a Bastion, an upstream registry, a cleanup rule or an exposure rule, and leaves the save to you; a button that acts at once, without a question, it names for you to press |
| To set up CI, a service account or a policy, or to triage a finding | Fills in the CI issuer, delegation and mapping forms, a service account, a policy, the triage of a finding, and the release or block of a signature, and leaves it to you |

It never saves. A field the assistant filled in carries the line **Filled by the assistant** and a mark at its side until you change
the field or save the form. Check each one, then save with the form's own button. A dialog that only confirms, such as deleting a
repository, it opens for you to confirm. Some fields it never fills, and it tells you what to enter: a password, a token or a key,
a file to upload, and a person or a repository you pick by its search where the form offers no list. A visitor's assistant answers
and opens pages, but prepares nothing that needs a sign-in, such as a new repository.

## The panel

| Part | What it does |
|---|---|
| **Your question** | Enter sends, Shift+Enter starts a new line |
| **Stop** | Ends the answer that is coming |
| **New conversation** | Clears the conversation and starts again |
| A link in an answer | A page of Quader opens in place; a link to another site shows its whole address and opens in a new tab |
| The close button, or Esc | Closes the panel; the conversation stays |

While the answer comes, the panel shows what it waits for: the answer, a look-up in Quader, or a page being opened and filled in.

## What is kept, and where it goes

- The conversation stays in this browser, for your user only, until you sign out, your session ends or you start a new one. Quader
  keeps none of it. A session that ends while Quader is not open leaves it in the browser until Quader is next opened there: on a
  shared computer, sign out when you are done. A visitor's conversation stays on the page only, until it is reloaded or closed.
- Your questions, the page you are on, the titles of the pages you opened since your last question and what the assistant reads for
  you go to the language model service your administrator set up. The panel does not name it. Values of secret fields, such as
  passwords and tokens, are not sent.

## Limits

Each user has a number of questions and tokens a day. At the limit the panel says when it returns: at midnight UTC. One question is
answered at a time: a question from another tab is refused until the first has its answer. A question that needs very much reading is
answered from what the assistant read up to a fixed amount; ask more narrowly for the rest. In a very long conversation the assistant
reads only the later part; a line in the panel shows where it begins. When the assistant is switched off, the panel
says so, with a link to its settings for an administrator.
