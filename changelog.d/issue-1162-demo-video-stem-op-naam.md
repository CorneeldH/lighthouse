---
type: added
---
De pack `demo-video` laat een stem kiezen op naam of ID. De nieuwe opdracht `voices` toont de stemmen bij de sleutel (`naam`, soort, `id`), en `demo_video.voice` in `lighthouse.toml` legt een stem vast op naam of ID; `voice` meldt de gekozen stem in de uitvoer (`stem: <naam> (<id>)`). Bart blijft de standaard, ook zonder `demo_video.voice`. Een naam opzoeken vraagt een ElevenLabs-sleutel met het recht `voices_read`; Bart en een ID werken zonder. Een onbekende of dubbelzinnige naam stopt met de kandidaten en kost geen credits.
