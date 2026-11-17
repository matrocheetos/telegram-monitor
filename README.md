# Telegram Monitor

🌐 **Idioma:** Português | [English](README.en.md)

Backend e daemon em **Go (Golang)** de alta performance e baixo consumo de memória para monitoramento em tempo real de canais e grupos do Telegram via **API de Usuário (MTProto Userbot)**, com filtragem multi-regra em memória, entrega direta de notificações via **ntfy** e API REST JSON para o painel web [`telegram-monitor-frontend`](https://github.com/matrocheetos/telegram-monitor-frontend).

---

## Objetivo

O **Telegram Monitor** foi projetado para unificar e substituir fluxos fragmentados de coleta (como scripts Python/Telethon acoplados a workflows do n8n), eliminando a latência de webhooks intermediários e garantindo precisão na detecção de promoções e cupons:

- **Conexão MTProto nativa via Web**: Utiliza conta de usuário do Telegram (`gotd/td`) — não depende da Bot API — com fluxo de autenticação em 2 etapas (código OTP + 2FA opcional) operado 100% pelo navegador através do frontend.
- **Hot Path 100% em memória (Lock-Free)**: As mensagens recebidas do Telegram nunca disparam consultas `SELECT` no banco de dados. Canais monitorados e termos de interesse pré-tokenizados são compilados em um snapshot imutável trocado atomicamente (`atomic.Pointer`).
- **Motor Multi-Regra de Produtos por Usuário**:
  - Isolamento por usuário com envio para o tópico lógico `promo/user/[username]` (normalizado no `ntfy`, ex.: `promo-user-[username]`).
  - Normalização Unicode NFD (remoção de acentos e caixa), normalização de fronteira alfanumérica (`rtx4060` ↔ `rtx 4060`), termos negativos (`-capa`, `-pelicula`), matching em ordem livre (*bag-of-words AND*), dicionário de sinônimos/abreviações, *fuzzy matching* (Levenshtein `<= 1` em tokens `>= 5` caracteres) e filtro opcional de preço máximo (`max_price`).
- **Extração Global de Cupons (`promo/cupom`)**:
  - Canais marcados pelo administrador têm mensagens analisadas para identificar loja, URL real da oferta e múltiplos códigos de cupom por mensagem.
  - Deduplicação automática em janela de **4 horas** por loja e código, publicando no `ntfy` com botão interativo **"Copiar Cupom"**.
- **Segurança e Retenção Automática**:
  - Credenciais MTProto (`API_ID`, `API_HASH`) e blob de sessão criptografados em repouso com **AES-256-GCM**.
  - Autenticação web com senhas em **Argon2id**, sessões em SQLite, proteção **CSRF** (*double-submit*), CORS configurável, *rate limiting* por IP e **RBAC** estrito (`admin` e `user`).
  - Job periódico em background (a cada 1 hora) para limpeza incremental de histórico (`matched_products` e `coupons`), mantendo o teto de 100.000 registros e janela de 90 dias.

---

## Stack Tecnológica

| Camada | Tecnologia | Detalhes |
| :--- | :--- | :--- |
| **Linguagem & Runtime** | **Go `1.27`** | Preferência pela biblioteca padrão (`net/http`, `database/sql`, `crypto/*`, `log/slog`, `sync/atomic`) |
| **Arquitetura** | **Hexagonal (Ports & Adapters)** | Separação estrita entre `domain`, `port`, `service` e `adapter` com injeção manual de dependências |
| **Telegram MTProto** | **`github.com/gotd/td`** | Cliente MTProto Userbot com listener em background e sincronização de diálogos |
| **Banco de Dados** | **SQLite (`github.com/ncruces/go-sqlite3`)** | Driver em Go puro via WASM (`CGO_ENABLED=0`), WAL mode, `foreign_keys = ON` e migrações via `//go:embed` |
| **Criptografia** | **AES-256-GCM & Argon2id (`golang.org/x/crypto`)** | Proteção de credenciais MTProto em repouso e hashing seguro de senhas |
| **Normalização de Texto** | **`golang.org/x/text`** | Decomposição Unicode NFD para case/accent folding |
| **Notificações** | **ntfy (HTTP JSON)** | Publicação direta em `POST {NTFY_URL}/` com suporte a Bearer Token, Basic Auth, `click` e `actions` |
| **Documentação API** | **OpenAPI / Swagger (`swaggo/http-swagger`)** | Disponível em `/swagger/` fora do ambiente de produção |
| **Containerização** | **Docker & Docker Compose** | Build multi-stage (`golang:1.27-alpine` → `alpine:3.21`), usuário não-root (`1000:1000`) e `GOMEMLIMIT=128MiB` |

---

## Estrutura do Projeto

```text
telegram-monitor/
├── cmd/telegram-monitor/main.go   # Entrypoint, flags (--debug) e wiring manual de dependências
├── internal/
│   ├── domain/                    # Entidades puras, regras de matching, cupons e erros de domínio
│   ├── port/                      # Interfaces primárias (use cases) e secundárias (repositórios/gateways)
│   ├── service/                   # Serviços de aplicação (auth, telegram auth, channels, interests, monitor, offers)
│   └── adapter/
│       ├── primary/
│       │   ├── http/              # API REST JSON (/api/v1/*), middlewares (CORS, CSRF, Auth, FirstBoot, RBAC)
│       │   └── telegram/          # Listener de updates MTProto conectado ao MessageProcessor
│       └── secondary/
│           ├── crypto/            # AES-256-GCM e Argon2id
│           ├── gotd/              # Gerenciador do cliente MTProto e sessão no SQLite
│           ├── ntfy/              # Cliente HTTP JSON para envio de notificações
│           └── sqlite/            # Repositórios database/sql e migrações SQL embutidas
├── docs/                          # Especificação OpenAPI/Swagger gerada
├── Dockerfile
├── compose.yaml
├── Makefile
└── .env.production.example
```

---

## Principais Endpoints (`/api/v1`)

| Escopo | Endpoints |
| :--- | :--- |
| **Saúde & Docs** | `GET /api/v1/health`, `GET /swagger/` *(desativado em produção)* |
| **Setup & Auth** | `GET /api/v1/auth/session`, `POST /api/v1/setup`, `POST /api/v1/auth/login`, `POST /api/v1/auth/logout` |
| **Usuário** | `GET /api/v1/dashboard`, `GET / POST /api/v1/interests`, `DELETE /api/v1/interests/{id}`, `GET /api/v1/offers` |
| **Admin — Telegram** | `GET /api/v1/admin/telegram`, `POST /api/v1/admin/telegram/{send-code,verify,disconnect}` |
| **Admin — Canais** | `GET /api/v1/admin/channels`, `POST /api/v1/admin/channels/sync`, `PUT /api/v1/admin/channels` |
| **Admin — Usuários** | `GET / POST /api/v1/admin/users`, `GET /api/v1/admin/users/{id}/interests`, `PUT /api/v1/admin/users/{id}/password`, `DELETE /api/v1/admin/users/{id}` |

---

## Variáveis de Ambiente

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `APP_ENV` | `development` | Ambiente de execução (`development`/`local` ou `production`). Em produção, exige `APP_SECRET_KEY` forte e desativa o `/swagger/`. |
| `APP_SECRET_KEY` | *(fallback apenas em dev)* | Chave secreta com no mínimo **32 bytes** usada na criptografia AES-256-GCM. **Obrigatória em produção.** |
| `HTTP_PORT` | `8080` | Porta HTTP da API REST. |
| `DB_PATH` | `./data/telegram-monitor.db` | Caminho do banco SQLite (`/app/data/telegram-monitor.db` no Docker). |
| `NTFY_URL` | `https://ntfy.sh` | URL base do servidor `ntfy`. |
| `NTFY_TOKEN` | *(vazio)* | Token Bearer opcional para autenticação no `ntfy`. |
| `NTFY_USERNAME` / `NTFY_PASSWORD` | *(vazio)* | Credenciais Basic Auth opcionais para o `ntfy` (quando `NTFY_TOKEN` não é usado). |
| `NTFY_TOPIC_SEPARATOR` | `-` | Separador aplicado para normalizar `/` nos nomes de tópico enviados ao `ntfy`. |
| `NTFY_TOPIC_PREFIX` | `test-` em dev / vazio em prod | Prefixo opcional adicionado aos tópicos enviados ao `ntfy`. |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` *(em local)* | Origens permitidas separadas por vírgula (ex.: domínio do frontend em produção). |
| `COOKIE_SECURE` | `false` | Força flag `Secure` nos cookies (ativada automaticamente em `APP_ENV=production` ou quando `X-Forwarded-Proto: https` está presente). |
| `DEBUG` | `false` | Quando `true` (ou usando `--debug`), ativa logs `DEBUG` e coleta diagnóstica local na tabela `debug_analyzed_messages`. |
| `GOMEMLIMIT` | `128MiB` *(no Docker)* | Limite suave de memória do runtime Go. |

---

## Como Executar

### 1. Executando Localmente

#### Pré-requisitos
- **Go 1.27+** (ou **Docker / Docker Compose**, caso prefira rodar em container).
- **Make** *(opcional, para usar os atalhos do `Makefile`)*.

#### Passo a passo (Direto com Go)

1. Clone o repositório e entre na pasta do projeto:
   ```bash
   git clone https://github.com/matrocheetos/telegram-monitor.git
   cd telegram-monitor
   ```

2. *(Opcional)* Crie um arquivo `.env` na raiz para customizar `NTFY_URL`, `HTTP_PORT` ou `CORS_ALLOWED_ORIGINS` (o binário carrega `.env` automaticamente se existir; em desenvolvimento os valores padrão já funcionam imediatamente).

3. Inicie o servidor:
   ```bash
   go run ./cmd/telegram-monitor --debug
   ```
   Ou compile e execute via `Makefile` (no Windows também há o script `run.bat`):
   ```bash
   make build
   ./bin/telegram-monitor --debug
   ```

4. Verifique se a API está respondendo:
   - Healthcheck: `http://localhost:8080/api/v1/health`
   - Documentação Swagger: `http://localhost:8080/swagger/`

5. Comandos úteis de desenvolvimento e verificação:
   ```bash
   make test        # Executa todos os testes
   make test-race   # Executa os testes com race detector
   make lint        # Executa golangci-lint
   make vulncheck   # Executa govulncheck
   ```

#### Passo a passo local com Docker Compose

```bash
docker compose up --build
```
O serviço ficará disponível em `http://localhost:8080` com os dados persistidos em `./data`.

---

### 2. Executando em Produção

Em produção, recomenda-se executar o backend via **Docker / Docker Compose** com volume persistente em `/app/data` atrás de um proxy reverso TLS (Caddy, Nginx, Traefik ou Cloudflare Tunnel).

1. Crie um diretório no servidor e copie os arquivos `.env.production.example` (renomeando para `.env`) e `compose.yaml`:
   ```bash
   cp .env.production.example .env
   ```

2. Edite o `.env` com suas configurações reais de produção:
   ```env
   APP_ENV=production
   APP_SECRET_KEY=gere-uma-chave-aleatoria-com-pelo-menos-32-bytes
   NTFY_URL=https://ntfy.seu-dominio.com
   NTFY_TOKEN=
   NTFY_USERNAME=
   NTFY_PASSWORD=
   NTFY_TOPIC_SEPARATOR=-
   NTFY_TOPIC_PREFIX=
   CORS_ALLOWED_ORIGINS=https://seu-frontend.com
   HTTP_PORT=8080
   DB_PATH=/app/data/telegram-monitor.db
   GOMEMLIMIT=128MiB
   ```
   > **Importante:** Gere uma `APP_SECRET_KEY` única e segura (por exemplo, com `openssl rand -hex 32`) e mantenha o mesmo valor entre atualizações para não invalidar as credenciais do Telegram salvas no SQLite.

3. Suba o container usando a imagem oficial do GitHub Container Registry (`ghcr.io/matrocheetos/telegram-monitor:latest`) ou realizando o build local:
   ```bash
   docker compose up -d --build
   ```
   *(Para usar a imagem pré-compilada do GHCR diretamente no `compose.yaml`, basta utilizar `image: ghcr.io/matrocheetos/telegram-monitor:latest` sem a seção `build`.)*

4. Configure seu proxy reverso / túnel TLS apontando para `http://127.0.0.1:8080` garantindo o repasse do cabeçalho `X-Forwarded-Proto: https` (ou defina `COOKIE_SECURE=true` no `.env`).

5. **Configuração inicial (First Boot)**:
   - Acesse a URL do frontend (`telegram-monitor-frontend`) conectado a este backend.
   - Na tela `/setup`, crie a conta de Administrador inicial.
   - Em `/admin/telegram`, informe seu `API_ID` e `API_HASH` (obtidos em `my.telegram.org`), número de telefone e confirme o código OTP (e 2FA, se habilitado) para iniciar o monitoramento em tempo real.
