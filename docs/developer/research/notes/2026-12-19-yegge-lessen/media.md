# Media: interviews, podcasts en talks van Steve Yegge

Bereik: 2026-06-01 tot 2026-12-19, het zwaarst gewogen sep–dec 2026. De bron van de status staat per item.
Citaten zijn letterlijk Engels. Bij een automatisch transcript kan de spraakherkenning fouten bevatten;
"Fable 52" in die transcripten lees ik als Fable 5.2.

## Rethink Engineering: "Inside Steve Yegge's Software Factory: Lessons from Running 50 Agents" (2026-09-20)

- URL: https://re-cinq.com/podcast/steve-yegge-software-factory (host Benedikt Stemmildt, 68 min)
- Status: **gelezen**. Het volledige transcript zit in de pagina (de knop "Full transcript").
- **Afbranden en fences.** Fable 5 bouwde in 10 weken een factory; die "overfenced itself":
  "We only kept like 14 out of like 100 plus fences". Fable 5.1 kwam van buitenaf ("sort of a McKinsey
  for me") en schrapte zo'n 40%. Daarna volgde vijf dagen "dry dock". "it becomes a system that you can't change from the inside".
- **Te weinig fences is ook fout.** Tijdens dry dock gold "no game work". Toch lanceerden de agents 46 game-features,
  omdat ook die fence weg was. Over bleef "don't break the trunk", "don't email humans without Steve's permission".
- **Mechanisch, niet gezond verstand.** "you need a governor … like a big semaphore across all of them. And each
  one has a certain quota". Een SLO voor box load gaat in de governor. "pace gate … an email budget … a slack
  budget, a Discord budget". "what you can't do is say just have common sense." Ook aandacht telt als resource.
- **Heresies.** "a belief that gets encoded in your docs or in your brain or in your code … that's wrong about
  your system". Voorbeeld: ergens staat "yeah, you can push whatever you want". Zo'n regel
  "will come back" en moet overal weg.
- **Review.** "many, many rounds of adversarial review before the code starts to converge … the reviews start
  coming back with nothing to change". Hij noemt "forty to fifty passes" en leest de code zelf niet.
- **Eindeloze backlog.** "every bead closed … results in half a bead being reopened". De factory gaf de prognose
  "Never". P3's stapelen zich op tot een "substrate". De regel: "if you're not spending 40% of your work on code quality
  … then you're gonna spend 60% of your time on it." Meet ook of quality-werk effect heeft. Het
  oplossen van P3's "had actually zero impact on whether that file continued to be a hotspot".
- **Merge en CI.** Er is één merge queue op één repo, trunk-based. "master is getting updated every three to four minutes".
  De queue klaart gemiddeld 230 commits per dag (230–270). Een seat raakt honderden commits achter, ook op doctrine:
  "they won't hear about it for like 24 hours". Menselijke bijdragers werken op branches en PR's
  en gaan "to the front of the line": "they auto-land in production". "I don't use work tree."
- **Rollen.** Bailiff: "wakes up. Every ten minutes and says, what would Steve do?" ("like Hooks were in
  Gas Town"). De marshal runt de fleet (Opus- en Sol-workers), de seneschal (chief of staff) de "mule rotations".
  Seats hebben "charters and lanes", geheugen en "a seat retirement plan".
- **Kosten.** 21 Claude Max-"mule"-accounts van $200 per maand. Buildfarms draaien in GCP op 64-core-instances.
- **Geheugen en handoffs.** "the whole point of a software factory is to work around the fact that they're mortal.
  And that they have amnesia". Bij ~237K context dwingt hij een handoff af (guardrails vallen weg rond 350K).
  Beads is "an issue tracker that turns into a knowledge graph", op Dolt. Er komt een Postgres-versie
  waarin alleen geheugen versioned is en de rest "last write wins".
- **Meten.** "Ticket queues are easy to measure". "outputs … Token spend, … PRs, … Lines. I don't know, they
  don't know what to measure". Outcomes zijn "the new North Star".
- **Buiten code.** Enterprise AI komt "upside down" binnen. Productie-agents op ticket-queues werken direct,
  SDLC-agents niet. "if they're observing, then they can't act. And if they act, they can't judge". Eén queue
  vraagt een cluster: "intake and the routing and the decider and the executor and the reviewer". Bat doet
  finance, legal en reconciliatie. Bottlenecks schuiven stroomafwaarts naar reviewers, business en klanten.
  "Go slow to go fast … in the right lane."

## Dev Interrupted (Friday Deploy): "Model welfare, building a civilization for agents, and the CI/CD landrush" (2026-08-07)

- URL: https://linearb.io/dev-interrupted/podcast/steve-yegge-agentic-civilizations-ai-harnesses-cicd
- Status: **verslag**. De hosts Ben Lloyd Pearson en Andrew Zigler bespreken Yegges essays "The Shape of Things to Come"
  (deel 1 en 2). Yegge is geen gast.
- Volgens de hosts: PR's gaan in een queue en "straight into main"; agents repareren daarna de breuk. Hij reviewt de code
  niet en voorspelt dat code review binnen een jaar verdwijnt.
- Seats zijn persistente identiteiten over modelupgrades heen. "Laurels" geven opgeleverd werk terug aan de seat
  ter reflectie, als deel van model welfare. Het verslag noemt ~12 Max-accounts; dat wijkt af van de 21–22 elders.

## Wheelhouse and Counting House: Two ways to put models to work (AI Summit Fall 2026, datum niet op pagina)

- URL: https://videos.itrevolution.com/watch/1233771796 (IT Revolution, intro door Gene Kim, 20:55)
- Status: **gelezen**. De pagina geeft het volledige transcript; de video vraagt een login. De datum ontbreekt; vermoedelijk
  eind 2026 (de pagina staat ook in de playlist "AI Summit Bletchley Park 2026", 2–3 nov).
- **Wheelhouse.** "about 2,000 commits a week". "20 Flagship models, and there's 30 smaller models to do the
  implementations". Er zijn officer agents, crew (direct reports), "headless workers, like 31 of them", TPM's en
  "a disaster recovery local open-weight agent". "having about 18 direct reports was about the right amount".
- **Kosten.** $10–12K per maand, 22 Max-accounts. Dat is "about $1.5 million a year in API credit equivalent".
- **Pacing.** "you have to pace them to human speeds … turn it to quality, turn it to security. Don't turn it to
  features."
- **Regels.** "there's no guardrails on the SDLC side. It's doctrine. It's policy." Postmortems zijn blame-free:
  "your instructions were wrong or the guardrails were wrong … so that your successor doesn't have this problem."
- **Counting House** (klantenservice, ~10M contacten per jaar, ~50 categorieën): "Really, really hardcore, brutal rules".
  Een PII-gateway en channel adapters. De brain "fires it off, and then kills the agent". "they can never, ever
  write anything". Transacties lopen als "write intents" via Temporal ("deterministic saga-pattern replay
  orchestrator").
- **Modelkeuze per intent.** Een eval-matrix tegen een paar honderd menselijk afgehandelde cases. Het plafond is de
  overeenstemming tussen mensen; onenigheid is "an SOP failure". Elke fout weegt naar kosten: schade aan de klant kost meer dan
  een onterechte refund.
- **Autonomietreden.** off → shadowing → assisting → transacting, met A/B-tests en canaries. Tegen
  "cognitive surrender": steekproeven, flaggen van wie altijd ja zegt, de mens laten typen. Een nachtelijke batch
  met een LLM-judge. "the Counting House problem is completely solved."

## Implementation Is Free. Taste Is Expensive. (AI Native DevCon NY, 2026-11-03/04)

- URL: https://www.youtube.com/watch?v=uw44gm-LCzU (gepubliceerd 2026-12-07). Engagement:
  https://yegge.ai/engagements.html#ai-native-devcon-2026. Afgeleide Tessl-skill:
  https://tessl.io/registry/ainativedev/aidevcon-2026-nyc/files/skills/talk-yegge-ai-powered-factories/SKILL.md
- Status: **gelezen**. Engelse ondertitels van YouTube (geen ASR-track), inclusief de Q&A.
- **Twee lagen.** De mechanische laag is "a merge queue, you need skills on loops". Het pakket noemt hij "automation pieces,
  the curation of the context … versioning and the auditing and the packaging rollback and release". Daarboven zit
  de "entourage"-laag: "very bespoke … not transplantable".
- **Open-sourcen gestopt.** "I tried to open source it a couple of weeks ago … I was hurting the system".
- **Gas City.** De Gas City-mensen namen Gas Town over: "purely declarative", maar "they were missing the
  crew definition … the crew was the entourage".
- **Kleine modellen.** "a moral imperative to use the dumbest model possible for every task". Counting House
  schrijft per categorie een eval en test daarmee of een model de taak aankan.
- **Case law.** "If I rule on something … they say that's a ruling". "an off the cuff comment can break your
  whole factory … without knowing". Symptoom: "only getting two tickets per hour through our merge queue",
  "no eligible work" omdat "your security desk is backed up". Terwijl het "the same model" is.
- **Geheugen.** "any memory system has to have forgetting built into it and they're not going to do it for you".
- **Toezicht.** Agents missen "attention to detail … is the disk filling up … logs durable … CPU and RAM …
  overwhelming customers with too many emails". "pacing your agents across all these surfaces just becomes this
  life and death thing."
- **Smaak.** "implementation becomes free and taste becomes incredibly expensive". Voor creatief werk:
  "go make a bunch of candidates. Show me a visualizer. Let me pick".
- **Q&A.** Validatie: spelers zijn QA, maar alleen eindgame-spelers, dus "RSI … doesn't work for video games
  today". "the proof is always in human, human proof … even systems like Tessl have the human review step".
  Over het advies "move slow, go at human speeds" zegt hij: "A lot of nothing … I just spent money."

## Software Factories: Escape from Trash Mountain (AI Engineer CODE, 2026-11-11)

- URL: https://www.youtube.com/watch?v=SRhXgeNluIk. Talkpagina: https://ai.engineer/code/2026/talks/steve-yegge.
  Transcript: https://ai.engineer/api/code/reading-download/transcripts/steve-yegge.md (van livestream
  https://www.youtube.com/watch?v=ZZ19zhYnDKY&t=29183s).
- Status: **gelezen**. Machinaal transcript van de volledige talk (~21 min).
- **Gestopt in 2025.** Twee orchestrators "were an attempt to make the LLM smarter … complete failure … I was fighting the bitter
  lesson". Het patroon: "every model generation comes in and can build something that's just a little too big
  for it to handle". "burn it down and rewrite it about every two months".
- **Werk.** "You have to tar [tier] your work. You have to route your work". Elke ochtend: "Four workers didn't do
  anything last night … these ones went way too fast, and we have to slow down and wait for human gates".
  "Observability is always really hard."
- **Brandstof.** Ongeveer 5 miljard tokens per dag. Kosten: $5K inference plus $5K cloud per maand. De factory vroeg om
  "55 accounts" → "we're going to start focusing on fuel efficiency". "every problem is a fuel problem."
- **Trash mountain.** "everything you say gets written into this append only record and nobody ever cleans
  it up". Agents hebben "an aversion to deleting stuff". De remedie: "Bring in another model and go get rid of this".
  Agent "Mouse" zoekt "work that's stalled".
- **Over-fencing en trust.** "there was no legal work left … 2,000 open beads … six tanks of fuel … 20 agents".
  Met "incontrovertible evidence that there is a long procession of predecessors in this role … and their
  notes … the doctrine and the policy" spenderen modellen minder tokens aan validatie. Ze worden ook "bolder and
  more decisive".
- **Handoff als vlucht.** "If I tell them … the factory really did a bad job last night. They'll just hand off
  immediately aggressively."
- **Lagen.** "The bottom layer is super mechanical. It has your merge Q [queue] and your CI/CD and all of your
  reviews and your loops … Cloud [Claude] can build it for you in an afternoon. I don't think you should buy it."
- "the more agents I deploy, the more humans I need."

## CSI Chat #57 – Steve Yegge (2026-11-24)

- URL: https://www.youtube.com/watch?v=3qtQeGAPWOE (kanaal CSI Chat, host Scott, een financepodcast; ~78 min)
- Status: **gelezen**. Automatische YouTube-ondertitels.
- De eerste ~33 min gaan over Amazon, Google en Anthropic: Bezos' wekelijkse top-10 "customer contact reasons" en
  de business owner die verantwoordelijk is voor de fix. Daarna volgen vibe coding en agents.
- **Fuel-efficiëntie.** "Fable 52 came in … 'You're spending 18 times too much on inference.' It basically built a
  little machine to do a lot of stuff that my wheelhouse agents were doing by hand. So … I'm about to actually
  shut down half of my 22 Claude Max accounts." "I have like 15 chiefs of staff … I'm actually going to cut it
  down".
- **Org chart.** "don't model it on your org chart … they start delegating to each other and you get bottlenecks".
- **Chief of staff, alleen lezen.** "don't even give them any write access. Don't let them modify databases.
  Don't let them delete anything. Let them write logs. Let them observe. Let them report". Een brain in Git met
  "NOW.md" en een ochtend- en avondrapport.
- **Supervisie.** "cognitive surrender … You play the skeptic. You don't trust them". Neem altijd
  "the most expensive AI that you can afford".
- **Pacing.** "the whole game of managing a software factory is pacing". Ook: "How do you tie outputs to outcomes?
  … whether you're getting ROI".
- **Buiten code.** Er komen AI-werknemers ("next year"). "it's going to be my agents talking to your agents … only
  escalating to us if they can't work it out".

## Wat hij stopzette of herzag

- **2025.** Twee orchestrators ("Vibe coder", "VC") gingen weg als "complete failure". Les: niet het model slimmer maken
  (AIE, 11 nov).
- **Juni 2026.** Hij bouwde Wheelhouse vanaf nul naast Gas Town om te zien of dezelfde vorm terugkomt. Die kwam terug (NYC).
- **2026 (exacte maand onbekend).** Gas Town gaat over aan het Gas City-team (declaratief). Yegge mist er de crew of
  entourage in (NYC).
- **Sep 2026 (week voor 20 sep).** ~40% van Wheelhouse afgebrand. Van 100+ fences bleven er 14. Vijf dagen dry
  dock. Daarna kwamen er governor, quota en pace gates bij, het P3-filen is ingeperkt en de 40%-quality-regel geldt weer
  (Rethink).
- **Sep 2026.** Te veel gelanceerde game-features rolde hij terug (Rethink).
- **2026 (doorlopend).** Hij stopte met schreeuwen en blame. Ervoor in de plaats kwamen blame-free postmortems en
  "model welfare" (AIE, IT Rev).
- **2026.** Geen nieuwe Max-accounts meer sinds de telefoonverificatie. De factory wilde 55 accounts; hij koos voor
  "fuel efficiency" (AIE). Hij parkeerde seats, zoals het hoofd marketing (NYC, AIE).
- **Okt 2026 ("a couple of weeks ago" op 3 nov).** Open-sourcen van Wheelhouse afgebroken (NYC).
- **Nov 2026.** Na Fable 5.2 bereidt hij voor om de helft van 22 Max-accounts op te zeggen en de entourage te verkleinen
  (CSI, 24 nov).
- **Review (herzien, tegenstrijdig).** In het verslag van aug merget hij zonder review naar main en voorspelt hij het
  einde van code review. In sep noemt hij 40–50 adversariële reviewrondes. In nov zegt hij "human proof is the
  future".

## Niet gevonden

- **AI Native DevCon NY:** geen apart verslag van een bezoeker gevonden. Wel de video, de afgeleide Tessl-skill en het
  artikel https://devops.com/gas-town-builder-all-ai-software-factories-are-bespoke, dat niet gelezen is (HTTP 403).
- **BrighterTech26 (CBA, 2026-09-17), "The State of AI":** alleen een LinkedIn-post, niet gelezen.
- **Genetec ElevateDev'26 (2026-06-11):** geen opname gevonden. **Snyk** (27–28 jul), **Aristocrat** (26 aug) en
  de S&P 500-sessie waren intern en zijn niet gelezen.
- **"From Vibe Code to Fleet Mode"** (IT Revolution, AI Summit Spring 2026):
  https://videos.itrevolution.com/watch/1184927954, vermoedelijk vóór juni. Niet gelezen.
- **"Steve Yegge on Building Software Factories"** (https://play.anghami.com/episode/1315479049): show, datum en
  inhoud onbekend; de pagina laadde niet. Niet gelezen.
- **"Who's Minding the Factory?"** (OpenAI versus Wheelhouse over code review): alleen genoemd in een aggregator, geen bron
  gevonden.
- **Latent Space, Pragmatic Engineer, Changelog, SE Daily, The New Stack, InfoQ, Dwarkesh, a16z:** geen aflevering
  met Yegge in de periode jun–dec 2026 gevonden. De SE Daily-aflevering (12 feb) en Pragmatic Engineer (10 feb en 11 mrt)
  vallen buiten de periode.
