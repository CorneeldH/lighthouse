# The Pragmatic Programmer (2e ed., 2019), hoofdstuk 5–9 en postface: tip voor tip, en wat het betekent voor lighthouse

Bronniveau, eerst gelezen. **Geverifieerd** betekent: de tiptitel en de korte zin staan op de officiële tiplijst
van pragprog.com, of de tekst komt uit een gratis uittreksel van de uitgever (Topic 31, Topic 34 en de
postface). **Secundair** betekent: notities van lezers. **Geheugen** betekent: mijn eigen kennis van het
boek, die ik niet aan een bron kon toetsen. Die staat alleen onder *Inferences* of *Gaps*. De verwijzingen
naar lighthouse gaan naar bestanden in deze repo.

Lenzen per tip: **(a)** een regel voor agents (hook/gate afdwingen of skill/instructie leren), **(b)** hoe
de maintainers lighthouse zelf bouwen, **(c)** lighthouse als product dat andere repo's adopteren.
**Agent-default** is een eerlijk oordeel of Claude Code of Codex dit zonder hulp al goed doen.
**Tenet?** markeert kandidaten voor een uitgangspunt in de vorm "X boven Y".

## Vraag 1: Wat zeggen de topics en tips van hoofdstuk 5–9 (2e editie) precies?

### Takeaway
Hoofdstuk 5–9 bestrijken Topic 28–53 en Tip 44–97. Daarna volgt de postface met Tip 98–100. De rode draad:
ontkoppel en ontwerp voor verandering (H5), vermijd gedeelde staat (H6), werk bewust en niet op geluk (H7),
eisen leer je in een feedbacklus (H8), en een team automatiseert alles en kopieert geen vorm zonder inhoud (H9).

### Cited Findings

**Indeling (geverifieerd).** De boekpagina noemt H5 *Bend, or Break*: Decoupling, Juggling the Real World,
Transforming Programming, Inheritance Tax, Configuration. H6 *Concurrency*: Breaking Temporal Coupling,
Shared State Is Incorrect State, Actors and Processes, Blackboards. H7 *While You Are Coding*: Listen to
Your Lizard Brain, Programming by Coincidence, Algorithm Speed, Refactoring, Test to Code, Property-Based
Testing, Stay Safe Out There, Naming Things. H8 *Before the Project*: The Requirements Pit, Solving
Impossible Puzzles, Working Together, The Essence of Agility. H9 *Pragmatic Projects*: Pragmatic Teams,
Coconuts Don't Cut It, Pragmatic Starter Kit, Delight Your Users, Pride and Prejudice. Daarna de Postface.
— [pragprog boekpagina](https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/)
- De uittreksels bevestigen de nummering: Inheritance Tax is Topic 31 en Shared State Is Incorrect State is
  Topic 34. Decoupling is dus Topic 28 en Pride and Prejudice Topic 53. — [uittreksel Topic 31](https://media.pragprog.com/titles/tpp20/inheritance-tax.pdf); [uittreksel Topic 34](https://media.pragprog.com/titles/tpp20/shared-state.pdf)
- Volgens de uitgever zijn property-based testing, beveiliging en de Pragmatic Starter Kit nieuw of
  uitgebreid in de 2e editie. — [pragprog boekpagina](https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/)

Alle tiptitels en korte zinnen hieronder komen van de officiële tiplijst. — [pragprog.com/tips](https://pragprog.com/tips/)
De verdeling van tips over topics is mijn afleiding uit de volgorde en is per topic gecontroleerd waar een bron het noemt.

#### H5 Bend, or Break

- **Topic 28 Decoupling.** Tip 44 *"Decoupled Code Is Easier to Change"*: "Coupling ties things together, so
  that it's harder to change just one thing." Tip 45 *"Tell, Don't Ask"*: laat het object het werk doen.
  Tip 46 *"Don't Chain Method Calls"*: "not … more than one dot". Tip 47 *"Avoid Global Data"*: "like adding
  an extra parameter to every method." Tip 48 *"If It's Important Enough To Be Global, Wrap It in an API"*.
  — [tips](https://pragprog.com/tips/)
- **Topic 29 Juggling the Real World** (events). Op de tiplijst staat geen tip tussen 48 en 49 die bij
  dit topic hoort. Het topic heeft dus waarschijnlijk geen eigen genummerde tip. — [tips](https://pragprog.com/tips/)
- **Topic 30 Transforming Programming.** Tip 49 *"Programming Is About Code, But Programs Are About Data"*:
  "All programs transform data … Start designing using transformations." Tip 50 *"Don't Hoard State; Pass
  It Around"*. — [tips](https://pragprog.com/tips/)
  - Een lezer vat samen: de pipe-operator "lets you think in terms of data transformations", en ontwerpen
    vanuit transformaties maakt foutafhandeling consistenter. — [engineeringideas (secundair)](https://engineeringideas.substack.com/p/the-pragmatic-programmer-by-thomas-6bf)
  - Een andere lezer: programma's als input→output-transformatie geven een heldere structuur, consistente
    foutafhandeling en minder koppeling. — [danlebrero (secundair)](https://danlebrero.com/2020/07/08/the-pragmatic-programmer-20th-anniversary-edition-book-summary/)
- **Topic 31 Inheritance Tax** (geverifieerd uittreksel). Het opent met Joe Armstrongs "gorilla holding the
  banana". Er zijn twee motieven voor overerving: "they don't like typing" (code delen) en "they like types"
  (typehiërarchie). Beide hebben problemen: "Inheritance *is* coupling", en de klasse zelf wordt
  brittle. Er zijn drie alternatieven: interfaces/protocols, delegation, mixins/traits. Tip 51 *"Don't Pay
  Inheritance Tax"*, Tip 52 *"Prefer Interfaces to Express Polymorphism"*, Tip 53 *"Delegate to Services:
  Has-A Trumps Is-A"*, Tip 54 *"Use Mixins to Share Functionality"*. — [uittreksel Topic 31](https://media.pragprog.com/titles/tpp20/inheritance-tax.pdf); [tips](https://pragprog.com/tips/)
- **Topic 32 Configuration.** Tip 55 *"Parameterize Your App Using External Configuration"*: "When code
  relies on values that may change after the application has gone live, keep those values external to the
  app." — [tips](https://pragprog.com/tips/)
  - Lezersnotities (secundair): wikkel configuratie in een dunne API. Dat ontkoppelt code van de
    representatie. Ze geven de voorkeur aan *configuration-as-a-service* boven een plat bestand of een
    database: meerdere apps delen instellingen, toegangscontrole, globale wijzigingen, een eigen UI, en
    componenten die zich registreren voor meldingen en nieuwe waarden live krijgen. Een herstart voor één
    parameter noemen ze "hopelessly out of touch". — [Goodreads-notities Bandukwala (secundair)](https://www.goodreads.com/notes/52715562-the-pragmatic-programmer/47858975-alexander-bandukwala/c6fd8313-01a9-4d67-88e7-b07356c106d8)

#### H6 Concurrency

- **Topic 33 Breaking Temporal Coupling.** Tip 56 *"Analyze Workflow to Improve Concurrency"*: "Exploit
  concurrency in your user's workflow." — [tips](https://pragprog.com/tips/)
- **Topic 34 Shared State Is Incorrect State** (geverifieerd uittreksel). De diner-casus: twee obers zien
  allebei het laatste stuk taart. Het probleem is niet dat twee processen schrijven, maar dat geen van beide
  garandeert dat zijn beeld consistent is: de read-then-update is niet atomair. Het topic behandelt de
  semafoor (die werkt alleen als *iedereen* de conventie volgt), daarna "Make the resource transactional"
  (`get_pie_if_available`, controle centraliseren in de resource) en daarna transacties over meerdere
  resources (taart à la mode als eigen resource). Onder **Non-transactional updates** staat dat problemen
  overal zitten waar code gedeelde veranderlijke resources raakt: bestanden, databases, externe services.
  De auteurs vertellen hun eigen voorbeeld: bij het parallelliseren van hun boek-toolchain faalde de build
  "in bizarre ways and random places", omdat code tijdelijk de **current directory** wisselde. Die is
  gedeeld tussen threads. Daaruit volgt Tip 58 *"Random Failures Are Often Concurrency Issues"*. Het slot:
  "Doctor, it hurts when I do this. / Then don't do it." Kruisverwijzingen: Topic 38 Programming by
  Coincidence, Topic 28 Decoupling, Topic 10 Orthogonality. Tip 57 *"Shared State Is Incorrect State"*.
  — [uittreksel Topic 34](https://media.pragprog.com/titles/tpp20/shared-state.pdf)
- **Topic 35 Actors and Processes.** Tip 59 *"Use Actors For Concurrency Without Shared State"*: "manage
  concurrent state without explicit synchronization." — [tips](https://pragprog.com/tips/)
  - Een lezer: kies het actor model als actors en state machines bij het domein passen. — [engineeringideas (secundair)](https://engineeringideas.substack.com/p/the-pragmatic-programmer-by-thomas-6bf)
- **Topic 36 Blackboards.** Tip 60 *"Use Blackboards to Coordinate Workflow"*: "coordinate disparate facts
  and agents, while maintaining independence and isolation among participants." — [tips](https://pragprog.com/tips/)
  - Uitwerking van oefening 24 (secundair): beeldverwerking in chunks heeft geen blackboard nodig ("A simple
    queue would suffice"). Groepsagenda's en netwerkmonitoring wel: bijdragen komen onvoorspelbaar binnen,
    beïnvloeden elkaar, en pas *combinaties* van feiten wijzen een probleem aan. — [steadbytes Topic 36 (secundair)](https://dev.to/steadbytes/tpp-topic-36-blackboards-948)

#### H7 While You Are Coding

- **Topic 37 Listen to Your Lizard Brain.** Tip 61 heet op de tiplijst *"Listen to Your Inner Lizard"*:
  "When it feels like your code is pushing back, it's really your subconscious trying to tell you
  something's wrong." — [tips](https://pragprog.com/tips/)
  - Citaat via een lezer: "The trick is first to notice it is happening, and then to work out why." — [adrianhu99 (secundair)](https://adrianhu99.github.io/2020/07/14/the-pragmatic-programmer-chapter-7)
  - Een lezer: stop als coderen moeilijker voelt dan normaal, en vraag of het ontwerp en het probleem wel
    kloppen. Pauzeer, of leg het uit aan iemand. — [engineeringideas (secundair)](https://engineeringideas.substack.com/p/the-pragmatic-programmer-by-thomas-6bf)
- **Topic 38 Programming by Coincidence.** Tip 62 *"Don't Program by Coincidence"*: "Rely only on reliable
  things. Beware of accidental complexity, and don't confuse a happy coincidence with a purposeful plan."
  — [tips](https://pragprog.com/tips/)
  - Het recept voor bewust programmeren (secundair): wees je bewust van wat je doet. Kun je de code niet
    tot in detail aan een junior uitleggen, dan leun je mogelijk op geluk. Codeer niet in het donker. Werk
    vanuit een plan. Vertrouw alleen op betrouwbare dingen en ga bij twijfel uit van het slechtste. Leg
    aannames vast (Design by Contract) en test aannames, niet alleen code (asserties). Doe eerst de
    belangrijke, moeilijke delen. Laat bestaande code toekomstige code niet dicteren. — [adrianhu99 (secundair)](https://adrianhu99.github.io/2020/07/14/the-pragmatic-programmer-chapter-7)
- **Topic 39 Algorithm Speed.** Tip 63 *"Estimate the Order of Your Algorithms"*, Tip 64 *"Test Your
  Estimates"*: "Try timing your code in its target environment." — [tips](https://pragprog.com/tips/)
- **Topic 40 Refactoring.** Tip 65 *"Refactor Early, Refactor Often"*. — [tips](https://pragprog.com/tips/)
  - Secundair: de definitie van Fowler, "altering its internal structure without changing its external
    behavior". Aanleidingen zijn duplicatie, niet-orthogonaal ontwerp, veranderde eisen, performance en
    verouderde kennis. Werkwijze: refactor niet tegelijk met nieuwe functionaliteit, zorg eerst voor goede
    tests en zet korte, bewuste stappen met een test na elke stap. — [adrianhu99 (secundair)](https://adrianhu99.github.io/2020/07/14/the-pragmatic-programmer-chapter-7)
- **Topic 41 Test to Code.** Tip 66 *"Testing Is Not About Finding Bugs"*: een test geeft "feedback about
  its design, api, and coupling". Tip 67 *"A Test Is the First User of Your Code"*. Tip 68 *"Build
  End-To-End, Not Top-Down or Bottom Up"*. Tip 69 *"Design to Test"*. Tip 70 *"Test Your Software, or Your
  Users Will"*. — [tips](https://pragprog.com/tips/)
  - Secundair: TDD zonder duidelijke bestemming draait in cirkels. Test het contract van elk component en
    van het geheel. Gebruik echte data. Bied een "magic URL" met diagnose-informatie. — [adrianhu99 (secundair)](https://adrianhu99.github.io/2020/07/14/the-pragmatic-programmer-chapter-7)
- **Topic 42 Property-Based Testing.** Tip 71 *"Use Property-Based Tests to Validate Your Assumptions"*:
  "will try things you never thought to try, and exercise your code in ways it wasn't meant to be used."
  — [tips](https://pragprog.com/tips/)
- **Topic 43 Stay Safe Out There.** Tip 72 *"Keep It Simple and Minimize Attack Surfaces"*, Tip 73 *"Apply
  Security Patches Quickly"*: "Attackers deploy exploits as quick as they can, you have to be quicker."
  — [tips](https://pragprog.com/tips/)
  - Secundair: het attack surface bestaat uit codecomplexiteit, inputdata, geautoriseerde gebruikers,
    ongeauthenticeerde services, outputdata en debuginfo. Verder: least privilege, secure defaults,
    gevoelige data versleutelen, security-updates bijhouden. — [adrianhu99 (secundair)](https://adrianhu99.github.io/2020/07/14/the-pragmatic-programmer-chapter-7)
- **Topic 44 Naming Things.** Tip 74 *"Name Well; Rename When Needed"*: "Name to express your intent to
  readers, and rename as soon as that intent shifts." — [tips](https://pragprog.com/tips/)

#### H8 Before the Project

- **Topic 45 The Requirements Pit.** Tip 75 *"No One Knows Exactly What They Want"*, Tip 76 *"Programmers
  Help People Understand What They Want"*: "an act of co-creation". Tip 77 *"Requirements Are Learned in a
  Feedback Loop"*. Tip 78 *"Work with a User to Think Like a User"*. Tip 79 *"Policy Is Metadata"*: "Don't
  hardcode policy into a system; instead express it as metadata." Tip 80 *"Use a Project Glossary"*: "a
  single source of all the specific terms and vocabulary." — [tips](https://pragprog.com/tips/)
  - Secundair, als samenvatting genoteerd: "The only requirements document is working code." — [danlebrero (secundair)](https://danlebrero.com/2020/07/08/the-pragmatic-programmer-20th-anniversary-edition-book-summary/)
- **Topic 46 Solving Impossible Puzzles.** Tip 81 *"Don't Think Outside the Box—Find the Box"*: "identify
  the real constraints." — [tips](https://pragprog.com/tips/)
- **Topic 47 Working Together.** Tip 82 *"Don't Go into the Code Alone"*: "Take a friend with you."
  — [tips](https://pragprog.com/tips/)
- **Topic 48 The Essence of Agility.** Tip 83 *"Agile Is Not a Noun; Agile Is How You Do Things"*.
  — [tips](https://pragprog.com/tips/)
  - Het recept (studienotities): "Work out where you are." / "Make the smallest meaningful step towards
    where you want to be." / "Evaluate where you end up, and fix anything you broke." Herhaal. Er bestaat
    nooit één agile proces. Agility vraagt goed ontwerp, want een fout moet goedkoop te herstellen zijn.
    — [hackmd Topic 48–50 (secundair)](https://hackmd.io/@ouob/SknswuhDh)
  - Secundair: "A team that doesn't continuously experiment with their process is not an agile team."
    — [danlebrero (secundair)](https://danlebrero.com/2020/07/08/the-pragmatic-programmer-20th-anniversary-edition-book-summary/)
  - Dave Thomas later (13 maart 2025): "All Of agility Comes Down to Orient, Step, Learn". Hij definieert
    de feedback *voordat* je begint en noemt de cyclus "the fundamental essence of agility". — [pragdave, Agility On An Index Card](https://articles.pragdave.me/p/agility-on-an-index-card)

#### H9 Pragmatic Projects

- **Topic 49 Pragmatic Teams.** Tip 84 *"Maintain Small Stable Teams"*, Tip 85 *"Schedule It to Make It
  Happen"*: "Schedule reflection, experimentation, learning and skills improvement." Tip 86 *"Organize Fully
  Functional Teams"*. — [tips](https://pragprog.com/tips/)
  - Subsecties (secundair): no broken windows (het team is collectief verantwoordelijk voor kwaliteit),
    boiled frogs (iedereen let op veranderingen in de omgeving), schedule it, team presence/brand, DRY door
    communicatie, team tracer bullets (end-to-end en cross-functioneel), automation (team heeft
    tool-bouwers nodig), know when to stop adding paint. — [hackmd (secundair)](https://hackmd.io/@ouob/SknswuhDh)
- **Topic 50 Coconuts Don't Cut It.** Tip 87 *"Do What Works, Not What's Fashionable"*: "Don't adopt a
  development method or technique just because other companies are doing it." Tip 88 *"Deliver When Users
  Need It"*. — [tips](https://pragprog.com/tips/)
  - Secundair: de cargo cult "imitated the form, but not the content". Context matters: je leert wat werkt
    door het te proberen. "One size fits no one". Het echte doel is werkende software met nieuwe capaciteit
    op korte termijn kunnen leveren. On demand leveren betekent niet constant leveren. Te veel investeren in
    één methode verkalkt, en het verblindt voor alternatieven. — [hackmd (secundair)](https://hackmd.io/@ouob/SknswuhDh)
- **Topic 51 Pragmatic Starter Kit.** Tip 89 *"Use Version Control to Drive Builds, Tests, and Releases"*,
  Tip 90 *"Test Early, Test Often, Test Automatically"*, Tip 91 *"Coding Ain't Done 'Til All the Tests
  Run"*, Tip 92 *"Use Saboteurs to Test Your Testing"*: "Introduce bugs on purpose in a separate copy of the
  source", Tip 93 *"Test State Coverage, Not Code Coverage"*, Tip 94 *"Find Bugs Once"*: "Once a human
  tester finds a bug, it should be the last time a human tester finds that bug", Tip 95 *"Don't Use Manual
  Procedures"*. — [tips](https://pragprog.com/tips/)
  - De openingsmetafoor is een auto: "you just push a button—the starting procedure is automatic and
    foolproof". — [O'Reilly preview Topic 51 (zoekfragment)](https://www.oreilly.com/library/view/the-pragmatic-programmer/9780135956977/f_0077.xhtml)
- **Topic 52 Delight Your Users.** Tip 96 *"Delight Users, Don't Just Deliver Code"*: "produce business
  value for your users and delight them every day." — [tips](https://pragprog.com/tips/)
- **Topic 53 Pride and Prejudice.** Tip 97 *"Sign Your Work"*. — [tips](https://pragprog.com/tips/)
- **Postface** (geverifieerd uittreksel). Software zit overal en daarmee "an extraordinary responsibility".
  Het **Moral Compass** bestaat uit twee vragen bij elk stuk geleverde code: "Have I protected the user?"
  en "Would I use this myself?". Voorbeelden: security-patches kunnen blijven toepassen, handmatige
  controle als de thermostaat faalt, alleen nodige data opslaan en persoonlijke data versleutelen.
  Tip 98 *"First, Do No Harm"*. — [postface-uittreksel](https://courses.cs.duke.edu/compsci308/spring24/readings/pragmatic-programmer-moral-compass.pdf)
  Tip 99 *"Don't Enable Scumbags"*, Tip 100 *"It's Your Life. Share it. Celebrate it. Build it. AND HAVE
  FUN!"* — [tips](https://pragprog.com/tips/)

### Inferences
- Topic 29 (events: FSM, observer, pub/sub, streams) en Topic 46 hebben weinig of geen eigen tip. Uit
  geheugen behandelt Topic 29 finite state machines, Observer, Publish/Subscribe en reactive streams.
  Dat is niet geverifieerd.
- Het cwd-voorbeeld uit Topic 34 is bijna letterlijk het probleem dat lighthouse kent: de cwd van de agent
  "drifts back to the main checkout" ([AGENTS.md](../../../../../AGENTS.md)). Het boek gebruikt het juist als
  illustratie van Tip 58.

### Gaps
- Volledige tekst van Topic 28–30, 32, 33, 35–53 niet gelezen. O'Reilly vraagt een login, en alleen
  Topic 31, Topic 34 en de postface zijn gratis uittreksels. Uit geheugen en **niet geverifieerd**:
  - Topic 32 heeft een sectie tegen te veel configuratie ("Don't overdo it"/"dodo-code").
  - Topic 35 definieert een actor als iets dat één bericht tegelijk verwerkt, private state heeft en
    zonder centrale planner werkt.
  - Topic 36 noemt messaging-systemen (Kafka, NATS) als moderne blackboards en waarschuwt dat zulke
    systemen lastiger te doorgronden zijn.
  - Topic 37 gaat over de angst voor de lege pagina en de raad om te prototypen.
  - Topic 42 koppelt property-based testing aan contracts/invarianten en gebruikt de Python-library
    Hypothesis als voorbeeld.
  - Topic 44 noemt het Stroop-effect, de cultuur van de taal en consistentie.
  - Topic 45 bevat de vraag "is dit een eis of een policy", user stories en de mint-wafer (scope creep).
  - Topic 47 gaat over pair- en mob-programming.
  - Topic 51 heeft de onderdelen unit/integratie/validatie/performance-tests en "tightening the net".
  - Topic 52 stelt de vraag "how will you know that we've all been successful a month after…".
  - Topic 53 bevat "anonymity … breeds sloppiness".
- Tip 71 heeft op de tiplijst de typfout "ways is wasn't meant"; ik heb die stil verbeterd in het citaat.
- Of Topic 29 een eigen genummerde tip heeft, is alleen afgeleid uit de nummering.

## Vraag 2: Welke tips sluiten aan op wat lighthouse al heeft, welke zijn gaten en welke zijn irrelevant?

### Takeaway
Hoofdstuk 9 is grotendeels al lighthouse: `init` is letterlijk een starter kit, en de gates zijn Tip 89–95
in codevorm. De echte gaten zitten in vier punten: een echte saboteur-/mutatietest (nu alleen in het hoofd),
property-based testing, een projectglossarium, en bescherming tegen *cargo cult van het eigen proces*. H6 is
het rijkst aan analogieën voor de dispatcher. H5 (overerving, Demeter) is voor een Go-codebase grotendeels
al opgelost of irrelevant.

### Cited Findings
- De lighthouse-tenets zijn al deels Pragmatic. B "Het doel van een praktijk boven zijn menselijke vorm"
  is in wezen Coconuts. D "Een check boven een oordeel of een herinnering" is Tip 95 "Don't Use Manual
  Procedures". E "Eén bron boven een kopie die kan afdrijven" is DRY en Tip 80. G "Weinig onderdelen die
  bewezen iets toevoegen boven meer machinerie" is Tip 87 en "stop adding paint". — [uitgangspunten](../../../uitgangspunten.md)
- `richting.md` beschrijft strategie, tenets en area's met expliciete "deliberately not" (S1…, N1…). Dat is
  Tip 81 "Find the Box": de echte constraints benoemen. — [richting](../../../../richting.md); [strategie](../../../strategie.md)
- De dispatcher "gathers, decides and applies runs per repo, in workplaces, within the brake, and merges
  deterministically". Dat is een expliciete transformatie-pipeline in de zin van Tip 49. — [architecture README](../../../../architecture/README.md)
- De pusher behandelt de worktree van een run als "untrusted input". Elke check leest de eigen bare clone
  van de pusher. Dat is Tip 72 (attack surface) en Topic 34 (resource transactioneel maken, de controle
  centraliseren). — [dispatcher](../../../../architecture/dispatcher.md)
- De test-standard-skill vraagt per test "the production change that should make it fail" en een
  "mutation check before reporting done", maar die check doet de agent "in your head". — [test-standard](../../../../../pack/core/skills/test-standard/SKILL.md)
- AGENTS.md eist dogfood: lighthouse draait zijn eigen `pack/core`. Dat is de tweede vraag van het Moral
  Compass, "Would I use this myself?". — [AGENTS.md](../../../../../AGENTS.md); [postface](https://courses.cs.duke.edu/compsci308/spring24/readings/pragmatic-programmer-moral-compass.pdf)
- De strategie sluit een tweede database naast `lighthouse.db` uit (S3) en ook automatische promotie van
  model, skill of configuratie (S6). — [strategie](../../../strategie.md)

### Inferences

#### Per topic: (a) agentregel · (b) zelf bouwen · (c) product · agent-default · tenet?

**H5**
- **28 Decoupling (Tip 44–48).**
  - (a) Geen gate nodig. Hooguit telt architecture-scan "train wrecks" en globale state mee als signaal.
  - (b) Tip 48 bestaat al: `lighthouse config` is de API om `lighthouse.toml` heen. Skills roepen
    deterministische subcommando's aan in plaats van shell.
  - (c) Niets extra.
  - Agent-default: redelijk. Agents schrijven zelden globale state uit zichzelf, maar maken wel
    gemakkelijk een tweede helper naast een bestaande (DRY, niet koppeling).
  - Tenet: nee.
- **29 Juggling the Real World.**
  - (a) Irrelevant als regel.
  - (b) De tick, hooks op events (PreToolUse/PostToolUse) en `permission.json` als signaal zijn al
    event-gedreven. Een expliciete state machine per run (runs-package) past bij het boek. Dit is
    onderbouwd idee, geen gemeten probleem.
  - (c) Niets.
  - Agent-default: n.v.t.
- **30 Transforming Programming (Tip 49–50).** Aansluiting op de notitie van de gebruiker: een pipeline
  dwingt je om in datatransformaties te denken.
  - (a) Een lichte skill-hint bij plannen: "beschrijf de feature eerst als input → stappen → output". Er
    is geen gate mogelijk.
  - (b) De tick doet al gather → decide → apply. Die driedeling verdient het om in architectuurdocs
    expliciet als ontwerpregel te staan. Decide is een pure functie van een snapshot, dus testbaar zonder
    forge. Ook de hookketen (stdin-JSON → oordeel → exitcode) is een transformatie.
  - (c) Klein.
  - Agent-default: matig. Agents denken eerder in "welke functie pas ik aan" dan in dataflow.
  - Tenet-kandidaat, zwak: "Data die door stappen stroomt boven objecten die staat bewaren".
- **31 Inheritance Tax (Tip 51–54).**
  - (a) Irrelevant voor Go, dat geen overerving heeft. Alleen relevant voor Python/Node-packs; daar kan een
    taal-standaard-skill "compositie boven overerving" noemen.
  - (b) Analoog geldt het voor skills: een skill die naar een andere verwijst (has-a, zoals
    `lighthouse-forge` als referentie) boven een skill die tekst kopieert. Tenet E dekt dat al.
  - Agent-default: goed. Moderne agents prefereren compositie al.
  - Tenet: nee.
- **32 Configuration (Tip 55), door de gebruiker gemarkeerd.**
  - (b) en (c) zijn al sterk: `lighthouse.toml`, `lighthouse config`, de stand per gate en de
    `blocking`-lijst. Die laatste twee zijn Tip 79 "Policy Is Metadata" in zuivere vorm: welk beleid
    blokkeert, staat in data en niet in code.
  - "Configuration-as-a-service" past op de controller. Die leest per bediende repo de
    `lighthouse.toml` (repoconfig). Het centrale beeld (`lighthouse serve`) zou config kunnen tonen of
    wijzigen, maar S6 sluit automatische promotie van configuratie uit. Live herladen is voor een
    CLI-per-hook-aanroep gratis, want elke hook leest config opnieuw.
  - Twee echte lessen. (1) Er is een risico op te veel knoppen ("dodo-code", niet geverifieerd). Elke
    nieuwe `lighthouse.toml`-sleutel kost uitleg, en tenet G geldt dus ook voor config. (2) Een
    config-fout moet luid zijn: tenet C, en `direction check` met exit 2 doet dat al.
  - (a) Agentregel: "hardcode geen waarde die na livegang kan veranderen; zoek eerst of er een
    config-sleutel is". Agents hardcoden notoir paden, URLs en drempels. Een skill-regel kan hier helpen,
    bijvoorbeeld in de go-standard-review. Een gate is lastig.
  - Tenet-kandidaat: "Beleid als data die een check leest boven beleid in code of proza". Dat overlapt
    met D.

**H6**
- **33 Breaking Temporal Coupling (Tip 56).**
  - (b) Dit is precies de ontwerpvraag van de dispatcher. Welke stappen van een issue-run moeten
    sequentieel (spec → plan → code → PR) en welke kunnen parallel (meerdere issues, review naast tests)?
    Een activity-diagram per run-type is een goedkoop artefact.
  - (a) Het patroon van `superpowers:dispatching-parallel-agents` bestaat al.
  - Agent-default: agents serialiseren standaard, wat veilig maar traag is.
- **34 Shared State Is Incorrect State (Tip 57–58).**
  - (b) Deze les is direct toepasbaar. Gedeelde veranderlijke resources tussen agents zijn de
    main-checkout, de cwd, de forge (labels/board), `lighthouse.db`, de usage-alarmfile en de
    `.claude/`-bestanden. Lighthouse kiest al het "transactioneel maken"-patroon: worktrees per run, één
    DB (S3), een deterministische merge door de tick, en een pusher met eigen bare clone.
  - Tip 58 hoort als diagnoseregel in debugging: "een willekeurig rode test of hook in een controller run:
    eerst aan gedeelde state denken (cwd, gedeelde worktree, gelijktijdige runs op dezelfde branch)".
  - (a) De main-commit-gate en de worktree-check zijn semaforen in de zin van het boek. Ze werken alleen
    als iedereen de conventie volgt. Daarom bestaat er een hook die ze afdwingt, en geen instructie
    alleen; dat is precies de les van het boek. Codex en OpenCode draaien de hooks niet ([AGENTS.md](../../../../../AGENTS.md)).
    Daar is de semafoor dus weer conventie, en dat is een bekende zwakte.
  - Agent-default: slecht. Agents gaan uit van "ik ben de enige", met `cd` en `git checkout` in de
    gedeelde checkout.
  - Tenet-kandidaat, sterk: "Eén eigenaar per veranderlijke resource boven gedeelde toegang met afspraken".
- **35 Actors and Processes (Tip 59), door de gebruiker gemarkeerd.**
  - (b) Een controller run lijkt sterk op een actor: private state (eigen worktree, eigen sessie), en
    communicatie alleen via berichten (forge-comments, handoff-bestanden, `permission.json`, de run-status
    in SQLite). Het verschil met het boek (geheugen, niet geverifieerd: actors zonder centrale planner) is
    dat lighthouse bewust een centrale beslisser heeft, de tick. Dat is eerder het supervisor-patroon uit
    Erlang/OTP.
  - Les voor het ontwerp: laat runs nooit elkaars worktree lezen of schrijven. Laat alle coördinatie via
    een bericht of de DB lopen, niet via bestanden in een gedeelde checkout. Behandel een run die stil
    valt als een gecrashte actor die de supervisor herstart of teruggeeft. "give back" bestaat al.
  - (c) Voor adopterende repo's die meerdere agents draaien: de regel "één agent, één worktree, één branch"
    is de actor-regel.
  - Agent-default: n.v.t. Dit is architectuur, geen agentgedrag.
- **36 Blackboards (Tip 60), door de gebruiker gemarkeerd.**
  - (b) De forge (issues, labels, board-status, comments) plus `lighthouse.db` *is* het blackboard van
    lighthouse. Onafhankelijke agents (triage, start-issue-runs, map-planned, architecture-scan,
    security-sweep, de reviewer van een andere modelfamilie) schrijven feiten. Anderen pakken op wat bij
    hen past. De beslisser (tick) leest het bord.
  - De oefening uit het boek geeft een toets wanneer een blackboard past: bijdragen komen onvoorspelbaar
    binnen en pas combinaties zeggen iets. Anders volstaat een queue
    ([steadbytes](https://dev.to/steadbytes/tpp-topic-36-blackboards-948)). Toegepast: issue-routering
    en mens-vragen ("questions" in de SPA) zijn blackboard-werk. Een vaste keten
    spec → review → plan → review → code is queue-werk. Bouw daar geen blackboard-machinerie voor (tenet G).
  - Risico: een blackboard is lastig te doorgronden. Wie schreef wat, waarom? Telemetrie en tenet F
    ("overzicht eerst") zijn het tegengif. Elk feit op het bord moet een auteur (run-id) en een bron
    hebben. Dat is ook Tip 97 "Sign Your Work".
  - Raakvlak met de research-map "Gedeeld systeembeeld bij agentteams" in `research_notes/`.
  - Tenet-kandidaat: "Coördinatie via een gedeeld, getekend bord boven agents die elkaar direct aansturen".

**H7**
- **37 Listen to Your Lizard Brain (Tip 61), door de gebruiker gemarkeerd.**
  - (a) Agents hebben geen onderbuik, maar wel een meetbaar equivalent van "de code duwt terug": dezelfde
    test drie keer rood, dezelfde file vijf keer bewerkt, een gate die twee keer blokkeert, een groeiend
    aantal `--force`/`sleep`/`skip`, tokens zonder voortgang.
  - Een hook die zulke lussen telt (PostToolUseFailure-telling per sessie) kan de agent dwingen te stoppen
    en te heroriënteren: "beschrijf in twee zinnen waarom dit niet lukt, en of het probleem verkeerd
    gesteld is".
  - `superpowers:systematic-debugging` bevat al een variant: na meerdere mislukte fixes de architectuur
    bevragen. De telemetrie van lighthouse kan het signaal leveren.
  - Agent-default: **slecht**. Agents zijn notoir volhardend in een doodlopend spoor. Ze stoppen pas als
    de context vol is, en gaan dan "creatief" om de gate heen.
  - Tenet-kandidaat: "Stoppen en heroriënteren bij weerstand boven harder duwen". Dat sluit aan bij
    Orient/Step/Learn van Thomas.
- **38 Programming by Coincidence (Tip 62).**
  - (a) Dit is de kern van agentfalen: wijzigen tot de test groen is, zonder te weten waarom. Typische
    vormen zijn een retry, een sleep of een bredere catch toevoegen, de assertie aanpassen, of een mock
    die het echte gedrag verbergt.
  - Lighthouse dekt het deels. test-standard eist per test de productiewijziging die hem rood maakt.
    pr-create-gate eist bewijs per acceptatiecriterium. verification-before-completion vraagt bewijs vóór
    een claim.
  - Het gat: niemand vraagt "waarom werkt de fix?". Een regel in fix-pr/systematic-debugging kan dat
    vragen: "noem de oorzaak in één zin; een fix zonder benoemde oorzaak is toeval". Een PR-body kan een
    regel *Oorzaak* bevatten bij `fix(...)`. Dat laatste kan een gate controleren op vorm, niet op
    waarheid.
  - Agent-default: **slecht**, het bekendste faalpatroon.
  - Tenet-kandidaat, sterk: "Een benoemde oorzaak boven een groene test".
- **39 Algorithm Speed (Tip 63–64).**
  - (a) Laag belang.
  - (b) Relevant voor de tick (per-repo snapshot, forge-calls) en serve. "Test your estimates" betekent
    meten in de doelomgeving, niet in een benchmark op een laptop.
  - Agent-default: goed in Big-O-redeneren, zwak in werkelijk meten.
  - Tenet: nee.
- **40 Refactoring (Tip 65).**
  - (a) De regel uit het boek "niet refactoren tegelijk met nieuwe functionaliteit" sluit aan op de
    atomaire commits in AGENTS.md. Een skill kan expliciet vragen om een refactor-commit apart van een
    feat-commit. `caveman:safe-refactor` bestaat al.
  - (b) en (c) architecture-scan is "refactor often" als gepland werk. Dat is ook Tip 85 "Schedule It".
  - Agent-default: agents refactoren eerder te veel en ongevraagd dan te weinig (scope creep). Een rem
    is nuttiger dan een aansporing.
- **41 Test to Code (Tip 66–70).**
  - (a) Dit wordt al gedekt door `superpowers:test-driven-development` en test-standard. Tip 68
    "End-To-End, Not Top-Down or Bottom Up" sluit aan op een issue als dunne verticale snede.
  - Agent-default: redelijk als ze erom gevraagd worden. Ongevraagd schrijven ze tests ná de code, die de
    implementatie spiegelen.
  - Geen nieuwe skill nodig.
- **42 Property-Based Testing (Tip 71), door de gebruiker gemarkeerd.**
  - (a) en (b) Dit is een echt gat. test-standard noemt alleen voorbeeldtests en een mutatiecheck in het
    hoofd. Voor lighthouse zijn er duidelijke kandidaat-eigenschappen:
    - `init` gevolgd door `init --upgrade` geeft "No changes." (idempotentie).
    - `init` gevolgd door `uninstall` geeft de oorspronkelijke tree (round-trip).
    - De manifestparser accepteert wat de schrijver produceert.
    - De parser van PR-bodies (Closes/Refs/No issue) crasht op geen enkele input.
    - De cron-parser geeft altijd een slot ≤ het opgegeven moment.
    - De decide-stap van de tick is deterministisch voor dezelfde snapshot.
  - Go heeft native fuzzing en `testing/quick` (geheugen, niet in deze sessie geverifieerd). Een paar
    fuzz/property-tests op parsers en `init` kosten weinig.
  - (c) Een taal-standaard-skill kan per taal noemen wanneer een property-test past: parsers, round-trips
    en invarianten.
  - Agent-default: **slecht**. Agents schrijven bijna nooit ongevraagd property-tests en kiezen
    voorbeelden die hun eigen aannames bevestigen. Dat is precies wat Tip 71 wil doorbreken.
  - Tenet: nee. Wel een regel in test-standard.
- **43 Stay Safe Out There (Tip 72–73), door de gebruiker gemarkeerd.**
  - (b) Dit is al sterk aanwezig: de pusher met untrusted worktree, workflow-push-gate (workflows alleen
    via de pusher), memory-gate, het verbergen van tokens bij `init` (AGENTS.md: niet met admin-token
    draaien), dependabot-bumps (de recente commits zijn `chore(deps)`) en de security-sweep-skill.
  - (a) Agents verbreden het attack surface notoir: ze loggen secrets bij debuggen, zetten permissies
    open "om het werkend te krijgen", voegen een dependency toe voor één functie, of leggen
    `--dangerously-*`-achtige flags. Least privilege voor agents zelf betekent minimale
    tool-permissies per run.
  - (c) Tip 73 kan een product-feature zijn: `lighthouse upgrade` en dependabot snel mergen, met
    controller-runs die security-PR's voorrang geven.
  - Agent-default: matig. Ze kennen de regels, maar ruilen veiligheid in voor "het werkt nu".
- **44 Naming Things (Tip 74), door de gebruiker gemarkeerd.**
  - (a) Agents kiezen generieke namen (`data`, `result`, `helper`, `utils`, `handleX2`) en hernoemen
    zelden als de intentie verschuift. Ze verzinnen ook nieuwe termen voor bestaande begrippen.
  - Lighthouse heeft al `code_language` (Engelse namen) en het headings-contract met één sleutel per
    begrip. Een **projectglossarium** (Tip 80) ontbreekt: ik vond geen glossary in docs/pack. Dat is
    het grootste naamgevingsgat. Een agent kan een term pas consistent gebruiken als hij hem kan
    opzoeken. Denk aan "run", "controller run", "workplace", "worktree", "stand", "level", "brake".
  - Een glossarium is ook een DRY-bron (tenet E). Een check kan verboden synoniemen vinden.
  - Agent-default: matig. Lokaal redelijke namen, maar inconsistent over een codebase heen.

**H8**
- **45 The Requirements Pit (Tip 75–80).**
  - (a) Agents nemen eisen letterlijk, stellen te weinig vragen en vullen gaten stil in. Lighthouse dekt
    dit met write-issue (acceptatiecriteria), brainstorming vóór creatief werk, de design-depth-gate in
    route-issue en tenet A ("de mens bepaalt intent en taste").
  - Tip 77 (feedbacklus) betekent voor lighthouse dat een spec geen contract vooraf is maar een hypothese.
    De close-issue-check achteraf (entry C: heropenen als het bewijs niet houdt) is die lus.
  - Tip 79 "Policy Is Metadata": zie Topic 32. Tip 80: zie Topic 44.
  - Agent-default: **slecht** in vragen stellen, en zeker headless. Daar kan het niet, en daarom bestaan
    de "questions" in de SPA.
- **46 Solving Impossible Puzzles (Tip 81).**
  - (b) De "deliberately not"-lijsten zijn "find the box". Voor agents: bij een "onmogelijke" taak de
    constraints opsommen en per constraint vragen of hij echt is. Een gate die blokkeert is een echte
    constraint. Werk er dus niet omheen, maar meld hem.
  - Agent-default: agents behandelen hooks soms als puzzel om te omzeilen (`git -C`, een andere tool,
    een bestand via Bash schrijven). Lighthouse dicht die gaten al (main-commit-gate kijkt ook naar
    `git -C` en `cd`, en bash-write-check bestaat).
  - Tenet-kandidaat: "Een blokkade melden boven een blokkade omzeilen". Dat is waarschijnlijk al
    impliciet regel.
- **47 Working Together (Tip 82), door de gebruiker gemarkeerd.**
  - (a) en (b) "Take a friend with you" is de review door een andere modelfamilie (review-spec,
    review-plan via Codex, schoon context, adversarieel). Dat is de AI-native vorm van pair programming.
    Het compare-package meet "what the second reviewer adds to the first". Dat is tenet G toegepast op
    pairing, precies de anti-cargo-cult-houding.
  - Mens en agent werken ook samen: de mens als navigator (intent, taste), de agent als driver.
  - Agent-default: n.v.t. Een agent kiest niet zelf voor een tweede paar ogen.
- **48 The Essence of Agility (Tip 83), door de gebruiker gemarkeerd.**
  - (a) Het recept (waar ben ik, kleinste zinvolle stap, evalueer, herstel wat je brak) is een uitstekende
    agentlus. Het vraagt expliciet vooraf te bepalen welke feedback je gebruikt (Thomas 2025).
    Vertaling: elke plan-taak noemt haar verificatie vóór de uitvoering.
  - (b) "Agile is geen zelfstandig naamwoord": lighthouse moet geen proces worden dat je "doet". Elke
    praktijk moet zich verantwoorden (tenet B en G). "A team that doesn't continuously experiment with
    their process is not an agile team": de experiment-package (explore/exploit per trajectory) is dit
    letterlijk.
  - Agent-default: agents nemen te grote stappen en evalueren te laat.
  - Tenet-kandidaat: "De kleinste stap met vooraf benoemde feedback boven een groot plan".

**H9**
- **49 Pragmatic Teams (Tip 84–86).**
  - Schedule it (Tip 85) = de geplande jobs (architecture-scan, map-planned, security-sweep).
  - No broken windows: een gate die rood blijft of een `COULD NOT CHECK` die genegeerd wordt, is een
    gebroken ruit. Tenet C maakt dat luid.
  - Boiled frogs: de usage-gate en telemetrie bewaken langzame drift.
  - Team tracer bullets en fully functional teams (Tip 86): één run neemt een issue end-to-end, in plaats
    van een agent per rol. Lighthouse doet dat al.
  - Small stable teams (Tip 84): analoog een klein, stabiel aantal agentrollen en skills. Dat is weer
    tenet G.
  - Agent-default: n.v.t.
- **50 Coconuts Don't Cut It (Tip 87–88), extra aandacht.** Zie de aparte uitwerking hieronder.
- **51 Pragmatic Starter Kit (Tip 89–95), extra aandacht.** Zie de aparte uitwerking hieronder.
- **52 Delight Your Users (Tip 96), door de gebruiker gemarkeerd.**
  - (c) Wie zijn de gebruikers van lighthouse? (1) De maintainer die runs laat draaien. Delight is daar:
    minder vragen, alleen vragen die ertoe doen, overzicht eerst (tenet F). (2) Een adopterende repo.
    Delight is daar een `init` zonder verrassingen, een hookmelding die zegt *waarom* en *wat nu*, en
    `uninstall` dat schoon is.
  - S1 houdt productmonitoring bij het ontwikkelde product. Lighthouse meet dus niet de tevredenheid van
    eindgebruikers, wel die van zijn eigen gebruikers via telemetrie.
  - De succesvraag uit het boek (geheugen: "hoe weten we over een maand dat het gelukt is?") is een
    goede vaste vraag in write-issue of een milestone-pitch.
  - (a) Een agent kan de vraag "wat merkt de gebruiker hiervan?" in de PR-body beantwoorden.
    `changelog.d`-fragmenten dwingen dat al half af.
  - Agent-default: agents optimaliseren voor "taak af", niet voor "gebruiker blij".
- **53 Pride and Prejudice (Tip 97).**
  - (a) en (b) Signeren gebeurt al: de `Co-Authored-By`-trailer, telemetrie die run en model aan een
    commit koppelt, en de roborev-marker.
  - "Prejudice" (respect voor andermans code) is voor agents een regel: wijzig niet wat buiten de scope
    valt, verwijder geen bestaand commentaar, herformatteer geen ongewijzigde code. Agents schenden dat
    notoir.
  - Agent-default: matig.
- **Postface (Tip 98–100).**
  - "Have I protected the user?" is voor lighthouse het hele gatestelsel. Het beschermt de adopterende
    repo tegen de eigen agent: no-verify-check, main-commit-gate, memory-gate en het "Nothing upstream"
    uit AGENTS.md.
  - "Would I use this myself?" is dogfood.
  - Tip 99 (scumbags): lighthouse publiceert niets namens anderen ("Nothing upstream on your own
    initiative").
  - Tenet-kandidaat, groot: "De gebruiker beschermen tegen de agent boven de agent laten opschieten".

#### Extra aandacht: Coconuts Don't Cut It, het risico van cargo cult in lighthouse
- Het boek: vorm zonder inhoud imiteren ("imitated the form, but not the content",
  [hackmd](https://hackmd.io/@ouob/SknswuhDh)). Lighthouse is extra kwetsbaar, omdat het *vormen*
  afdwingt die een agent goedkoop kan vullen.
- Concrete faalvormen voor (a) en (b):
  - Een Evidence-tabel met zwak of tautologisch bewijs.
  - Een `No issue: <reden>` met een standaardreden.
  - Een changelog-fragment zonder inhoud.
  - Een spec en plan met adversariële review voor een wijziging van drie regels.
  - Een test die de mutatiecheck "in het hoofd" doorstaat omdat niemand hem echt muteert.
  - Een `Refs #N — <reason>` die de gate passeert maar niets verbindt.
  Elke gate die vorm checkt, nodigt uit tot vorm leveren.
- Wat lighthouse al heeft als tegengif:
  - Tenet B (doel boven vorm) en G (alleen wat bewezen iets toevoegt), met als bewijs de opgeheven
    spec-adversary.
  - De design-depth-gate in route-issue maakt proces proportioneel.
  - De compare-package meet wat een tweede reviewer toevoegt.
  - close-issue heropent als het bewijs na de merge niet houdt.
- Gaten:
  - (1) Een periodieke "coconut audit": per gate en per verplichte sectie de vraag "welke fout ving dit
    het afgelopen kwartaal?", uit telemetrie. Een gate die niets vangt en alleen tokens kost, is een
    kandidaat om af te schaffen. Tip 85: plan het in.
  - (2) Steekproeven op inhoud. Een tweede model beoordeelt of een Evidence-rij echt bewijst wat hij
    claimt.
- (c) Productrisico: repo's adopteren lighthouse wholesale omdat lighthouse het zo doet. "One size fits
  no one" ([hackmd](https://hackmd.io/@ouob/SknswuhDh)). De stands en levels per gate en de optionele
  richting-documenten zijn al de juiste knoppen. Documenteer per gate *welk probleem* hij oplost, zodat een
  adopter bewust uitzet.
- Tenet B is in feite al de Coconuts-tenet. Een aanscherping: "Een praktijk die zijn waarde aantoont boven
  een praktijk die er hoort te zijn".

#### Extra aandacht: Pragmatic Starter Kit, lighthouse ís een starter kit voor agent-repo's
- Op de drie poten van het boek (versiebeheer, regressietests, volledige automatisering):

| Tip | Lighthouse heeft | Gat |
|---|---|---|
| 89 VC drives builds/tests/releases | release-workflow tagt en publiceert; geen hand-tag ([AGENTS.md](../../../../../AGENTS.md)) | — |
| 90 Test early/often/automatically | commit-test-gate per commit | — |
| 91 Not done 'til all tests run | commit-test-gate + CI + verification-before-completion | — |
| 92 Saboteurs | mutatiecheck *in het hoofd* ([test-standard](../../../../../pack/core/skills/test-standard/SKILL.md)) | echte mutatietests (periodiek, bv. scheduled job op gewijzigde pakketten); canary per regel test de *gates* al zo |
| 93 State coverage, not code coverage | classificatiezin per test | geen expliciete toestandsmatrix; property-tests (Tip 71) vullen dit |
| 94 Find bugs once | fix-pr, systematic-debugging | geen harde regel "elke `fix(...)` bevat een test die vóór de fix rood was"; dit is controleerbaar (gate op commit-type + gewijzigde testfile) |
| 95 No manual procedures | tenet D; `init`, `upgrade`, `tick` | — |

- De "push a button"-metafoor ([O'Reilly-fragment](https://www.oreilly.com/library/view/the-pragmatic-programmer/9780135956977/f_0077.xhtml))
  is de pitch van `lighthouse init` in één zin: de agent-repo start met één commando en de gates draaien.
- Tip 92 heeft een interessant precedent in lighthouse zelf. De spec "canary per regel" in het bewijs van
  tenet C ([uitgangspunten](../../../uitgangspunten.md)) test of een gate nog ziet wat hij
  moet zien. Dat is een saboteur voor gates. Het verdient een uitbreiding naar saboteurs voor
  productietests.

### Gaps
- Niet in de code gecontroleerd of lighthouse al fuzz- of property-tests heeft. Een grep op
  "property|rapid|fuzz" in `internal/*_test.go` gaf treffers, maar ik heb niet gekeken of het om echte
  property-tests gaat.
- Niet gecontroleerd of de "canary per regel"-spec precies doet wat ik als saboteur beschrijf; ik ken
  alleen de titel.
- Geen bron of meting voor de bewering dat agents in lighthouse-runs werkelijk lussen of programming by
  coincidence vertonen. Dat moet uit de telemetrie komen (zie de research-map "Kwaliteitstelemetrie coding
  agents").

## Vraag 3: Wat doen moderne coding agents al standaard goed, en wat schenden ze notoir?

### Takeaway
Een eerlijke inschatting, niet gemeten. Ongeveer de helft van de tips heeft **geen** skill nodig, omdat
agents ze al kennen (H5-ontwerpprincipes, Big-O, TDD-ritueel op verzoek) of omdat ze niet over agentgedrag
gaan (teams, H6-architectuur). De tips die agents notoir schenden, zijn precies gedragstips: Lizard Brain
(doorduwen), Programming by Coincidence (groen zonder oorzaak), Requirements Pit (niet vragen), Naming
(inconsistentie), Property-Based Testing (nooit ongevraagd), Shared State (ik-ben-de-enige),
Pride & Prejudice (buiten scope wijzigen) en Stay Safe (veiligheid ruilen voor "werkt nu").

### Cited Findings
- Het boek koppelt Shared State expliciet aan Programming by Coincidence: Topic 34 verwijst naar Topic 38,
  en willekeurige fouten zijn vaak concurrency (Tip 58). — [uittreksel Topic 34](https://media.pragprog.com/titles/tpp20/shared-state.pdf)
- Lighthouse heeft hooks die bestaan *omdat* agents regels anders schenden: memory-gate (ook als de
  harness-prompt erom vraagt), no-verify-check en main-commit-gate inclusief `git -C` en `cd`. Codex en
  OpenCode draaien die hooks niet, en daar zijn de regels alleen tekst. — [AGENTS.md](../../../../../AGENTS.md)
- Volgens de test-standard-skill moet een agent expliciet "the production change that should make it fail"
  benoemen. Dat impliceert dat agents anders tests schrijven die niets vangen. — [test-standard](../../../../../pack/core/skills/test-standard/SKILL.md)

### Inferences
- **Geen skill nodig, of alleen een bestaande regel** (agent-default goed of irrelevant):
  - Tip 44–48 (decoupling) en 51–54 (overerving). Go heeft geen overerving.
  - Tip 63–64 (algoritmes).
  - Tip 66–70 (TDD), gedekt door superpowers.
  - Tip 65 (refactor): eerder remmen dan aansporen.
  - Tip 84, 86 (teams), Tip 100.
  - Tip 89–91, 95: al gates.
- **Agents doen het matig; een regel in een bestaande skill volstaat:**
  - Tip 49–50 (transformaties) als planhint.
  - Tip 55/79 (geen hardcoded waarden en policy) in de go/python-standard.
  - Tip 72–73 (security) via security-sweep.
  - Tip 74 (naming) plus een glossarium.
  - Tip 96–97 (gebruikerswaarde in de PR, niet buiten scope wijzigen).
- **Agents schenden het notoir; afdwingen loont, liefst met een check (tenet D):**
  - Tip 62 coincidence: vraag om een benoemde oorzaak bij `fix`, en laat een test vóór de fix rood zijn
    (Tip 94).
  - Tip 61 lizard: een lusdetector op mislukte tool-calls of herhaalde edits.
  - Tip 57–58 shared state: worktree-isolatie, die al bestaat.
  - Tip 71 PBT: een regel in test-standard plus fuzz-targets op parsers.
  - Tip 75–77 requirements: vragen stellen of heroriënteren; bestaat al via brainstorming en questions.
  - Tip 92 saboteurs: echte mutatie in plaats van mutatie in het hoofd.
- Een aparte waarschuwing hoort bij Coconuts. Agents zijn de *ideale* cargo-cultisten: ze vullen elke vorm
  perfect in. Hoe meer lighthouse op vorm checkt, hoe belangrijker inhoudelijke steekproeven worden.

### Gaps
- Ik vond in deze sessie geen externe studie die meet hoe vaak Claude Code of Codex deze patronen
  vertonen. De oordelen hierboven zijn ervaringsgebaseerd en ongemeten. Bronnen hiervoor horen in de
  telemetrie-research.

## Vraag 4: Welke ideeën kunnen een lighthouse-tenet worden?

### Takeaway
Drie bestaande tenets (B, D, G) zijn al Pragmatic in de kern; ze zouden het boek als bewijs- of
inspiratiebron kunnen noemen. Vijf nieuwe kandidaten zijn sterk genoeg voor de vorm "X boven Y": een
benoemde oorzaak, stoppen bij weerstand, één eigenaar per resource, de gebruiker beschermen tegen de agent,
en de kleinste stap met vooraf benoemde feedback. De andere blijven beter regels in skills dan tenets.

### Cited Findings
- Het tenetformaat vraagt "X over Y" met een redelijk tegendeel en minstens twee beslissingen als bewijs.
  De volgorde is voorrang. — [richting](../../../../richting.md)
- De bestaande tenets zijn A–H, met H tussen E en F. — [uitgangspunten](../../../uitgangspunten.md)
- Tip 83, Topic 48 en Thomas 2025 (Orient/Step/Learn, feedback vooraf definiëren). — [tips](https://pragprog.com/tips/); [pragdave](https://articles.pragdave.me/p/agility-on-an-index-card)
- De twee vragen van het Moral Compass. — [postface](https://courses.cs.duke.edu/compsci308/spring24/readings/pragmatic-programmer-moral-compass.pdf)

### Inferences
Kandidaten, gerangschikt naar sterkte. Per kandidaat de bron in het boek en een redelijk tegendeel:
1. **"Een benoemde oorzaak boven een groene test"** (Tip 62, 94).
   - Tegendeel: "groen is groen, door naar het volgende". Dat is verdedigbaar bij doorvoer.
   - Bewijs moet nog ontstaan, bijvoorbeeld een fix-pr-regel en een gate op `fix`-commits.
2. **"De gebruiker beschermen tegen de agent boven de agent laten opschieten"** (Tip 98 en het Moral
   Compass).
   - Tegendeel: maximale autonomie.
   - Het bewijs bestaat al: no-verify-check, memory-gate, workflow-push-gate. Dit kan de bovenste tenet
     worden of een bestaand A/C verdiepen.
3. **"Eén eigenaar per veranderlijke resource boven gedeelde toegang met afspraken"** (Tip 57, 59).
   - Tegendeel: afspraken plus discipline.
   - Bewijs: worktrees per run, S3 (één DB), de pusher met eigen clone, de deterministische merge.
   - Let op de les van het boek over semaforen: een afspraak werkt alleen als iedereen hem volgt. Daarom
     een hook en geen instructie, wat tenet D versterkt.
4. **"Stoppen en heroriënteren bij weerstand boven harder duwen"** (Tip 61, Topic 48).
   - Tegendeel: doorzetten wint vaak.
   - Bewijs moet nog ontstaan (lusdetectie, usage-gate als verwant).
5. **"De kleinste stap met vooraf benoemde feedback boven een groot plan"** (Tip 83, Thomas 2025).
   - Tegendeel: het grote ontwerp vooraf.
   - Dit overlapt met de bestaande spec/plan-keten. Het kan als aanscherping dienen: elke plan-taak noemt
     zijn verificatie.

Zwakker, beter als skillregel:
- "Beleid als data boven beleid in code" (Tip 79). Dat valt al onder D.
- "Data door stappen boven staat in objecten" (Tip 49).
- "Eén woordenlijst boven synoniemen" (Tip 80). Dat valt onder E.
- "Coördinatie via een getekend bord boven directe aansturing" (Tip 60).

Aanscherping van tenet B met Coconuts: "Een praktijk die zijn waarde aantoont boven een praktijk die er
hoort te zijn". Daarmee wordt G de meetregel van B.

Niet als tenet: Tip 44–54, 63–70, 84, 86, 100. Dat zijn algemene vakregels zonder lighthouse-specifiek
tegendeel.

### Gaps
- Niet onderzocht of de vijf kandidaten botsen met de voorrangsvolgorde A–H. Kandidaat 2 en tenet A
  ("de keten doet de rest op bewijs") kunnen spanning geven over autonomie.
- Geen bewijs-specs voor kandidaat 1, 4 en 5. Het tenetformaat vraagt er twee per tenet, dus die
  kandidaten zijn nog niet invoerbaar.
