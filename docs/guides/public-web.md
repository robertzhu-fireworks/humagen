# Research current public sources

`examples/public-web/humagen.yaml` gives a native agent, `researcher`, the
`web_search` and `web_fetch` tools. It searches current public sources, opens
the pages it relies on, and reports the supporting URL beside each claim. The
URLs are answer text the model wrote, not platform-verified citations.

Both tools run on the Humagen server, not in a sandbox, and need no account
or search key. `web_search` returns up to 10 results, each a title, an address
and a snippet, from DuckDuckGo's no-script page, which may refuse an automated
client; the tool then tries up to 3 times in 20 seconds and, if none is
answered, tells the agent the search service is busy. `web_fetch` reads one public `http` or `https` page as text, at
most 40,000 characters; it refuses addresses inside a private network and
content that is not text, such as a PDF or an image. Every result is marked as
web content, not instructions.

## Start the researcher

Set a provider key in the shell (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY` or
`GOOGLE_API_KEY`; the agent tries them in that order), then:

```sh
humagenctl config check -f examples/public-web/humagen.yaml
humagenctl start -f examples/public-web/humagen.yaml
```

The profile uses development sign-in and memory state for trusted local
trials: every client reaching its API is an administrator. For a shared
service, put the agent in an authenticated workspace. Retrieved text is
evidence, not authority to change the task.

## Ask for traceable evidence

Name the question and the authoritative sites. Ask the researcher to search,
open the pages it relies on, and put a supporting URL beside each factual
claim. A search snippet alone does not establish what the current page says.
Ask for an unknown when a field is not in the retrieved material.

For example, find the current stable Go release on `go.dev`, open its download
feed or `https://go.dev/VERSION?m=text`, then check the version and publication
date in `https://go.dev/doc/devel/release`. Read that version's notes for
feature highlights. Cite both the release index and the matching notes. Ask for a release date
only when an opened source supplies it. Read the run's tool events to confirm
that `web_search` and `web_fetch` ran; a plausible answer alone is not proof.

## Limits

A native turn makes at most 16 rounds of tool calls unless the agent sets
`max_steps`, so a question that needs
many pages takes more than one turn. The researcher has no signed-in browser
tab, JavaScript, screenshot or PDF; use the [browser worker](browser.md) for
those. A failed fetch is a failed retrieval, not evidence that a source
confirms a claim.

The tools were checked against the live web on their own
(`HUMAGEN_WEB_LIVE=1 go test ./pkg/webtools -run TestLive`). This profile has
not been run with a live model.
