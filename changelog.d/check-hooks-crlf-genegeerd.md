---
type: fixed
---
`lighthouse check-hooks` meldt geen CRLF meer in binaire bestanden of bestanden die git negeert onder de hookmap, zoals `__pycache__/*.pyc`; een gevolgd tekstbestand met CRLF blijft FAIL geven.
