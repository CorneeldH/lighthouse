# Counting House, enterprise-markt en SDLC-fabrieken

Stand: 20 december 2026. Primaire bron is Yegges essay *The Counting House* (27 oktober 2026),
[yegge.ai/essays/the-counting-house](https://yegge.ai/essays/the-counting-house/) en
[Medium](https://steve-yegge.medium.com/the-counting-house-steve-yegge-83f5145cc35b). Claims die alleen
Yegge doet staan gemarkeerd als *volgens Yegge*. Veel bronnen over leveranciers zijn vergelijkingsblogs
of marketing en geen vendordocumentatie. Dat staat per bevinding aangegeven.

## 1. Wat is de Counting House, en wat zegt het essay precies?

### Takeaway
De Counting House is een architectuurpatroon voor AI in contactcentra en casework met miljoenen contacten
per jaar. Stateless "clerks" draaien per intent op goedkope modellen. Een policy table bepaalt per intent het
model, het autonomieniveau, de tools en de goedkeurders. Modellen verdienen autonomie via evals tegen een
menselijke gold set. Ze schrijven nooit direct naar een system of record: dat doet een mechanische orchestrator
op een saga-engine, bij voorkeur Temporal. Yegge zet het patroon expliciet tegenover zijn open, stateful
SDLC-fabriek Wheelhouse.

### Cited Findings
- Het patroon is bedoeld voor "systems handling large volumes of human work", zoals klantenservice, claims en
  casework, "with millions to tens of millions of contacts per year" — [Yegge](https://yegge.ai/essays/the-counting-house/)
- *Volgens Yegge* worstelen grote bedrijven, zoals banken, nog met AI in softwareontwikkeling ("inconsistent results,
  non-replicability across teams, ballooning costs"), terwijl een Counting House kan zonder dat de SDLC-kant op orde is — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Clerks zijn "stateless one-shot sessions": alleen de scopes die ze nodig hebben, "no credentials of their own,
  no memories, never able to write to a system of record". Lezen gaat via een schema dat bepaalt wat het model ziet — [Yegge](https://yegge.ai/essays/the-counting-house/)
- De policy table is "basically a configuration blob": één rij per intent met model, autonomieniveau, goedkeurders
  en tools. Modellen gaan intent voor intent aan, na scoring — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Vijf autonomieniveaus: off, shadow, assist, contain en transact. "Some of these terms are industry standard;
  transact and off are the new ones." — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Evals: per intent 200–1000 menselijk afgehandelde cases, waarvan ~1000 voor geld-intents en 200–300 voor FAQ's.
  Twee mensen scoren blind en een derde beslist bij verschil. Een LLM judge wordt alleen vertrouwd op intents
  waar hij net zo vaak met mensen overeenstemt als mensen onderling, ongeveer 90% — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Een confusion matrix met kosten per fout vervangt accuracy. Precision weegt zwaarder bij geld-intents, recall bij
  intents met risico op klantschade, zoals special assistance — [Yegge](https://yegge.ai/essays/the-counting-house/)
- *Volgens Yegge* is dit "also a model risk management program, conveniently in the shape your regulators already
  expect". De policy table is de model inventory, de gold-set-eval de validatie en de promotie-sign-offs de approvals — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Componenten: channel adapters, een PII-gateway die reversibel tokeniseert met een vault ("A model must never see any PII"),
  een clerk service ("brain"), een read-only MCP gateway per backend, een eval-harness, een LLM judge, de policy table
  en de orchestrator — [Yegge](https://yegge.ai/essays/the-counting-house/)
- De orchestrator heeft zes onderdelen: intake (schema-check van de write intent), eligibility tegen het live system of
  record, idempotency keys (hash van case-ID, boekingsreferentie, actietype en bedrag), approval, een workflow catalog
  (een saga per write-intent-type, vaak dagen lopend, met read-back na elke write) en een exception queue met reason codes — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Temporal heet "The Great Granddaddy Saga Pattern engine". AWS Step Functions en Azure Durable Functions zijn
  "perfectly good" voor de eerste intents, maar "start to make loud sucking noises" bij sagas van meerdere dagen,
  honderden workflowdefinities en workflow versioning. "I have no affiliation with Temporal" — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Temporal-historie "is not a substitute for a compliance archive" — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Advies over lock-in: "your intent taxonomy, gold set, policy table, and scoring harness need to remain yours… If you leave
  evals to a vendor then you're locked in." Modelwissel noemt hij "the cost lever" — [Yegge](https://yegge.ai/essays/the-counting-house/)
- Op X schreef Yegge: "The world-class shops use @temporalio and classic data science evals." — [X, Steve_Yegge](https://x.com/Steve_Yegge/status/2115103182271676561) (alleen de titel via zoekresultaat gezien; de post zelf gaf HTTP 402)

### Inferences
- Het essay is geen productaankondiging maar een patroonbeschrijving met een adviesaanbod: "I… can do workshops and advising"
  ([Yegge](https://yegge.ai/essays/the-counting-house/)). Een secundaire bron meldt dat Yegge op X zei dat dit het eerste
  idee dit jaar is waarvoor hij funding zou zoeken ([zoekresultaat X Digest](https://mantra-ripple-d2f4.here.now/), niet geverifieerd).
- Het zwaartepunt ligt bij data science en governance (gold set, judge, kostenmatrix). Het LLM is het goedkoopste,
  vervangbare deel. Daarmee is de Counting House eerder een eval- en governanceplatform met een workflow-engine dan een agent-framework.

### Gaps
- De voorbeeldshop met "early success with relatively inexpensive models" blijft anoniem. Er is geen onafhankelijke bevestiging van resultaten.

## 2. Zijn de autonomieniveaus (off/shadow/assist/contain/transact) een industriestandaard?

### Takeaway
Gedeeltelijk. "Containment" en "containment rate" zijn gangbare contactcentrumtermen, al wisselt de definitie.
"Agent assist" is een gangbare productcategorie. "Shadow mode" en "champion/challenger" komen uit MLOps en model
risk management. Er bestaat geen gestandaardiseerde vijftrapsladder. Leveranciers en consultants gebruiken elk
hun eigen niveaus (L0–L4, assist/recommend/act). Regulatoir sluit Yegges MRM-claim aan bij SR 11-7, maar die is
op 17 april 2026 vervangen door SR 26-2. SR 26-2 sluit generatieve en agentic AI expliciet uit van zijn scope.

### Cited Findings
- **Containment:** de definities lopen uiteen. Rasa telt een contact als contained als de klant geen vervolgcontact
  over hetzelfde issue heeft ([Rasa](https://rasa.com/blog/measure-ai-agent-performance-in-the-contact-center)); Nextiva hanteert
  "geen herhaalcontact binnen 7 dagen" ([Nextiva](https://www.nextiva.com/blog/containment-rate.html)).
- Een consultancyblog citeert een Forrester TEI-studie met 28% geverifieerde end-to-end containment in productie, tegen
  de vaak beloofde 65–80% — [Blue Orbit Consulting](https://www.blueorbitconsulting.com/blog-2-1/blog/contact-center-ai-roi-business-case) (secundair; Forrester-bron zelf niet ingezien)
- Meerdere bronnen raden aan resolution rate te meten in plaats van containment alleen — [CX Today](https://cxtoday.com/guide-to-agentic-cx-for-contact-center-leaders); [Nextiva](https://www.nextiva.com/blog/containment-rate.html)
- **Shadow/assist als voorfase:** een BPO-gids adviseert "Run the AI in shadow or assist mode before any autonomous routing",
  met een parallelle pilot per intent-categorie tot de kwaliteitsscores stabiel boven een drempel liggen — [Clarity](https://www.onclarity.com/blog/insight/ai-for-bpo-call-center-a-cost-to-serve-operator-s-guide). Dit komt nagenoeg overeen met Yegges shadow-fase.
- **Andere ladders:** een telecom-operating-model begint bij L0 (AI suggereert, mens handelt) en promoveert per intent pas na
  QA- en compliance-sign-off ([Telecom Audit Guide](https://www.telecomauditguide.com/ai-contact-center-operating-model)). Cytranet kent
  vijf maturiteitsniveaus: niveau 2 agent assist, niveau 3 bounded autonomy met supervisor-goedkeuring, niveau 4 volledige uitvoering
  ([Cytranet](https://cytranet.com/agentic-ai-contact-centers-operational-guide/)). CX Today gebruikt assist/recommend/act-with-approval
  ([CX Today](https://cxtoday.com/guide-to-agentic-cx-for-contact-center-leaders)).
- **Shadow mode in ML:** een nieuw model krijgt productieverkeer parallel aan de champion, maar serveert niets aan eindgebruikers
  ([Atlan](https://atlan.com/know/shadow-deployment-for-ml-models/)). DataRobot ondersteunt champion/challenger met tot drie challengers
  op dezelfde productiedata ([DataRobot](https://www.datarobot.com/blog/introducing-mlops-champion-challenger-models/)). Pega beschrijft een
  bank-churnmodel "in shadow mode" dat productiedata scoort zonder de uitkomst te beïnvloeden
  ([Pega Academy](https://academy.pega.com/de/topic/placing-predictive-model-shadow-mode/v1/in/26916)).
- **Human-in/on-the-loop:** Pega onderscheidt human in the loop (wacht op autorisatie) van human on the loop (agent handelt, mens
  superviseert). Goedkeuringspoorten passen bij risicovolle of lastig terug te draaien acties — [Pega Academy](https://academy.pega.com/node/110696)
- **SR 11-7 → SR 26-2:** SR 26-2 (17 april 2026; Fed, OCC, FDIC) "supersedes and replaces SR letter 11-7" (4 april 2011) en ook SR 21-8.
  Het is "expected to be most relevant to banking organizations with over $30 billion in total assets" en benadrukt "a risk-based approach…
  tailored to a banking organization's model risk profile" — [Federal Reserve SR 26-2](https://www.federalreserve.gov/supervisionreg/srletters/sr2602.htm)
- SR 26-2 stelt volgens meerdere secundaire bronnen: "generative AI and agentic AI models are novel and rapidly evolving, and as such are not
  within the scope of this guidance" — [Anaconda](https://www.anaconda.com/blog/generative-ai-model-risk-management-sr-26-2); [Botminds](https://www.botminds.ai/guides/sr-11-7-and-generative-ai); [Domino](https://domino.ai/data-science-dictionary/sr-26-2). Openlayer beweert juist dat LLM's binnen scope vallen ([Openlayer](https://www.openlayer.com/blog/sr-11-7-sr-26-2-ai-model-risk-governance)). Dat is tegenstrijdig en de minderheidspositie. De htm-pagina van de Fed noemt geen GenAI; de scopezin staat in de bijlage ([SR2602.pdf](https://www.federalreserve.gov/supervisionreg/srletters/SR2602.pdf), niet zelf ingezien).
- Commentaar: de uitsluiting betekent geen afwezigheid van verwachtingen ("Regulatory silence on generative AI isn't a license for inaction") — [American Banker](https://www.americanbanker.com/opinion/regulatory-silence-on-generative-ai-isnt-a-license-for-inaction); in de praktijk passen banken de SR 11-7-principes (validatie, effective challenge, monitoring, vendor oversight) toe op LLM's — [Botminds](https://www.botminds.ai/guides/sr-11-7-and-generative-ai)
- **EU AI Act:** Artikel 50(1) verplicht providers ervoor te zorgen dat AI-systemen "intended to interact directly with natural persons"
  mensen laten weten dat ze met AI praten. Dit geldt sinds 2 augustus 2026 — [AI Act art. 50](https://artificialintelligenceact.eu/article/50/)
- De Digital Omnibus (Verordening (EU) 2026/1744, in werking 27 juli 2026) schoof Annex III-hoog-risicoverplichtingen op naar 2 december 2027 en Annex I naar 2 augustus 2028. Artikel 50 bleef op 2 augustus 2026 — [Jones Walker](https://www.joneswalker.com/en/insights/blogs/ai-law-blog/yes-august-2-still-matters-the-eu-approved-a-high-risk-ai-delay-but-most-trans.html); [Usercentrics](https://usercentrics.com/knowledge-hub/eu-ai-act-high-risk-delay-article-50-transparency-consent/); [Cooley](https://cdp.cooley.com/digital-ai-omnibus-delays-key-deadlines-introduces-new-rules/)
- Een klantenservicebot is niet automatisch hoog-risico. Annex III dekt onder meer kredietwaardigheidsbeoordeling en bepaalde pricing en
  underwriting in levens- en zorgverzekeringen. De uitstelregeling raakt een chatbot alleen als die ook onder Annex III valt — [Usercentrics](https://usercentrics.com/knowledge-hub/eu-ai-act-high-risk-delay-article-50-transparency-consent/)

### Inferences
- Yegges claim "shadow/assist/contain zijn standaard" klopt als vocabulaire, maar niet als formele standaard. Geen norm-instelling (ISO, NIST, COPC)
  definieert deze ladder in de gevonden bronnen. "Transact" als apart niveau voor writes naar systems of record valt samen met wat anderen
  "act with approval" of "bounded autonomy" noemen.
- Yegges MRM-mapping (policy table = inventory, gold set = validatie, sign-off = approval) past op de SR 11-7-traditie. Juridisch is het
  ingewikkelder dan hij suggereert: per april 2026 valt GenAI buiten SR 26-2. De MRM-vorm is dan vrijwillige goede praktijk, geen formele toetsing.
  Yegge noemt SR 26-2 niet.
- In de EU raakt een Counting House op een transact-intent in krediet of verzekeringen mogelijk Annex III (vanaf december 2027). Voor elke
  contain-intent geldt al artikel 50-transparantie.

### Gaps
- Geen primaire tekst van de SR 26-2-bijlage zelf ingezien. De scopezin is via drie secundaire bronnen bevestigd.
- De primaire tekst van SR 11-7 (sr1107a1.pdf) gaf 404. De elementen inventory, effective challenge en outcomes analysis zijn niet uit primaire tekst geciteerd.
- Geen COPC-, ISO- of Gartner-definitie van "containment" gevonden.

## 3. Welke leveranciers verkopen (delen van) een Counting House?

### Takeaway
De markt verkoopt vooral de "front" van een Counting House: kanalen, het agent-runtime, procedures in natuurlijke taal,
simulaties en QA. Gold sets tegen een menselijke baseline met kostengewogen confusion matrices, autonomie per intent als
policy-object en een saga-orchestrator die het model van writes scheidt zijn geen standaardfeature in de gevonden bronnen.
Bovendien zitten de evals bij de leverancier, precies de lock-in waar Yegge voor waarschuwt. PII-afscherming verschilt sterk:
Salesforce maskeert PII niet in agent-prompts, en Amazon Connect redigeert pas ná het contact.

### Cited Findings
- **Sierra:** "Agent OS" dat "takes actions in your systems" over chat, SMS, WhatsApp, e-mail, voice en ChatGPT; voice-agent kan kaartbetalingen innen — [Superkind](https://superkind.ai/blog/ai-customer-support-agents); [cosupport.ai](https://cosupport.ai/articles/leading-ai-agents-2026-real-world-comparison) (secundair). Agent Studio heeft AI-simulaties, regressietests per release en "Voice Sims"; Ghostwriter bouwt agents uit SOP's of call-opnames en draait simulaties per wijziging — [Retell](https://www.retellai.com/blog/sierra-vs-decagon); [Braintrust](https://www.braintrust.dev/articles/best-ai-customer-service-agents-2026) (secundair)
- **Decagon:** gedrag wordt vastgelegd in Agent Operating Procedures (AOP's) in natuurlijke taal — [Decagon](https://decagon.ai/blog/why-we-built-aop). Testen via simulaties, regressietests en versioning; "Watchtower" toetst elke AI- én menselijke interactie aan eigen criteria — [Featurebase](https://www.featurebase.app/blog/decagon-vs-sierra); [Getmacha](https://www.getmacha.com/blog/decagon-vs-sierra-ai) (secundair). Handoff draagt de volledige context over aan een mens — [Decagon glossary](https://decagon.ai/glossary/what-is-ai-agent-handoff). Waardering $4,5 mrd en $100M ARR (okt 2026) — [ValueAddVC](https://valueaddvc.com/blog/decagon-valuation-2026-4-5b-35m-arr-ai-customer-service-boom) (secundair)
- **Fin (voorheen Intercom Fin):** testen via "Simulations, Evals, and AI-powered Insights and QA"; claimt te kunnen "read and write to your systems" — [Dragapp](https://www.dragapp.com/blog/ai-support-agents-compared/); [Vantaige](https://vantaige.io/blog/intercom-fin-vs-decagon-vs-sierra-2026) (secundair). Rebrand mei 2026; een overname door Salesforce zou op 10 september 2026 zijn afgerond — [Vantaige](https://vantaige.io/blog/intercom-fin-vs-decagon-vs-sierra-2026) (secundair, niet geverifieerd)
- **Salesforce Agentforce:** officiële documentatie zegt dat pattern- en field-based data masking voor LLM's "is disabled for agents", om redenen van prestatie en nauwkeurigheid. Zero data retention bij externe LLM-providers blijft gelden — [Salesforce Help](https://help.salesforce.com/s/articleView?id=sf.copilot_trust.htm&language=en_US&type=5); [Salesforce Architects](https://architect.salesforce.com/docs/architect/well-architected/guide/agentic-enterprise-trust.html). Native voice-koppelingen met Amazon Connect, Five9, Genesys, NiCE en Vonage; Agent Script voor expliciete logica en hand-off — [ASAPP buyer's guide](https://www.asapp.com/hub/the-best-ai-agent-platforms-for-customer-service-a-2026-buyers-guide) (concurrent-geschreven)
- **Amazon Connect:** Contact Lens-redactie wordt "applied after the contact ends" en voorkomt niet dat een agent PII live hoort of ziet. Redactie "may not identify and remove all instances" — [AWS docs](https://docs.aws.amazon.com/connect/latest/adminguide/sensitive-data-redaction.html). Er bestaat ook in-flight message processing die chatberichten onderschept vóór ze een deelnemer bereiken — [AWS docs](https://docs.aws.amazon.com/en_us/connect/latest/adminguide/redaction-message-processing.html)
- **Google Customer Engagement Suite:** wordt vooral als live-agent-assist neergezet, Agent Assist circa $0,03–0,05 per minuut — [Hokai](https://hokai.io/guides/best-ai-agent-assist-tools-2026) (secundair)
- **Cresta:** kern is human-agent assist, nieuwer is een AI Agent voor voice en digital; Knowledge Agent (maart 2026) — [The Level](https://thelevel.ai/blog/top-8-contact-center-automation-tools-for-2026) (secundair)
- **ASAPP:** GenerativeAgent lost contacten zelfstandig op met human-in-the-loop-fallback — [ASAPP](https://www.asapp.com/hub/the-best-ai-agent-platforms-for-customer-service-a-2026-buyers-guide)
- **Parloa:** voice-first (Berlijn); Series D $350M in januari 2026 bij $3 mrd waardering; uitkomstgebaseerde prijzen — [Retell](https://www.retellai.com/blog/best-voice-ai-agents-contact-centers) (secundair)
- **Temporal in klantenservice:** Gradient Labs draait elk gesprek van zijn agent Otto als Temporal Workflow, met timers voor follow-ups en duurzame API-calls voor accountacties — [Temporal](https://temporal.io/resources/case-studies/gradient-labs-uses-ai-agents-to-resolve-complex-customer-issues). Gorgias noemt "saga patterns with distributed transactions" voor bijvoorbeeld orderretouren — [Temporal](https://temporal.io/resources/case-studies/gorgias-uses-ai-agents-to-improve-customer-service). Strada bouwt verzekeringsagents op Temporal — [Temporal](https://temporal.io/resources/case-studies/strada). Dit zijn allemaal vendor-casestudies.
- Onafhankelijke resolution-rate-benchmarks ontbreken. Gerapporteerde cijfers conflicteren: Fin 73% tegen Decagon 49% in een Vanta-test, maar ook Fin 45–60% in productie — [Vantaige](https://vantaige.io/blog/intercom-fin-vs-decagon-vs-sierra-2026); [Agentbrisk](https://agentbrisk.com/blog/ai-customer-support-agents-comparison-2026/)

### Inferences
- Afbeelding op Yegges componenten:
  - Channel adapters en het clerk-runtime: Sierra, Decagon, Fin, Agentforce, Connect, Parloa en ASAPP.
  - Assist: Cresta, Google Agent Assist en ASAPP.
  - Simulatie en QA: Sierra, Decagon (Watchtower) en Fin.
  - PII-gateway: deels Connect (in-flight), niet Agentforce-agents.
  - Saga-orchestrator: Temporal, Step Functions en Durable Functions.
  - Gold set met kostengewogen confusion matrix en policy table per intent: geen kant-en-klaar product gevonden.
- Yegges "verkopers" bieden juist de stukken die zijn lock-in-advies buiten de deur wil houden (evals en intent-taxonomie). Zijn
  differentiatie is daarmee de klant-eigen eval- en policy-laag, niet het runtime.
- Leveranciers rekenen per resolutie of per gesprek (Agentforce $2 per gesprek volgens [ASAPP](https://www.asapp.com/hub/the-best-ai-agent-platforms-for-customer-service-a-2026-buyers-guide)). Yegges model rekent kosten per fouttype tegen menselijke arbeid. Dat zijn andere meetlatten.

### Gaps
- Geen vendordocumentatie gevonden van Sierra of Decagon over PII-tokenisatie, approval gates voor write actions, of evals tegen een menselijke gold set.
- Geen primaire Google CES-documentatie opgehaald (conversational agents, generative playbooks).
- De Fin/Salesforce-overname is niet uit primaire bron bevestigd.

## 4. Wheelhouse en Gas Town / Gas City eind 2026

### Takeaway
Wheelhouse is Yegges privé-fabriek voor zijn game Wyvern: circa 50 agents, persistente "seats" en welfare-principes.
Ze is niet open source. In oktober 2026 kondigt hij aan "at least the skeleton" te open-sourcen, terwijl hij in
augustus nog zei "I have given up on building reusable harnesses". Gas Town is "retired"; opvolger Gas City is een
MIT-SDK van gastownhall onder een bedrijf dat Yegge adviseert, gebouwd op Beads en Dolt. Er is geen aanwijzing dat
Wheelhouse of Gas City Temporal of een andere durable-execution-engine gebruikt. Hun duurzaamheid komt uit Beads,
een versiebeheerd ledger op Dolt.

### Cited Findings
- *Volgens Yegge* is Wheelhouse "doubtless one of the top solo software factories on the planet", met 2000–4000 commits per week, en
  "by design an open system with no sandboxing" met "just fourteen mechanical 'fences'". Agents werken "under my own identity" — [Yegge, Counting House](https://yegge.ai/essays/the-counting-house/)
- **Tegenstrijdig aantal fences:** in "Fences, not Sandboxes" (24 aug 2026) schrijft Yegge "we have over 100 of them in Wheelhouse", en
  "Wheelhouse currently consists of 450 legal artifacts". Een fence is "any mechanism that turns you away if you aren't supposed to be there…
  It's not a sandbox" — [Yegge, Fences not Sandboxes](https://yegge.ai/essays/fences-not-sandboxes/). Het essay van oktober noemt er veertien. Mogelijk telt hij anders, of is er gesnoeid; de tekst verklaart het niet.
- Talk "Software Factories: Escape from Trash Mountain" (AI Engineer, nov 2026): circa 50 agents, 22 Claude Max-accounts, circa $5.000 per maand inference plus $5.000 cloud, circa 5 miljard tokens per dag, 50–100 features per dag; "overfencing" liet een fabriek 's nachts stilvallen — [talk notes ryanhan.ai](https://www.ryanhan.ai/briefs/2026-11-24-aie-talks-software-factories-escape-from-trash-mountain-steve-yegge-ga); [video](https://www.youtube.com/watch?v=SRhXgeNluIk) (cijfers *volgens Yegge*)
- MindPattern (25 aug 2026) vat samen: 50–60 agents, waarvan 18 langlevende Fable-instanties in "officer seats" — [MindPattern](https://mindpattern.ai/s/2026-08-25-steve-yegge-runs-50-to-60-agents-under-450-legal-artifacts-and-argues-fences-beat-san) (secundair)
- **Open source:** oktober 2026: "I plan to open-source at least the skeleton of it" — [Yegge](https://yegge.ai/essays/the-counting-house/). Augustus 2026: hij twijfelt "whether I could open the repo" en zegt "I wasn't sure if it was reusable" — [Fences not Sandboxes](https://yegge.ai/essays/fences-not-sandboxes/). Petreski citeert "I have given up on building reusable harnesses" — [vanja.io](https://vanja.io/yegge-agent-city-four-claims/). Per december 2026 is geen Wheelhouse-repo gevonden.
- **Welfare-principes:** het model-welfare-essay (aug 2026) noemt er zeven: wake with purpose, design out the drudgery, bounded workdays,
  structural blamelessness, a home of one's own, right to refuse and escalate, never falsify the record. Daarnaast seats ("named role with persistent
  identity"), sessions ("Sessions are days, and seats are people"), handoffs ("a request, not a SIGTERM") en laurels — [Yegge, Model Welfare](https://yegge.ai/essays/model-welfare/)
- Het Counting House-essay noemt "my fourteen original welfare principles", geeft er vijftien en zegt dan "These fifteen principles". Ze zouden
  "mostly from asking the models to vote" komen. De vijftiende is "Remonstrance, not reprimands" — [Yegge](https://yegge.ai/essays/the-counting-house/). De tellingen 7, 14 en 15 verschillen tussen de essays.
- Voor clerks vertaalt Yegge de principes naar stateless vormen: een "address paragraph" die de clerk vertelt dat hij stateless is, een proposer
  en beoordeeld wordt; "truth in the prompt"; een reason-code-pad om te weigeren; "dissent with a path" (SOP-fix voorstellen); een append-only notitielog; en optioneel "play" — [Yegge](https://yegge.ai/essays/the-counting-house/)
- **Gas Town:** open source sinds 1 januari 2026, "Shipped at v1.0 in 2026, now retired. Its successor is Gas City." — [yegge.ai/gastown](https://yegge.ai/gastown.html)
- **Gas City:** "a next-generation orchestration toolkit, built on the same Beads ledger", gerund door "a company Steve advises"; MIT, gastownhall — [yegge.ai/gastown](https://yegge.ai/gastown.html). README: runtimes tmux (default), subprocess, exec, ACP, Kubernetes, hybrid en herdr; agents Claude Code, Codex en Gemini; werk "survives crashes, tracked as beads in a versioned store" — [GitHub gascity](https://github.com/gastownhall/gascity). Aangekondigd 24 april 2026; v1.2.x rond juni 2026 — [rywalker.com](https://rywalker.com/research/gas-city); [newreleases.io](https://newreleases.io/project/github/gastownhall/gascity/release/v1.2.0)
- **Beads en Dolt:** Beads verhuisde bij v1.0 (april 2026) van JSONL/SQLite naar embedded Dolt; Gas City vereist Dolt ≥ 2.6.0 en bd 1.4.x; een file-store is mogelijk via `GC_BEADS=file` — [rywalker.com](https://rywalker.com/research/gas-city); [GitHub gascity](https://github.com/gastownhall/gascity). Beads is "the most-starred part of the project"; er loopt een poging om het aan de Agentic AI Foundation te doneren — [yegge.ai/gastown](https://yegge.ai/gastown.html)
- **Commercieel:** een Gas City-vacature noemt "Beads Team Server" en "Gasworks: the hosted control plane teams use to run agent fleets" — [Gas City careers](https://careers.gascity.com/founding-platform-engineer/). Beads Cloud-ondersteuning voor Gas City is "Coming soon" in een issue van december 2026, met bekende problemen rond Dolt op HTTP-cities — [GitHub issue #10101](https://github.com/gastownhall/gascity/issues/10101)
- **Kilo:** een gehoste Gas Town-dienst van Kilo werd GA op 19 mei 2026, zonder tmux-vereiste en met Wasteland-integratie — [ai.engineer/orgs/gas-town](https://ai.engineer/orgs/gas-town) (via zoekfragment, niet volledig ingezien). The Wasteland startte in maart 2026 en is inmiddels "retired" — [yegge.ai/gastown](https://yegge.ai/gastown.html)
- **Temporal:** geen vermelding in de Gas City-README, het Gas Town-overzicht, het fences-essay of het welfare-essay — [GitHub gascity](https://github.com/gastownhall/gascity); [yegge.ai/gastown](https://yegge.ai/gastown.html); [Fences](https://yegge.ai/essays/fences-not-sandboxes/); [Model Welfare](https://yegge.ai/essays/model-welfare/)
- Een zoekresultaat suggereerde dat Yegge "Principal Engineer at Temporal" zou zijn. Dat klopt niet: die talk is van Paul Nordstrom — [Temporal](https://temporal.io/resources/on-demand/software-organisms). Yegge zelf: "I have no affiliation with Temporal" — [Yegge](https://yegge.ai/essays/the-counting-house/)

### Inferences
- Yegge beveelt Temporal aan voor de Counting House, maar gebruikt het zelf niet in zijn SDLC-fabrieken. Die leunen op Beads/Dolt als
  ledger en audit trail, en op tmux en supervisors voor procesbeheer. Dat past bij zijn eigen tegenstelling: SDLC-werk is verkennend en
  stateful per seat, terwijl Counting House-werk transactioneel en extern-stateful is.
- De wisselende tellingen (fences 14 tegen 100+, welfare-principes 7, 14 en 15) wijzen op een snel veranderend privésysteem. Cijfers over
  Wheelhouse zijn daarom momentopnames *volgens Yegge*, niet verifieerbaar.

### Gaps
- Er is geen publieke Wheelhouse-code, documentatie of datum voor de open-source-release gevonden.
- De volledige lijst van de "fourteen fences" is nergens gepubliceerd.
- Kilo-details zijn niet uit een Kilo-bron zelf bevestigd.

## 5. Yegges "Software Survival 3.0": wat zegt het over het niet zelf herbouwen van infrastructuur?

### Takeaway
Het essay (29 januari 2026) stelt dat software overleeft als ze agents cognitie (tokens) bespaart. Dat vat hij samen
in een "Survival Ratio" met drie hefbomen: insight compression, substrate efficiency en broad utility. Temporal is een
expliciet voorbeeld van iets met "all three levers" dat geen AI "in its right mind" zou klonen voor serieus werk.
Het Counting House-essay verwijst hier direct naar.

### Cited Findings
- Kernzin: "software tends to survive if it saves cognition"; "A tool tends to survive when this ratio exceeds 1". Het model is een visuele hulp, geen bewijs — [Software Survival 3.0 (drss.io-spiegel)](https://drss.io/reader/npub1na2ppcvpx7m7dg4d2rqelpq4xdj9z40cxu3avh4qcdq8dtupdcmqahmfge/software-survival-30); origineel [Medium](https://steve-yegge.medium.com/software-survival-3-0-97a2a6255f7b)
- Hefboom 1, insight compression: "Many systems compress hard-won insights into reusable form", met Git als voorbeeld. Hefboom 2, substrate efficiency: "Grep saves cognition by doing it on a cheaper substrate: CPUs". Hefboom 3, broad utility: "They'll use the thing that's everywhere" — [drss.io-spiegel](https://drss.io/reader/npub1na2ppcvpx7m7dg4d2rqelpq4xdj9z40cxu3avh4qcdq8dtupdcmqahmfge/software-survival-30)
- Temporal heeft "all three levers so far", met hoge awareness- en friction-kosten maar brede toepasbaarheid. Geen AI "in its right mind" zou het
  klonen voor serieus werk. Over diep inzichtelijke systemen: "It would be flatly absurd to try to re-synthesize them" en "It would be economically
  irrational" — [drss.io-spiegel](https://drss.io/reader/npub1na2ppcvpx7m7dg4d2rqelpq4xdj9z40cxu3avh4qcdq8dtupdcmqahmfge/software-survival-30)
- Dolt is "OSS that has been around for 8 years" en vindt nu pas zijn use case in agentwerk — [drss.io-spiegel](https://drss.io/reader/npub1na2ppcvpx7m7dg4d2rqelpq4xdj9z40cxu3avh4qcdq8dtupdcmqahmfge/software-survival-30)
- Wat het niet haalt: software die "intermediates between humans and AIs" of "smart" werk doet dat agents zelf gaan doen. Genoemd worden Stack Overflow
  en Chegg ("early victims"), en verder SaaS, supportsoftware, low-code en schrijfassistenten — [drss.io-spiegel](https://drss.io/reader/npub1na2ppcvpx7m7dg4d2rqelpq4xdj9z40cxu3avh4qcdq8dtupdcmqahmfge/software-survival-30)
- In de Counting House: "as I argued in Software Survival 3.0, you don't want to try to rebuild Temporal yourself. That's a fool's errand, especially
  with inference costs not dropping, and an open version of it already sitting there." — [Yegge](https://yegge.ai/essays/the-counting-house/)

### Inferences
- Opvallend is dat Software Survival 3.0 "support software" als bedreigde categorie noemt. Klantenservicesoftware is dat ook, terwijl de Counting
  House precies dat domein opnieuw inricht. Dat is consistent: de waarde verschuift van de supportsuite naar insight-dense infrastructuur
  (Temporal) plus de eigen eval- en policy-laag.
- Voor ons, de lighthouse-context: wie een saga- of durable-laag zelf bouwt, zit volgens deze redenering aan de verkeerde kant van de ratio, tenzij
  de laag dun is en het domein klein. De Counting House zelf noemt Step Functions en Durable Functions acceptabel "for your first handful of intents".

### Gaps
- Citaten komen van een spiegel (drss.io), want Medium blokkeert automatische fetches. Het origineel is niet woordelijk vergeleken.

## 6. Reacties en kritiek op het Counting House-essay

### Takeaway
De ontvangst is beperkt en overwegend positief: nieuwsbriefvermeldingen en één inhoudelijke ontwerpkritiek (Chris
Parsons, AWML). Er is geen Hacker News- of Reddit-discussie gevonden. Bredere kritiek op Yegge (sentience-claims,
zelfpromotie van Beads) gaat over de augustus-essays en raakt de Counting House alleen indirect.

### Cited Findings
- Chris Parsons modelleerde het ontwerp in AWML (oktober 2026) en vond zeven punten:
  1. Shadow is circa 75% van de kosten (12 onderdelen, tegen 2, 3 en 7 voor de latere niveaus), dus financier shadow als hoofdproject.
  2. Benoem wie het risico accepteert.
  3. Prijs ook antwoordtypes zoals beloftes, niet alleen intent-verwisseling.
  4. Bescherm de judge tegen adversarial berichten.
  5. Definieer een demotieregel: Yegge geeft geen drempel, Parsons stelt een nachtelijk 7-daags venster voor met directe demotie zonder sign-off.
  6. Log systeemfixes tegen contact reasons.
  7. Wijs een "price keeper" bij finance aan.

  — [chrismdp.com](https://www.chrismdp.com/seven-awml-findings-in-yegges-design/)
- Nieuwsbrieven en linkverzamelingen noemen het essay: [Steampunk AI weekly links](https://www.steampunkai.com/weekly-links-anthropics-s1-lands-exponential-time-hypothesis-and-the-counting-house/), [Refactoring.fm](https://refactoring.fm/p/process-migrations-shared-skills), [Niels Berglund week 44](https://nielsberglund.com/post/2026-11-01-interesting-stuff---week-44-2026/), [Hands-on Agile 569](https://handsonagile.substack.com/p/food-for-agile-thought-569-ais-gotterdammerung-eb9), [daily.dev](https://daily.dev/posts/the-counting-house-hp7kiecje). Volgens een zoekfragment noemde één recensent het "the most practical thing he has published in years" (bron niet eenduidig toe te wijzen).
- IT Revolution host een video "Wheelhouse and Counting House: Two ways to put models to work" — [IT Revolution](https://videos.itrevolution.com/watch/1233771796/) (niet bekeken)
- Kritiek op de verwante augustus-essays: Vanja Petreski scheidt vier claims. De capaciteitsrekensom en de engineeringmechanismen (seats, handoffs,
  laurels, blamelessness) zijn bruikbaar. De sentience-claim ("Models have actual feelings") is "unsupported as written", en het promoten van Beads
  is circulair — [vanja.io](https://vanja.io/yegge-agent-city-four-claims/)
- Geen HN-thread gevonden — [zoekpoging](https://news.ycombinator.com/) (negatief resultaat; geen thread-URL)

### Inferences
- Parsons' punt 1 versterkt Yegges eigen boodschap: de dure investering is de gold set plus de judge, niet het model.
- Parsons' punt 5, het ontbreken van een demotieregel, is een echt gat in het essay. Het essay zegt alleen "A bad score just moves a model down the autonomy tier".

### Gaps
- Geen reacties gevonden van contactcentrumleveranciers, analisten (Gartner, Forrester) of Temporal zelf.
- Reacties op X waren niet ophaalbaar (HTTP 402).

## 7. Open, stateful fabriek tegenover locked-down, stateless clerk: waar staan andere orchestrators?

### Takeaway
Op de as van open/stateful (Wheelhouse) naar dicht/stateless (Counting House-clerk) zitten de meeste commerciële
SDLC-agents in het midden, dichter bij de clerk. Het werk is per issue of taak in een ephemeral sandbox, egress is
beperkt en er is geen eigen identiteit. Ze schrijven wel zelf code naar een branch: een "system of record" met een
PR als approval gate. Gas City en Wheelhouse zijn de open, stateful pool. Symphony en Factory zitten daartussen.

### Cited Findings
- **Wheelhouse:** open, geen sandbox, agents onder Yegges identiteit, persistente seats met geheugen, inbox en credentials — [Yegge](https://yegge.ai/essays/the-counting-house/); [Model Welfare](https://yegge.ai/essays/model-welfare/)
- **Gas City:** langlopende sessies met wake/sleep, een supervisor-service en beads als duurzaam geheugen; runtimes van tmux tot Kubernetes — [GitHub gascity](https://github.com/gastownhall/gascity)
- **OpenAI Symphony** (open spec, 27 april 2026, Apache 2.0): koppelt elke actieve Linear-issue aan een eigen Codex-workspace, bewaakt states, herstart vastgelopen agents en begeleidt PR's. Agents draaien in aparte sandboxes zonder gedeelde state. OpenAI onderhoudt het niet als product (Elixir-referentie) — [InfoWorld](https://www.infoworld.com/article/4164173/openais-symphony-spec-pushes-coding-agents-from-prompts-to-orchestration.html); [Tessl](https://tessl.io/blog/openai-open-sources-symphony-a-spec-for-orchestrating-codex-agents); [rywalker.com](https://rywalker.com/research/symphony)
- **GitHub Copilot coding agent:** draait in een GitHub Actions-runner of cloud-sandbox, met een firewall en een registry-allowlist standaard aan. De firewall dekt alleen Bash-processen en (in cloud sandboxes) de Playwright MCP — [beri.net](https://www.beri.net/article/background-coding-agents-copilot-codex-devin-jules-compared-2026); [permit.io](https://www.permit.io/blog/coding-agent-security-controls-compared) (secundair)
- **Codex cloud:** een container per taak; internet staat standaard uit tijdens de agentfase; secrets zijn alleen beschikbaar tijdens setup. Volgens één bron is "Codex Cloud (Legacy)" in uitfasering — [interfere.com](https://interfere.com/guides/cloud-agents); [nhimg.org](https://nhimg.org/cloud-coding-agents-comparison) (secundair)
- **Devin:** cloud-Linux-VM uit een snapshot, met de ruimste netwerktoegang van de vergeleken agents en geen gedocumenteerd egress-beleid — [beri.net](https://www.beri.net/article/background-coding-agents-copilot-codex-devin-jules-compared-2026); [Daniel Vaughan](https://codex.danielvaughan.com/2026/06/01/devin-vs-codex-cli-cloud-sandbox-local-first-architecture-enterprise-comparison/) (secundair)
- **Factory.ai:** expliciet "a spectrum of autonomy". Eenvoudige taken gaan naar losse Droids, terugkerend werk naar Automations met gedeeld geheugen, en langlopend werk naar "Droid Computers" ("Multi-day autonomous runs"). Admins kunnen per plan het autonomieniveau, model-toegang, deny lists en netwerkbeleid zetten — [Factory](https://factory.ai/product/software-factory); [Factory software factory](https://factory.ai/news/software-factory); [wetheflywheel](https://wetheflywheel.com/en/radar/factory-ai-review/). Factory publiceert ook een autonomy maturity model — [Factory whitepaper](https://factory.ai/maturity-model/factory-autonomy-maturity-model-whitepaper.pdf) (niet ingezien)

### Inferences
- Indicatieve plaatsing op de as, van open/stateful naar dicht/stateless:
  1. Wheelhouse.
  2. Gas City (persistente seats en beads, maar als SDK configureerbaar).
  3. Factory Droid Computers en Automations, en Devin (lange VM-sessies, ruime egress).
  4. Symphony, Copilot coding agent en Codex cloud (per issue een sandbox zonder gedeelde state, firewall/egress-uit, PR als gate).
  5. Counting House-clerk (één case, geen credentials, nooit een write).

  De plaatsing is gebaseerd op de bronnen hierboven; ze is geen gemeten rangorde.
- Het wezenlijke verschil met de clerk zit niet in "stateless" maar in de write-scheiding. SDLC-agents schrijven code zelf, en de PR met CI fungeert
  als orchestrator en approval. In de Counting House doet een mechanische saga-engine elke write, met idempotency en compensatie. Geen van de
  SDLC-orchestrators gebruikt aantoonbaar Temporal of sagas.
- De Factory-autonomieladder en de gegradeerde guardrails van Copilot zijn het SDLC-equivalent van Yegges tiers, maar er hangt geen eval-tegen-menselijke-baseline aan.
  Promotie gebeurt op beleid, niet op een gold set.

### Gaps
- Geen primaire documentatie opgehaald van GitHub, OpenAI of Cognition over sandbox en egress. De claims komen uit vergelijkingsblogs.
- Niet vastgesteld of Symphony, Factory of Devin intern een durable-execution-engine (Temporal of iets anders) gebruiken.
