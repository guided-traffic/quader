# Objects a pipeline manages

What the line "Managed by" on a project, a member, a repository, a policy or the theme means, and what a change there does.

```mermaid
flowchart LR
  accTitle: Where the line Managed by comes from and where it ends
  accDescr: The Terraform provider writes an object from the token of a pipeline that provisions the installation; the object then shows Managed by with that pipeline and the time. A person's change keeps the line; a change that takes access away asks first. Stopping the pipeline's provisioning removes every line it left.
  T["Terraform run of the pipeline"] -->|"writes"| O["Object shows Managed by"]
  P["Change in the screen"] -->|"keeps access"| O
  P -->|"takes access away"| C{"Confirmation names the pipeline"}
  C -->|"confirmed"| O
  S["Stop the pipeline provisioning the installation"] -->|"removes the line"| O
```

## The line

A pipeline that provisions the installation runs the Terraform provider with its CI token. What the provider creates or changes with
that token shows one line on its page: **Managed by** `<name>` · its next run undoes a change made here · last written 3 hours ago.
The name opens the card with the whole principal `ci:<issuer>/provisioning:<name>` and a copy button, here and in a confirmation. A
member's row shows the pipeline and the time.

An object the pipeline imported, or one its code declares the way it already is, gets the line too: the next plan shows
`managed_by_pipeline` as a change, and the apply sets it. CI mappings show the line as well; the installation's theme shows it under
**Admin area › Settings › General › Theme**.

Only the provider's writes from such a token set the line. A person, a script with another token or the same token without the
provider leave it as it is.

## A change in the screen

| Act | What happens |
|---|---|
| A change that keeps access: a description, a wider role, an added grant, the installation's theme | Saved as always; the line stays |
| Remove a member or lower its role | A confirmation names the pipeline first |
| Lower a project's or a repository's visibility | A confirmation names the pipeline first |
| Delete or narrow a policy or a CI mapping, disable a mapping | A confirmation names the pipeline first |
| Stop the pipeline provisioning the installation | Every line it left goes with it |

The pipeline's next run writes back what its code declares. To keep a change, change the pipeline's code too.

## What the line is not

It locks nothing and grants nothing: who may change the object is decided by the roles and policies alone. An administrator chooses a
pipeline that provisions the installation through the [management API](../reference/api.md) (`PUT
/api/v1/ci/issuers/{issuer}/provisioning/{name}`); its CI system is set up in [CI systems](ci-systems.md).
