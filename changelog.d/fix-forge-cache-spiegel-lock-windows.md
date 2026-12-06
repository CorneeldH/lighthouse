---
type: fixed
---
Op Windows blokkeren de forge-cache en de transcript-spiegel het verwijderen niet meer: `forgecache.Lazy` heeft een `Close` die elk commando aan zijn eind aanroept, en `RemoveMirror` laat de lock los voordat hij het lock-bestand en de map verwijdert (#569).
