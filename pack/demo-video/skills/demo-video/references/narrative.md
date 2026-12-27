# Building the story

A viewer without prior knowledge must be able to follow the video, with the sound off and with
the screen off. Write the story for that viewer, not for the people who built the feature.

## Intake

One round of questions, only for what is missing:

| Question | Why |
|---|---|
| Goal: what should the viewer know or believe afterwards? | Decides the title, the summary and the last step |
| Audience: who watches, and what do they already know? | Decides which terms need a sentence of explanation |
| Type: several systems working together, or one application? | `type: platform` or `type: application` |
| Data: the real environment or fictional data? | `data: real` or `data: fictional` |

With `data: real`, ask whether everything on screen may be shared: names, e-mail addresses,
amounts, tokens, internal URLs, other people's work. Record nothing before the answer. With
`data: fictional`, use a fictional organisation and fictional people as well; no real name of
an institution, customer or colleague.

## Shape per type

| | `platform` | `application` |
|---|---|---|
| For | Several systems that work together | One application with its own screen |
| After the title | The engine's diagram of the components, arrows in the order of the video | A screen of the application that shows the whole, such as the start page |
| Start of each part | The same diagram with the current component marked, by the engine | No diagram; the part starts in the application |
| Parts | One per component of `overview`, keyed by it | One per task the viewer sees |

## Writing the steps

- **One step, one thing.** One action and one sentence. If a sentence needs "and then", split it.
- **Say what matters on screen.** A viewer who only listens must get the point: name the value,
  the status, the result. Read every step once without looking at the image; a step that makes
  no sense then needs a better sentence, or `visual` and `visual_en` when the image itself is the
  content (a chart, a diagram, a layout).
- **Frame what you name.** Every number the sentence mentions gets a `frame`, or a `no_frame`
  with the reason. A status ("the job turns green") or a button ("we click Save") the sentence
  names gets a frame too; the check cannot find those, so you have to.
- **Announce a fault.** A step that shows something going wrong on purpose is `kind: fault` and
  directly follows a `kind: fault-notice` step that says it is coming. Show the `recovery` after
  it.
- **Short sentences.** The subtitle limits (42 characters a line, 17 characters a second) apply
  to the Dutch and the English text; a long sentence is split over several subtitles, but a
  sentence that cannot fit fails the check. Shorten it rather than splitting the step artificially.
- **Real time.** When the demo waits for something (a sync, a job), cut the wait with
  `stage.wait_cut` instead of showing it. The engine then says the real total duration at the
  end and shows the moment on the steps after the cut.
- **Fictional, not fake.** The word is "fictief"; `check` rejects the alternatives. <!-- lighthouse: allow-language — the word the engine demands -->

## Before the confirmation

Show the user `story.md` once, after `check` exits 0. Ask for one confirmation of the whole
story, not per step; the voice costs credits only after it.
