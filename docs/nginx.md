# Mise en place d'Nginx en frontal

Ce document décrit comment placer Nginx devant le binaire `canicross` pour :

- terminer TLS (HTTPS via Let's Encrypt) ;
- exposer le service sur les ports 80/443 sans faire tourner Go en root ;
- relayer correctement les WebSockets (`/ws/events/:id` et `/ws/public/:token`) ;
- supporter les uploads XLS/XLSX sans couper les connexions longues.

L'application reste **mono-binaire** : Nginx ne sert aucun asset statique, tout est embarqué via `//go:embed`. Nginx est un simple reverse proxy.

---

## 1. Architecture cible

```
                         443/TLS
[ Navigateur ] ─────────────────────────▶ [ Nginx ] ─── 127.0.0.1:6874 ──▶ [ canicross ]
                                             │
                                      certificats Let's Encrypt
                                      logs d'accès + en-têtes de sécurité
```

- `canicross` écoute **uniquement sur la boucle locale** (`127.0.0.1:6874`). Le port n'est jamais exposé à l'extérieur.
- Le port `6874` est choisi pour épeler **MUSH** sur un clavier téléphonique (M=6, U=8, S=7, H=4), la commande traditionnelle du musher pour lancer son attelage — clin d'œil à la traction canine dont le canicross descend.
- Le flag `-base-url` **doit** refléter l'URL publique HTTPS, car il sert à générer les liens `/public/:token` (et leurs QR codes).

---

## 2. Prérequis

- Debian/Ubuntu avec systemd.
- Nginx ≥ 1.18.
- Un nom de domaine pointant (A/AAAA) vers l'IP du serveur, par ex. `canivet.example.org`.
- Certbot installé (`sudo apt install certbot python3-certbot-nginx`).
- Un utilisateur système dédié pour le service (ex. `canivet`), sans shell de login.

```bash
sudo useradd --system --home /var/lib/canivet --shell /usr/sbin/nologin canivet
sudo mkdir -p /var/lib/canivet /var/log/canivet
sudo chown canivet:canivet /var/lib/canivet /var/log/canivet
```

Déposer le binaire :

```bash
sudo install -m 0755 -o canivet -g canivet ./bin/canicross /usr/local/bin/canicross
```

---

## 3. Unit systemd

Créer `/etc/systemd/system/canivet.service` :

```ini
[Unit]
Description=Open-Go-Canivet (canicross)
After=network-online.target
Wants=network-online.target

[Service]
User=canivet
Group=canivet
WorkingDirectory=/var/lib/canivet
ExecStart=/usr/local/bin/canicross \
  -addr=127.0.0.1:6874 \
  -db=/var/lib/canivet/canicross.db \
  -base-url=https://canivet.example.org
Restart=on-failure
RestartSec=2

# Durcissement
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/canivet /var/log/canivet
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
LockPersonality=true
MemoryDenyWriteExecute=true

[Install]
WantedBy=multi-user.target
```

Activer :

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now canivet.service
sudo systemctl status canivet.service
curl -I http://127.0.0.1:6874/   # doit répondre 200
```

---

## 4. Configuration Nginx

### 4.1 Bloc `map` pour l'upgrade WebSocket

À placer dans `/etc/nginx/conf.d/websocket-upgrade.conf` (hors du `server`, au niveau `http`) :

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}
```

Sans ce `map`, les WebSockets restent en HTTP/1.0 et la reconnexion exponentielle se déclenche en boucle côté client.

### 4.2 Vhost HTTP → HTTPS

`/etc/nginx/sites-available/canivet.conf` :

```nginx
# Redirection HTTP → HTTPS + challenge ACME
server {
    listen 80;
    listen [::]:80;
    server_name canivet.example.org;

    location /.well-known/acme-challenge/ {
        root /var/www/html;
    }

    location / {
        return 301 https://$host$request_uri;
    }
}

# Vhost principal HTTPS
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name canivet.example.org;

    ssl_certificate     /etc/letsencrypt/live/canivet.example.org/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/canivet.example.org/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;
    ssl_ciphers         HIGH:!aNULL:!MD5;
    ssl_prefer_server_ciphers off;

    # Taille max upload : fixtures XLS/XLSX + marge pour futurs imports CSV
    client_max_body_size 20m;

    # Logs
    access_log /var/log/nginx/canivet.access.log;
    error_log  /var/log/nginx/canivet.error.log warn;

    # En-têtes de sécurité
    add_header X-Content-Type-Options "nosniff" always;
    add_header X-Frame-Options "SAMEORIGIN" always;
    add_header Referrer-Policy "strict-origin-when-cross-origin" always;
    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;

    # WebSockets (admin + public)
    location ~ ^/ws/ {
        proxy_pass http://127.0.0.1:6874;
        proxy_http_version 1.1;
        proxy_set_header Upgrade    $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # Connexions longues : pas de timeout agressif
        proxy_read_timeout  3600s;
        proxy_send_timeout  3600s;
        proxy_buffering     off;
    }

    # Reste du trafic HTTP
    location / {
        proxy_pass http://127.0.0.1:6874;
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # Upload d'un .xls/.xlsx peut durer, surtout sur lien faible
        proxy_read_timeout  120s;
        proxy_send_timeout  120s;
    }
}
```

Activer et recharger :

```bash
sudo ln -s /etc/nginx/sites-available/canivet.conf /etc/nginx/sites-enabled/
sudo nginx -t
sudo systemctl reload nginx
```

### 4.3 Obtenir le certificat Let's Encrypt

```bash
sudo certbot --nginx -d canivet.example.org
```

Certbot détecte le vhost existant, modifie les chemins `ssl_certificate*` si besoin et programme le renouvellement automatique (`systemctl list-timers | grep certbot`).

---

## 5. Vérifications

```bash
# Santé du binaire
sudo systemctl status canivet.service

# Proxy HTTP
curl -I https://canivet.example.org/

# WebSocket (doit répondre 101 Switching Protocols)
curl -i -N \
  -H "Connection: Upgrade" \
  -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
  -H "Sec-WebSocket-Version: 13" \
  https://canivet.example.org/ws/events/<uuid>
```

Dans l'UI admin, ouvrir la console : le bandeau « connexion temps réel perdue » **ne doit pas** apparaître en régime nominal. S'il s'affiche : vérifier le `map $http_upgrade` et le `proxy_http_version 1.1`.

---

## 6. Pièges fréquents

- **`base-url` incohérent** : si le flag vaut encore `http://localhost:6874`, les QR codes et liens `/public/:token` renvoient vers `localhost`. Toujours passer `-base-url=https://canivet.example.org` dans l'unit systemd.
- **WebSocket coupé après 60 s** : Nginx a un `proxy_read_timeout` de 60 s par défaut. Relever à ≥ 3600 s sur `location ~ ^/ws/` (voir §4.2).
- **`413 Request Entity Too Large`** à l'upload XLSX : augmenter `client_max_body_size` (20 Mo couvre largement les fixtures réelles type Arleux).
- **Double redirection HTTPS** : si le client fait un POST en HTTP, la 301 transforme la requête en GET. Nginx redirige toujours HTTP→HTTPS via 301 côté `server { listen 80; }` ; s'assurer que tous les clients (scripts d'import) attaquent directement en HTTPS.
- **Serveur zombie** (cf. CLAUDE.md) : après redéploiement, `pgrep canicross` doit montrer un seul process. Un ancien binaire lancé à la main répondra sur 6874 à la place du nouveau.
- **`X-Forwarded-Proto` manquant** : certaines intégrations WebSocket côté client détectent `wss://` à partir de la page. Si l'app finit par vérifier `r.TLS`, ajouter `proxy_set_header X-Forwarded-Proto $scheme;` (déjà présent dans la conf ci-dessus).

---

## 7. Mise à jour du binaire

```bash
make build
sudo systemctl stop canivet.service
sudo install -m 0755 -o canivet -g canivet ./bin/canicross /usr/local/bin/canicross
sudo systemctl start canivet.service
sudo journalctl -u canivet.service -f
```

La base SQLite (`/var/lib/canivet/canicross.db`) survit au redémarrage — c'est la seule source de vérité. Les migrations embarquées s'appliquent au démarrage suivant.
