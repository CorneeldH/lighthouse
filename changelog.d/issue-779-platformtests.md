---
type: changed
---
Windows en macOS draaien alleen nog de platformgevoelige Go-tests (`ci/platform-tests.sh`); de rest bewijst Linux. Windows is een poort op elke PR (hooks, platformtests en e2e, zonder shards en zonder `summary`-job); macOS is één job (platformtests, e2e en `pack-python`) vóór de release en na een merge naar `main`.
