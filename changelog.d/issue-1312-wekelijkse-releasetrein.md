---
type: changed
---
Releases now go out every week on their own: in the first run of an ISO week that has releasable fragments, the release train cuts a branch `release/v0.JJWW` and ships it after the soak as `v0.JJWW.PATCH` (for example `v0.2701.0` in week 1 of 2027). `Release: ja` in a milestone description and closing a milestone no longer start the train; an older release branch that has not shipped yet lapses as soon as a newer week has shipped. The manual dispatch `action: split` stays.
