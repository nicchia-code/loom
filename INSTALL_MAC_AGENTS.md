# Istruzioni per Agent: installazione di `loom` su macOS

Runbook deterministico e non-interattivo per installare `loom` su un Mac aggiornato (macOS con `zsh`), anche senza Go installato e in possibile presenza di **ZScaler**.

## Vincoli operativi

- **Non usare installer GUI (`.pkg`)** né comandi che richiedono password `sudo` interattiva (a meno che non sia strettamente necessario e approvato dall'utente).
- **Non disabilitare mai la verifica TLS** (`curl -k`, `GIT_SSL_NO_VERIFY=1`, ecc.) per aggirare ZScaler: configura invece il certificato root CA.
- Ogni comando va eseguito in modo **idempotente**: salta gli step già soddisfatti.
- Ricorda che le variabili esportate in una sessione shell non persistono tra chiamate separate: esportale nella stessa invocazione dei comandi che ne hanno bisogno **e** persisti la configurazione in `~/.zshrc`.

---

## Step 0 — Ispezione iniziale

Verifica architettura, strumenti già presenti e presenza di ZScaler:

```bash
uname -m
command -v loom && loom --help >/dev/null && echo "LOOM_OK"
command -v go && go version
command -v brew
security find-certificate -a -c "Zscaler" -p /Library/Keychains/System.keychain | head -n 1
```

- Se `LOOM_OK` è stampato, `loom` è già installato: fermati (o aggiorna solo se richiesto dall'utente).

---

## Step 1 — Rilevamento e configurazione ZScaler (solo se presente)

Se il comando `security find-certificate ...` ha restituito `-----BEGIN CERTIFICATE-----`, crea un bundle CA combinato (CA di sistema + ZScaler) e persistilo:

```bash
security find-certificate -a -c "Zscaler" -p /Library/Keychains/System.keychain > "$HOME/zscaler-ca.pem"
cat /etc/ssl/cert.pem "$HOME/zscaler-ca.pem" > "$HOME/combined-ca.pem"
```

Aggiungi a `~/.zshrc` solo se non già presente:

```bash
grep -q 'combined-ca.pem' "$HOME/.zshrc" 2>/dev/null || cat <<'EOF' >> "$HOME/.zshrc"
export SSL_CERT_FILE="$HOME/combined-ca.pem"
export CURL_CA_BUNDLE="$HOME/combined-ca.pem"
export GIT_SSL_CAINFO="$HOME/combined-ca.pem"
EOF
```

In tutti i comandi successivi che accedono alla rete (`curl`, `brew`, `git`, `go`), se `$HOME/combined-ca.pem` esiste, prefissa o esporta nella stessa shell:

```bash
export SSL_CERT_FILE="$HOME/combined-ca.pem"
export CURL_CA_BUNDLE="$HOME/combined-ca.pem"
export GIT_SSL_CAINFO="$HOME/combined-ca.pem"
```

> **Fallback se un comando fallisce comunque con `x509: certificate signed by unknown authority`:** cerca altri certificati proxy aziendali nel Portachiavi con `security find-certificate -a /Library/Keychains/System.keychain | grep -iE 'zscaler|proxy|corp|root'`. Se non trovi il certificato, fermati e chiedi all'utente il percorso del certificato CA aziendale.

---

## Step 2 — Installa Go (`>= 1.27.4`) se assente o obsoleto

Verifica se `go` è già `>= 1.27.4`. Se manca o è più vecchio, scegli il primo metodo applicabile:

### Metodo A — Homebrew (se `command -v brew` ha successo)

```bash
brew install go
```

### Metodo B — Tarball ufficiale in `$HOME/.local/go` (nessun `sudo`, nessuna GUI)

Determina l'architettura (`arm64` su Apple Silicon, `amd64` su Intel) e scarica l'ultima release `1.27.x` (o superiore) da `go.dev`:

```bash
ARCH=$([ "$(uname -m)" = "arm64" ] && echo "arm64" || echo "amd64")
GO_VER=$(curl -fsSL "https://go.dev/VERSION?m=text" | head -n 1)
curl -fsSL "https://go.dev/dl/${GO_VER}.darwin-${ARCH}.tar.gz" -o "/tmp/${GO_VER}.tar.gz"
mkdir -p "$HOME/.local"
rm -rf "$HOME/.local/go"
tar -C "$HOME/.local" -xzf "/tmp/${GO_VER}.tar.gz"
rm -f "/tmp/${GO_VER}.tar.gz"
```

Aggiungi `$HOME/.local/go/bin` a `~/.zshrc` se non già presente:

```bash
grep -q '\.local/go/bin' "$HOME/.zshrc" 2>/dev/null || echo 'export PATH="$HOME/.local/go/bin:$PATH"' >> "$HOME/.zshrc"
```

---

## Step 3 — Assicura `$HOME/go/bin` nel `PATH`

`go install` installa il binario `loom` in `$(go env GOPATH)/bin` (default `$HOME/go/bin`).

```bash
grep -q 'go/bin' "$HOME/.zshrc" 2>/dev/null || echo 'export PATH="$HOME/go/bin:$PATH"' >> "$HOME/.zshrc"
```

Verifica Go (esportando il `PATH` nella sessione corrente se appena installato):

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
go version
```

Conferma che la versione sia `>= 1.27.4` (richiesta da `go.mod`).

---

## Step 4 — Installa `loom`

### Caso A — Sei già nella root del repository `loom` (`go.mod` contiene `github.com/nicchia-code/loom`)

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
[ -f "$HOME/combined-ca.pem" ] && export SSL_CERT_FILE="$HOME/combined-ca.pem"
go install ./cmd/loom
```

### Caso B — Installazione da remoto (fuori dal repository)

Prova prima l'installazione diretta:

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
[ -f "$HOME/combined-ca.pem" ] && export SSL_CERT_FILE="$HOME/combined-ca.pem"
go install github.com/nicchia-code/loom/cmd/loom@latest
```

Se fallisce perché il repository è privato o `proxy.golang.org` è bloccato/intercettato, usa `git clone` + build locale:

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
[ -f "$HOME/combined-ca.pem" ] && export SSL_CERT_FILE="$HOME/combined-ca.pem" GIT_SSL_CAINFO="$HOME/combined-ca.pem"
export GOPRIVATE="github.com/nicchia-code/loom"
git clone https://github.com/nicchia-code/loom.git /tmp/loom-src
(cd /tmp/loom-src && go install ./cmd/loom)
rm -rf /tmp/loom-src
```

> Se `git clone` fallisce per autenticazione GitHub (repo privato senza credenziali configurate), fermati e chiedi all'utente di autenticarsi (`gh auth login` o chiave SSH).

---

## Step 5 — Verifica finale

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
which loom
loom --help
```

Criterio di successo:
- `which loom` restituisce un percorso valido (tipicamente `$HOME/go/bin/loom`).
- `loom --help` esce con codice `0`.
- Comunica all'utente se ha bisogno di eseguire `source ~/.zshrc` (o aprire un nuovo terminale) per avere `loom` disponibile nella propria shell.
