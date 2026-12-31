# Assistant

Connect the web interface's assistant to a model you run or rent, choose who may use it, and see what each user used.

![Assistant settings: whether the assistant is on, the endpoint, the model, whether a key is stored, Test connection, who may use it and the advanced settings](../shots/assistant-settings.light.webp)

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` changes the setting after a recent sign-in and tests the endpoint
**Where:** **Admin area › Settings › Assistant**

The assistant is on once an endpoint and a model are set. Without them it is off, and the page says so. If Quader asks you to sign in
first, the form keeps your entries but the key.

| Field | Value of a new installation | What it does |
|---|---|---|
| **Endpoint** | empty | The base address of an OpenAI-compatible API, such as `https://models.example.com/v1`. `https://`, or plain `http://` to the machine itself (`localhost`, `127.0.0.1`, `::1`); no user, query or fragment. Empty switches the assistant off and removes the key |
| **Model** | empty | The model's name as the endpoint lists it |
| **API key** | none | Sent to the endpoint alone, as `Authorization: Bearer`. Quader seals it and never shows it again. Empty for an endpoint that asks for none |
| **Advanced › Documentation search** | empty | The address of the manual's search service; without it the assistant does not search the manual |
| **Advanced › Questions per user and day** | 200 | 1 to 100,000 |
| **Advanced › Tokens per user and day** | 2,000,000 | 1,000 to 1,000,000,000, what the model reads and writes for one user, as the endpoint reports it |
| **Advanced › Keep the usage for (days)** | 90 | 1 to 730. A nightly job removes older days |

**Test connection** tests what the form holds, with the key in the field or the stored one, before anything is saved. It shows each
stage as it is decided: passed, failed with its reason, skipped, or not reached after a failure. A failed stage folds its last request
and answer under **Technical details**; **Copy report** copies every stage as text for a support case. An endpoint with another
scheme, host or port asks for the key again: Quader does not send a key given for one address to another.

| Stage | Passes when |
|---|---|
| **Address** | The address is https, or http to the machine itself, and the outbound address policy allows the host; it names the outbound proxy taken |
| **DNS** | The name resolves; it names the addresses |
| **TCP** | A connection opens, directly or through the outbound proxy |
| **TLS** | The certificate is valid for the name and issued by a CA Quader trusts (the system's, or the installation's CA bundle) |
| **HTTP** | The endpoint answers the models list at all, `401` included |
| **Authentication** | The models list answers with the key, or the endpoint needs none |
| **Models** | The chosen model is among the models the endpoint lists. It shows how many there are; of a list longer than 8 MiB it says so, and **Tool call** decides |
| **Tool call** | The model answers a short request by calling the one harmless tool offered, as every question to the assistant needs. A local model that loads first may take a minute; the test waits up to two minutes. Skipped while no model is chosen |

A day ends at midnight UTC. A user at a limit is refused until then, and the answer says when the next question is possible.

A user asks one question at a time. While an answer is still coming, a question from a second window or tab of the same user is
refused, and is possible again once the answer has ended, at the latest after two and a half minutes.

Quader bounds what it reads from the endpoint. Nothing sets these numbers, and no real answer comes near them:

| What the endpoint sends | At most |
|---|---|
| For one question, or for one test, in all | 64 MiB |
| In one event of its stream | 2 MiB, 16,384 values |
| Text and tool calls for one question | 2 MiB |

An endpoint that sends more is cut off: the answer ends with an error, the test with a failed stage, and both name the bound. When the
endpoint itself reports an error, the user reads its status, or its type and code; **Test connection** shows its words.

A failed **Tool call** says which it was: the endpoint reported an error while it answered, it sent more than Quader reads, or its
answer broke off or could not be read.

When the installation's configuration sets `agent.docs_search_url` (an operator in `config.agent.docs_search_url` of the Helm values, or the chart for its own documentation search), the documentation search shows that address and cannot be changed here.
The configuration key `agent.docs_search_ca_file` names the CA bundle that address's certificate is checked against, and only that
address trusts it. An address entered here is checked like every other outbound connection, against the system's certificate
authorities and the trusted CA bundle of the installation.

## Who may use it

| Setting | Value of a new installation | What it does |
|---|---|---|
| **Every signed-in user** | on | Off: only the users and groups of the list **Only these users and groups** below it |
| **Keep users or groups out** | empty | Refused even when the switch is on or they are allowed; a group counts for each of its members |
| **Visitors who are not signed in** | off | Lets visitors ask while they set up or read public repositories. Possible only while the endpoint admits requests without a credential (`endpoints.default.auth.anonymous`) |

A question of a refused user gets `403 agent_not_allowed`. A change holds from the next question on; an answer already running ends
normally.

Visitors read what any visitor may read, public content only, and share their own limits:

| Field | Value of a new installation | What it does |
|---|---|---|
| **Advanced › Questions per address and hour** | 20 | 1 to 3,600, per network address |
| **Advanced › Tokens per day, all visitors together** | 200,000 | 1,000 to 1,000,000,000 |
| **Advanced › Visitors answered at once** | 4 | 1 to 100 |

## What each user used

**Who:** holders of `usage:read` (administrators, security administrators, auditors)
**Where:** **Admin area › Settings › Assistant**, the link **What each user used** (the page **Assistant usage**)

![The assistant's usage: the period, the sums, and one row per user with questions, tokens in, tokens out and tool calls](../shots/assistant-usage.light.webp)

| Column | Meaning |
|---|---|
| **Questions** | Questions the user asked |
| **Tokens in** | What the model read: the conversation, the page and what the assistant looked up |
| **Tokens out** | What the model wrote |
| **Tool calls** | How often the assistant looked something up or acted in the page |

The period is today, the last 7, 30 or 90 days, or a range of days; all count in UTC days. Visitors who are not signed in share one row.
The same list is `GET /api/v1/agent/usage`.

## What the endpoint receives

The conversation of the user's session, the page the user is on and the titles of up to ten pages opened before it. Then what the
assistant reads with the user's own rights: a repository the user cannot read stays unread. No token or key value is sent. Quader keeps no conversation
and logs no content, only how many questions, tokens and tool calls each user used per day. Every change of the setting is recorded in the audit log
as `settings.agent.changed` with the changed fields.

See also [the assistant's model API in the reference](../reference/api.md#agent) and
[the configuration keys `agent.docs_search_url` and `agent.docs_search_ca_file`](../reference/configuration.md#agent).
