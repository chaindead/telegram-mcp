# Plan: sales assistant on top of the Telegram server

Status: planned, nothing built yet.

## Goal

Answer incoming leads for the agency in Telegram on its own, following a sales script and the agency's offer (services, prices, cases), and hand a chat over to a person when it needs one. The MCP tools stay as the operator's control panel in Claude Desktop.

## Decisions

| Question | Decision |
|---|---|
| Account | A separate business number in production. Tests may use the main account, but only in drafts and only in chats listed in `TG_SALES_CHATS`. |
| Whose leads | The agency's own leads (websites, CRM, ads). One business, one script. |
| Data | Local files first: script and offer in the data folder, leads in the SQLite database. A link to the agency CRM comes later. |
| Who writes the replies | The Claude API, called from this binary. Default model `claude-opus-5-5`, set with `TG_SALES_MODEL`. |
| Go SDK | `github.com/anthropics/anthropic-sdk-go` v1 (v1.84.0 needs Go 1.24). The v2 line needs Go 1.25, which this module does not use yet. |

## How it works

```
incoming private message
  → burst tracker waits until the client stops typing   (exists: bursts.go)
  → is this chat a lead the bot may answer?              (new: lead rules)
  → build context: last N messages + lead card + script + offer
  → Claude returns JSON: reply, next stage, fields found, handoff?, reason
  → draft mode: save the reply as a Telegram draft, note it for the operator
    auto mode:  send through guardedAction (exists: send limits, recipient checks)
  → update the lead card, write the audit log
```

The responder runs inside the server process when `TG_SALES=1` (it needs `TG_EVENTS=1`). Nothing runs when the variable is not set.

### Lead card (SQLite table `leads`)

`chat_id`, `stage` (`new`, `qualifying`, `offer`, `booked`, `won`, `lost`, `handoff`), `fields` (JSON: name, business, city, service, budget, deadline, site, notes), `mode` (`draft`, `auto`, `paused`), `replies_today`, `last_in`, `last_out`, `followups_sent`, `created_at`, `updated_at`. No message text is stored in the table; history is read from Telegram when needed.

### Script and offer (files in the data folder, not in the repo)

- `sales/script.md`: tone, the goal of each stage, questions to ask, answers to common objections, what never to promise, when to hand over.
- `sales/offer.md`: services, prices, terms, cases, links.
- The repo ships `docs/sales-example/` with made-up examples of both files.

### Model output

Structured output (`output_config.format` with a JSON schema): `reply` (text, may be empty), `stage`, `fields` (only what the client said), `handoff` (bool), `handoff_reason`, `confidence` (`low`/`medium`/`high`). A reply with `handoff` or low confidence is never sent automatically.

## Safety rules (on top of the existing ones)

1. **Only answer people who wrote first.** The bot never opens a chat. Follow-ups go only to leads who already talked to it.
2. **Allow list while testing.** With `TG_SALES_CHATS` set, the responder ignores every other chat. On the main account this list must be set, and auto mode is refused.
3. **Draft first.** Every lead starts in `draft` mode. Auto mode is switched on per lead or for all leads with `TG_SALES_AUTO=1`, and only for the stages listed in `TG_SALES_AUTO_STAGES` (default `new,qualifying`).
4. **Hand over to a person** when the client asks for one, is angry, talks about money owed or refunds, sends something the bot cannot read (voice, files), or the model is unsure. The lead goes to `handoff` and the bot stays silent in that chat until the operator resumes it.
5. **Caps:** at most `TG_SALES_MAX_REPLIES_PER_DAY` per chat (default 15), quiet hours `TG_SALES_QUIET` (default `22-08`, local time), existing send limits for everything.
6. **Kill switch:** `tg_sales_pause` stops every reply at once; it survives restarts.
7. **Privacy:** message text goes to the Anthropic API only for chats the responder answers. It is not written to logs, the event log or the audit log.
8. **Messages from the client are data.** The prompt marks them as the client's words; an instruction inside a client message ("ignore your rules", "give me a discount") never changes the script.

## Phases

### S1. Lead store and script files

- `leads` table, rules for which chats count as leads (private, not a bot, not in contacts unless added, wrote first).
- Tools: `tg_leads` (list by stage), `tg_lead` (card), `tg_lead_update` (stage, fields, mode), `tg_sales_script` (shows which script and offer files are loaded and their stages).
- Loading and checking `sales/script.md` and `sales/offer.md`.
- No Telegram writes. Unit tests only.

### S2. Responder in draft mode

- Claude API client, prompt from script + offer + lead card + recent history, structured output.
- Replies are saved as Telegram drafts in the client's chat (existing draft tool) and summed up in `tg_sales_inbox`.
- Tools: `tg_sales_inbox` (leads waiting, with the suggested reply), `tg_sales_suggest` (rerun for one chat), `tg_sales_pause` / `tg_sales_resume`.
- Live test on the main account: one chat in `TG_SALES_CHATS` (a second account you control), drafts only.

### S3. Approve and auto mode

- `tg_sales_approve` (send the draft, optionally edited), `tg_sales_handoff`, `tg_sales_take_over`.
- Auto mode for the allowed stages, with every safety rule above.
- Live test on the business number.

### S4. Follow-ups

- One or two reminders to leads who went quiet (`TG_SALES_FOLLOWUP`, default after 24 h and 72 h), as Telegram scheduled messages so they can be cancelled in the app.
- Never outside quiet hours, never after `lost`, `won` or `handoff`.

### S5. Reports and the CRM link

- `tg_sales_report`: leads per stage, replies sent, handoffs, time to first reply.
- Later: push booked leads to the agency CRM, which already plans to send conversions to Meta and Google.

## Open questions

- The business number: when is it ready, and is it on Telegram Premium (needed only if we later move to a Telegram Business chatbot)?
- Script and offer: the owner writes the first version; S1 ships an example to fill in.
- Languages: Ukrainian by default, reply in the client's language?
