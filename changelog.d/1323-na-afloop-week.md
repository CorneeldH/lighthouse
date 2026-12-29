---
type: added
---
`lighthouse state controller <nr> --after-week` geeft een issue aan de controller dat pas start na de reset van het weekvenster van Claude. Zonder de vlag start het zodra de remmen het toelaten, en met `--withdraw` gaat het terug naar `To do`. `lighthouse runs` en `lighthouse serve` tonen het wachtende issue met het resetmoment.
