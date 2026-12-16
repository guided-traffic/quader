# Assistant

Connect the web interface's assistant to a model you run or rent, and limit what each user may ask of it per day.

![Assistant settings: whether the assistant is on, the endpoint, the model, whether a key is stored, Test connection and the advanced settings](../shots/assistant-settings.light.png)

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` changes the setting and tests the endpoint
**Where:** **Admin area › Settings › Assistant**

The assistant is on once an endpoint and a model are set. Without them it is off, and the page says so.

| Field | Value of a new installation | What it does |
|---|---|---|
| **Endpoint** | empty | The base address of an OpenAI-compatible API, such as `https://models.example.com/v1`. `https://`, or plain `http://` to the machine itself (`localhost`, `127.0.0.1`, `::1`); no user, query or fragment. Empty switches the assistant off and removes the key |
| **Model** | empty | The model's name as the endpoint lists it |
| **API key** | none | Sent to the endpoint alone, as `Authorization: Bearer`. Quader seals it and never shows it again. Empty for an endpoint that asks for none |
| **Advanced › Documentation search** | empty | The address of the manual's search service; without it the assistant does not search the manual |
| **Advanced › Questions per user and day** | 200 | 1 to 100,000 |
| **Advanced › Tokens per user and day** | 2,000,000 | 1,000 to 1,000,000,000, what the model reads and writes for one user, as the endpoint reports it |

**Test connection** asks the endpoint for its models with the key in the field, or the stored one, before anything is saved, and says
whether the model is among them. A changed endpoint on another host asks for the key again: Quader does not send a key given for one
host to another.

A day ends at midnight UTC. A user at a limit is refused until then, and the answer says when the next question is possible.

A user asks one question at a time. While an answer is still coming, a question from a second window or tab of the same user is
refused, and is possible again once the answer has ended, at the latest after two and a half minutes.

When the installation's configuration sets `agent.docs_search_url` (an operator in `config.agent.docs_search_url` of the Helm values, or the chart for its own documentation search), the documentation search shows that address and cannot be changed here.
The configuration key `agent.docs_search_ca_file` names the CA bundle that address's certificate is checked against, and only that
address trusts it. An address entered here is checked like every other outbound connection, against the system's certificate
authorities and the trusted CA bundle of the installation.

## What the endpoint receives

The conversation of the user's session, the page the user is on, and what the assistant reads with the user's own rights: a
repository the user cannot read stays unread. No token or key value is sent. Quader keeps no conversation
and logs no content, only how many questions and tokens each user used today. Every change of the setting is recorded in the audit log
as `settings.agent.changed` with the changed fields.

See also [the assistant's model API in the reference](../reference/api.md#agent) and
[the configuration keys `agent.docs_search_url` and `agent.docs_search_ca_file`](../reference/configuration.md#agent).
