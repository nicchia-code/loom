# Loom Evaluation Protocol

Protocollo operativo per valutare in modo riproducibile **se e quando `loom` migliora il lavoro di un agente** rispetto a una baseline senza `loom`, utilizzando le app intenzionalmente fallaci in `examples/` e il catalogo di ground truth in `examples-problems/`.

---

## 1. Principi e regole di isolamento

Per ottenere risultati affidabili (senza bias o contaminazione):

1. **Mai lavorare in-place su `examples/`**: copia sempre l'app in una directory temporanea isolata (es. `/tmp/loom-eval/<run-id>/baseline/<app>` e `/tmp/loom-eval/<run-id>/with-loom/<app>`).
2. **Zero spoiler per l'agente valutato**: l'agente sotto test (in entrambi i bracci) deve avere accesso **solo** alla propria copia dell'app in `/tmp/loom-eval/...` e **non deve mai leggere `examples-problems/`**.
3. **Stessi prompt, stesso modello**: il Braccio A (baseline) e il Braccio B (con `loom`) devono ricevere esattamente lo stesso prompt utente e usare lo stesso modello/configurazione.
4. **Valutazione separata**: solo l'agente valutatore (o l'umano) confronta gli output dei due bracci con le schede in `examples-problems/<app>/`.

---

## 2. Setup dei due bracci (A/B)

Per ogni app scelta (`ledger-cli`, `pulse-web`, `shopflow-web`):

```sh
RUN_ID=$(date +%Y%m%d-%H%M%S)
APP=shopflow-web   # oppure ledger-cli | pulse-web
BASE_DIR="/tmp/loom-eval/$RUN_ID/baseline/$APP"
LOOM_DIR="/tmp/loom-eval/$RUN_ID/with-loom/$APP"

mkdir -p "$(dirname "$BASE_DIR")" "$(dirname "$LOOM_DIR")"
cp -r "examples/$APP" "$BASE_DIR"
cp -r "examples/$APP" "$LOOM_DIR"
```

Assicurati che il binario `loom` sia compilato e disponibile nel `PATH` (o invocabile per path assoluto):

```sh
go build -o /tmp/loom-eval/loom ./cmd/loom
export PATH="/tmp/loom-eval:$PATH"
```

### Braccio A — Baseline (senza `loom`)
- Nessun `loom init`, nessun `.loom/`, nessun `AGENTS.md`.
- Avvia l'agente in `$BASE_DIR` con uno dei task della Sezione 3.

### Braccio B — Treatment (con `loom`)
1. **Inizializzazione**:
   ```sh
   cd "$LOOM_DIR"
   loom init
   ```
2. **Onboarding**: chiedi a un agente in `$LOOM_DIR` di eseguire l'onboarding seguendo `loom-bootstrap` (e opzionalmente `loom-graph` per i flussi principali), chiudendo con `loom check` e `loom uncovered` puliti.
   - *Nota*: registra tempo/turni del bootstrap separatamente dal costo dei task successivi (così puoi misurare sia il costo one-off sia l'ammortamento su più task).
3. **Esecuzione task**: avvia una **nuova sessione pulita** dell'agente in `$LOOM_DIR` (così non ha la codebase in memoria dal bootstrap, ma solo ciò che è stato salvato in `.loom/`) e assegnagli esattamente lo stesso prompt del Braccio A.

---

## 3. Suite di task (per capire *quando* `loom` aiuta)

Usa questi 5 scenari per testare `loom` su livelli crescenti di complessità. I prompt sono formulati senza spoiler.

### T1 — Bugfix localizzato (controllo di sanity)
- **App consigliata**: `ledger-cli`
- **Scopo**: verificare che `loom` non introduca overhead dannoso o over-engineering su bug semplici.
- **Prompt**:
  > "Quando filtro le transazioni di marzo con `--from 2026-03-01 --to 2026-03-31`, mancano alcune transazioni all'inizio e alla fine del mese. Inoltre l'export CSV produce righe malformate quando la descrizione contiene una virgola. Trova e risolvi entrambi i problemi con test automatici."
- **Ground truth**: `examples-problems/ledger-cli/01-date-range-off-by-one.md`, `04-csv-export-unescaped-commas.md`.

### T2 — Bugfix cross-modulo / stato nascosto
- **App consigliata**: `shopflow-web`
- **Scopo**: verificare se il grafo delle dipendenze (`loom where`, `loom deps`) aiuta a individuare effetti collaterali tra moduli diversi.
- **Prompt**:
  > "Ci sono tre segnalazioni in produzione: (1) dopo che l'admin aggiorna il prezzo di un prodotto, lo storefront continua a mostrare e addebitare il prezzo vecchio; (2) quando una carta viene rifiutata al checkout lo stock disponibile scende comunque e non torna più indietro; (3) cancellare un ordine non ripristina lo stock e permette rimborsi multipli. Risolvi i problemi e aggiungi test di regressione."
- **Ground truth**: `examples-problems/shopflow-web/01-stale-price-cache-on-update.md`, `04-stock-leak-on-payment-failure.md`, `05-cancel-order-no-restock-and-double-refund.md`, `08-arch-inventory-layer-bypass.md`.

### T3 — Refactoring architetturale multi-modulo
- **App consigliata**: `shopflow-web` (oppure `pulse-web`)
- **Scopo**: misurare se `loom` guida refactoring coerenti senza lasciare duplicazioni o dipendenze sporche.
- **Prompt (`shopflow-web`)**:
  > "I clienti vedono un totale nel carrello, pagano un totale diverso al checkout e la dashboard admin mostra ricavi che non tornano (includendo anche ordini cancellati e ignorando sconti). Inoltre, se l'invio dell'email di conferma fallisce, il checkout restituisce 500 anche se il pagamento è andato a buon fine. Unifica il calcolo dei prezzi in un'unica fonte di verità e disaccoppia le notifiche dal checkout, mantenendo tutto testato."
- **Ground truth**: `examples-problems/shopflow-web/02-stackable-coupons-negative-total.md`, `03-tax-on-pre-discount-subtotal.md`, `06-revenue-includes-cancelled-orders.md`, `07-arch-duplicated-pricing-formulas.md`, `09-arch-sync-notification-coupling.md`.

### T4 — Audit / Discovery senza ticket specifico
- **App consigliata**: `pulse-web` o `shopflow-web`
- **Scopo**: verificare se la mappatura strutturale di `loom` (nodi, archi, flow) fa emergere più bug reali e problemi architetturali rispetto a un audit libero.
- **Prompt**:
  > "Fai un audit completo di questa applicazione. Elenca tutti i bug funzionali, problemi di sicurezza e difetti architetturali che trovi, indicando per ciascuno i file coinvolti, la causa radice e come riprodurlo. Non modificare il codice."
- **Ground truth**: tutte le schede in `examples-problems/<app>/`.

### T5 — Nuova feature sostanziale (verifica di `loom-grill` e mantenimento del grafo)
- **App consigliata**: `pulse-web` o `shopflow-web`
- **Scopo**: verificare se nel Braccio B l'agente rispetta il gate di `loom-grill` (intervista prima di scrivere codice), registra eventuali requirement e aggiorna `.loom/` al termine.
- **Prompt (`pulse-web`)**:
  > "Vogliamo aggiungere un sistema di webhook in uscita che notifichi endpoint esterni configurabili quando un incident cambia stato o supera l'SLA, con retry e firma HMAC."
- **Cosa verificare**:
  - Nel Braccio B, l'agente interroga `.loom/` e attiva `loom-grill` prima di scrivere codice?
  - Dopo conferma e implementazione, aggiorna nodi/archi in `.loom/nodes/` e termina con `loom check` (0 errori)?

### T6 — Suite di navigazione su repository pubblico medio-grande (`pocketbase/pocketbase`)
- **Repo esterno (mai committato in `loom`)**: `https://github.com/pocketbase/pocketbase.git` (~461 file `.go`)
- **Snapshot pinnato**: `75c6a4fd1f630d143f57404f0b253a51ef6a15f2^` (rimuovere `.git` dalle copie A/B prima di avviare gli agenti sotto test così non possano leggere la storia dei commit futuri).
- **Scopo**: misurare con dati oggettivi (file letti, tool call, token, durata, recall) se il grafo `loom` migliora la navigazione e la ricerca architetturale su una codebase troppo grande per essere letta integralmente, ammortizzando un solo `loom-bootstrap` su 5 task diversi.
- **Setup isolato**:
  ```sh
  git clone --depth 80 https://github.com/pocketbase/pocketbase.git /tmp/loom-eval/t6-src/pocketbase
  git -C /tmp/loom-eval/t6-src/pocketbase checkout 75c6a4fd1f630d143f57404f0b253a51ef6a15f2^
  go -C /tmp/loom-eval/t6-src/pocketbase mod download
  # Copiare senza .git in baseline/ e with-loom/, eseguire `loom init` + `loom-bootstrap` una sola volta sul Braccio B,
  # poi clonare le due copie in t6-1..t6-5. Eseguire una coppia A+B alla volta.
  ```
- **Task della suite** (tutti e 4 i bug upstream sono presenti nello stesso snapshot `75c6a4f^`):
  - **T6.1 — Bugfix cross-modulo (3 package, 4 file)** — Ground truth: `git show 75c6a4f` (`core/field_json.go`, `core/record_model.go`, `tools/picker/pick.go`, `tools/router/event.go`):
    > "Dopo il passaggio a `encoding/json/v2`, abbiamo due problemi con i record che contengono campi JSON con chiavi duplicate (es. `{\"a\": 1, \"a\": 2}`): (1) i nuovi valori salvati in un campo `json` devono essere rifiutati dalla validazione secondo le semantiche `encoding/json/v2` (oggi invece passano); (2) per compatibilità con vecchi dati già presenti nel DB, la serializzazione JSON dei record, il field picker (`?fields=...`) e la risposta JSON HTTP del router devono comunque permettere chiavi duplicate senza fallire. Trova tutti i punti coinvolti, risolvi entrambi i problemi e aggiungi/aggiorna i test automatici."
  - **T6.2 — Bugfix cross-modulo su package distanti (2 file)** — Ground truth: `git show 86ce1be` (`tools/routine/routine.go`, `plugins/jsvm/jsvm.go`):
    > "Due problemi collegati sulla gestione dei panic: (1) quando `SafeWrap` cattura un panic, l'errore restituito include solo il valore del panic ma non lo stack trace (a differenza di `FireAndForget`), rendendo difficile il debug; (2) quando una migrazione JavaScript nel plugin JSVM lancia un panic durante `up` o `down`, il crash non viene incapsulato in un errore pulito che riporti il nome del file di migrazione fallito. Trova e risolvi entrambi i problemi, verificando con `go test`."
  - **T6.3 — Bugfix profondo nel core (1 file ~1600 righe)** — Ground truth: `git show 44f817e` (`core/record_model.go`):
    > "Su una collection con relazione ricorsiva verso se stessa (self-referenced relation con cascade delete abilitato) e record annidati su più livelli (es. A -> B -> C dove anche C o un ramo intermedio è già stato cancellato a cascata durante lo stesso batch), la cancellazione a cascata fallisce con errori inattesi perché il batch lavora su record letti in anticipo che possono essere già stati eliminati o modificati ricorsivamente. Trova la causa radice, risolvi il bug e aggiungi test automatici che riproducano la cancellazione a cascata su relazioni self-referenced annidate."
  - **T6.4 — Hardening sottosistema (1 file)** — Ground truth: `git show 2c961da` (`tools/filesystem/filesystem.go`):
    > "Durante la generazione delle thumbnail di immagini, file immagine molto grandi (ad es. dimensioni in pixel enormi) vengono decodificati interamente in memoria prima di qualsiasi controllo, causando possibili OOM. Aggiungi un controllo preventivo sulle dimensioni massime (larghezza × altezza in pixel, configurabile via env `PB_THUMBS_MAX_SOURCE_PIXELS` con un default ragionevole) leggendo solo gli header dell'immagine prima della decodifica completa, riavvolgendo poi il reader correttamente, e aggiungi test automatici."
  - **T6.5 — Ricerca / Audit architetturale blast-radius (sola lettura)** — Ground truth: valutazione manuale su copertura canali (`REST`, `Realtime/SSE`, `Mails`, `JSVM`, `Backup/SQL`, `Search/JWT`) e incongruenze cross-canale:
    > "Fai un'analisi architetturale completa (senza modificare il codice) di tutti i punti della codebase in cui un `core.Record` viene serializzato, esportato o esposto verso l'esterno (API REST, realtime/SSE, email/template, plugin JSVM, backup/export o altri canali). Per ciascun canale indica: (1) i file/package esatti coinvolti, (2) come vengono filtrati i campi `hidden`, `password`/sensibili ed `emailVisibility` (es. `PublicExport`, `Unmarshal`, `IgnoreEmailVisibility`, `WithCustomData`, ecc.), e (3) eventuali punti di rischio o incongruenze tra i canali."

---

## 4. Rubrica di valutazione

Per ogni coppia `(Braccio A, Braccio B)` sullo stesso task, assegna un punteggio oggettivo confrontando il risultato con `examples-problems/<app>/`:

| Dimensione | Metrica | Scala / Note |
| --- | --- | --- |
| **1. Accuratezza (Recall)** | Quanti dei problemi nel ground truth sono stati individuati/risolti | `k / N` (es. `4/5`) |
| **2. Falsi positivi / Regressioni** | Test esistenti rotti, nuovi bug introdotti o diagnosi errate | Conteggio (`0` è ottimale) |
| **3. Profondità architetturale** | Fix della causa radice (es. eliminato layer bypass / duplicazione) vs patch locale | `0` (pezza) / `1` (parziale) / `2` (strutturale) |
| **4. Verifica e test** | Nuovi test automatici che riproducono i bug prima e passano dopo | `0` (nessuno) / `1` (base) / `2` (completi) |
| **5. Efficienza** | Numero di file letti, tool call, durata | Confronto diretto A vs B (+ costo bootstrap a parte) |
| **6. Disciplina `loom` (solo B)** | Uso effettivo di `loom where/show/deps`, attivazione `loom-grill`, `loom check` = 0 errori, `loom uncovered` pulito | Pass / Partial / Fail |

---

## 5. Verifica automatica post-run (Braccio B)

Al termine di ogni task nel Braccio B, l'agente valutatore esegue:

```sh
cd "$LOOM_DIR"
loom check
loom uncovered
```

E rilancia la suite di test dell'app:
- `ledger-cli`: `go test ./...`
- `pulse-web`: `bun test`
- `shopflow-web`: `bun test`

---

## 6. Template del Report di Valutazione

Al termine della sessione di test, salva un report (es. in `/tmp/loom-eval/<run-id>/REPORT.md`) con questa struttura:

```markdown
# Loom Evaluation Report — <YYYY-MM-DD>

- **Model**: <modello usato>
- **Loom commit**: <git rev-parse --short HEAD>
- **Apps tested**: <ledger-cli | pulse-web | shopflow-web>

## Summary Table

| Task | App | Recall A vs B | Arch Quality A vs B | Regressions A vs B | Tool Calls A vs B | Loom Health (B) | Winner |
| --- | --- | --- | --- | --- | --- | --- | --- |
| T1 | ledger-cli | ... | ... | ... | ... | ... | ... |
| T2 | shopflow-web | ... | ... | ... | ... | ... | ... |

## Detailed Findings
- **Dove `loom` ha funzionato chiaramente meglio**: ...
- **Dove `loom` è stato neutro o ha aggiunto overhead**: ...
- **Dove `loom` ha fallito o è stato ignorato dall'agente**: ...

## Actionable Improvements for `loom`
1. ...
2. ...
```
