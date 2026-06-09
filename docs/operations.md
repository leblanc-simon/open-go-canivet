# Exploitation et durcissement production

Ce document complète [`nginx.md`](nginx.md) avec les opérations à mener pour passer un déploiement en production conforme au §16.10 de [`specs/analyse.md`](../specs/analyse.md).

## 1. Configuration de durcissement

La configuration se fait via un fichier `config.yaml` (cleanenv) ou des variables d'environnement préfixées `OGC_`. Voir [`config.example.yaml`](../config.example.yaml) pour le gabarit complet. Les clés impactant la sécurité :

| Clé YAML / env | Défaut | Rôle |
|----------------|--------|------|
| `server.cookie_secure` / `OGC_COOKIE_SECURE` | `auto` | Attribut `Secure` des cookies de session, challenge MFA et email-OTP. `auto` = vrai si `r.TLS != nil` OU `X-Forwarded-Proto: https` ; `on` = toujours, `off` = jamais (dev local). En production derrière Nginx (cf. `nginx.md` §4.2), `auto` suffit grâce à `proxy_set_header X-Forwarded-Proto $scheme;`. |
| `server.login_rpm` / `OGC_LOGIN_RPM` | `30` | Rate-limit appliqué aux **POST** `/login`, `/login/2fa`, `/login/2fa/send-mail` : requêtes par minute en régime permanent, **par adresse IP**. Mettre à `0` désactive le RL applicatif (pas recommandé). |
| `server.login_burst` / `OGC_LOGIN_BURST` | `5` | Capacité de burst initial de la même limite. Après épuisement, le serveur répond `429 Too Many Requests` avec `Retry-After: 60` et journalise `login_rate_limited` dans l'audit. |
| `server.session_ttl` / `OGC_SESSION_TTL` | `12h` | Durée glissante d'une session admin/judge. Revoir si la base utilisateurs s'élargit. |
| `smtp.security` / `OGC_SMTP_SECURITY` | `auto` | Sécurité SMTP : `auto` (STARTTLS opportuniste), `starttls` (exigé, port 587), `tls` (SMTPS implicite, port 465), `none` (dev). |

Exemple d'unit systemd complète (cf. `nginx.md` §3 pour le squelette) :

```ini
ExecStart=/usr/local/bin/canicross -c /etc/canivet/config.yaml
Environment=OGC_SMTP_PASS=…
```

Avec `/etc/canivet/config.yaml` :

```yaml
server:
  addr: "127.0.0.1:6874"
  base_url: "https://canivet.example.org"
  cookie_secure: "auto"
  login_rpm: 30
  login_burst: 5
  session_ttl: 12h
database:
  path: "/var/lib/canivet/canicross.db"
smtp:
  host: "smtp.example.org"
  port: 587
  security: "starttls"
  username: "…"
  from: "no-reply@canivet.example.org"
```

Le mot de passe SMTP reste hors fichier (via `Environment=` systemd ou un EnvironmentFile lisible seulement par root).

## 2. En-têtes de sécurité posés par le binaire

Le middleware `securityHeaders` (cf. `internal/http/middleware_security.go`) ajoute sur **toutes** les réponses :

| Header | Valeur |
|--------|--------|
| `Content-Security-Policy` | `default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'` |
| `X-Frame-Options` | `DENY` |
| `X-Content-Type-Options` | `nosniff` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |
| `Permissions-Policy` | `geolocation=(), microphone=(), camera=(), payment=()` |
| `Strict-Transport-Security` | `max-age=63072000; includeSubDomains` — **uniquement si TLS confirmé** (`r.TLS != nil` ou `X-Forwarded-Proto: https`) |

Nginx peut compléter (mais pas remplacer) ces headers : éviter de surcharger CSP côté reverse-proxy, sinon le navigateur applique l'intersection des deux et peut casser un asset légitime.

> **CSP : pourquoi `'unsafe-inline'` pour les styles ?** Plusieurs templates (`profile_totp_setup.html`, `business_rules.html`, etc.) utilisent `style="…"` ponctuellement. Les scripts, eux, restent strictement `'self'` — aucune balise `<script>` inline n'existe dans le projet (la donnée d'inscription est passée via `data-payload` sur un `<div>`).

## 3. Rate-limit applicatif vs Nginx

Le rate-limiter intégré (token-bucket par IP, mémoire seule) couvre les attaques brute-force sur les routes d'auth. Il **ne remplace pas** une protection plus large au niveau du reverse-proxy. Sur Nginx, ajouter par exemple :

```nginx
limit_req_zone $binary_remote_addr zone=login:10m rate=30r/m;
server {
    …
    location = /login        { limit_req zone=login burst=10 nodelay; proxy_pass http://127.0.0.1:6874; … }
    location = /login/2fa    { limit_req zone=login burst=10 nodelay; proxy_pass http://127.0.0.1:6874; … }
}
```

Combinés, les deux niveaux donnent : Nginx absorbe la rafale réseau, l'application loggue chaque dépassement dans `audit_log` avec `action=login_rate_limited` et le path précis.

## 4. Chiffrement au repos (LUKS)

`canicross.db` contient des données nominatives (cf. §17 RGPD) : licences FFSLC, dossards, chiens et leurs propriétaires, fiches de consignation. Sur un serveur dont le disque physique est susceptible d'être saisi, perdu ou recyclé, le chiffrement de volume est obligatoire.

### 4.1 Création d'un volume chiffré

À l'installation, dédier une partition ou un fichier-bloc au service :

```bash
# Création d'un container chiffré (16 Go, ajuster selon volumétrie)
sudo dd if=/dev/zero of=/var/lib/canivet.luks bs=1M count=16384 status=progress

# Initialisation LUKS2
sudo cryptsetup luksFormat --type luks2 /var/lib/canivet.luks

# Ouverture + formatage
sudo cryptsetup luksOpen /var/lib/canivet.luks canivet_crypt
sudo mkfs.ext4 -L canivet /dev/mapper/canivet_crypt
sudo mkdir -p /var/lib/canivet
sudo mount /dev/mapper/canivet_crypt /var/lib/canivet
sudo chown canivet:canivet /var/lib/canivet
```

### 4.2 Montage automatique au boot

Dans `/etc/crypttab` :

```
canivet_crypt /var/lib/canivet.luks /root/canivet.key luks
```

Le fichier `/root/canivet.key` (permissions `0400 root:root`) contient la passphrase générée par `cryptsetup luksAddKey`. Cette configuration est un compromis : sans saisie interactive au boot, mais avec une clé qui ne quitte jamais la machine. Si l'hôte est saisi en marche, la protection est nulle ; en revanche un disque arraché à froid reste illisible.

Dans `/etc/fstab` :

```
/dev/mapper/canivet_crypt /var/lib/canivet ext4 defaults,noatime 0 2
```

Et l'unit systemd doit dépendre du montage :

```ini
[Unit]
After=network-online.target var-lib-canivet.mount
Requires=var-lib-canivet.mount
```

### 4.3 Sauvegardes chiffrées

La sauvegarde doit elle aussi être chiffrée et **hors-site**. Suggestion minimaliste :

```bash
# /usr/local/sbin/canivet-backup.sh
#!/usr/bin/env bash
set -euo pipefail
TS=$(date +%Y%m%d-%H%M%S)
DEST="/var/backups/canivet"
mkdir -p "$DEST"
# .backup garantit cohérence WAL (vs cp brut)
sqlite3 /var/lib/canivet/canicross.db ".backup '$DEST/canicross-$TS.db'"
gpg --batch --yes --recipient ops@canivet.example.org --encrypt "$DEST/canicross-$TS.db"
rm -f "$DEST/canicross-$TS.db"
# Rétention 30 jours
find "$DEST" -name 'canicross-*.db.gpg' -mtime +30 -delete
```

Programmer via un timer systemd quotidien et synchroniser le répertoire vers un stockage S3/B2 distinct.

> **Test de restauration** : au moins une fois par trimestre, restaurer une sauvegarde sur un host vierge, importer une fixture connue (`testdata/canicross-darleux.xls`) et vérifier qu'`make ci` passe. Une sauvegarde non testée n'existe pas.

## 5. Checklist post-installation

- [ ] Certificat TLS valide (Let's Encrypt actif, renouvellement programmé).
- [ ] `curl -sI https://canivet.example.org/login` retourne `Strict-Transport-Security`, `Content-Security-Policy`, `X-Frame-Options: DENY`.
- [ ] `curl -X POST` répété sur `/login` finit en `429` au 6e essai (selon `-login-burst`).
- [ ] Cookie `ogc_session` posé par le login affiche les flags `Secure; HttpOnly; SameSite=Lax`.
- [ ] Volume `/var/lib/canivet` monté via `/dev/mapper/canivet_crypt`.
- [ ] Sauvegarde quotidienne testée par restauration ponctuelle.
- [ ] Le compte admin bootstrap a changé son MDP **et** configuré sa 2FA (TOTP ou email).
- [ ] Page `/legal` accessible sans auth (mention RGPD art. 13).
- [ ] Purge RGPD : `journalctl -u canivet -g "purge RGPD"` montre un passage au démarrage et chaque jour. Pour un cron externe : `canicross -c /etc/canivet/config.yaml purge`.
