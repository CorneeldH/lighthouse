---
type: fixed
---
Een job in `[[schedule]]` die de binary niet kent, legt in een repo die nieuwer is dan de binary niet langer elke `lighthouse`-aanroep stil (`lighthouse forge issue view` stopte met exit 2). De lezer houdt het blok, de tick slaat die planning over met `unknown job "<job>", skipped: … run lighthouse self-update` en plant de andere jobs gewoon. Is de binary niet ouder dan de repo (versievergelijking van #848), dan blijft een tikfout een configfout.
