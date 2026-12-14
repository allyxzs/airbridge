# AirBridge v10.0.0

> Infraestrutura de rede comunitária — conhecimento local, comunicação e
> transferência autorizada entre pares que sobrevive sem internet.

<div align="center">
  <img src="assets/airbridge-mark.svg" width="104" alt="Logo do AirBridge" /><br /><br />
  <img src="docs/assets/cover.png" width="920" alt="Painel real de um nó AirBridge v10 com um par online" /><br /><br />
  <img src="https://img.shields.io/badge/vers%C3%A3o-v10.0.0-ff6f59?style=flat-square&labelColor=10303f" alt="Versão" />
  <img src="https://img.shields.io/badge/backend-Go%201.27-3fd0c9?style=flat-square&labelColor=10303f" alt="Backend Go" />
  <img src="https://img.shields.io/badge/frontend-React%2019%20%2B%20TS%20%2B%20Vite-f4b860?style=flat-square&labelColor=10303f" alt="Frontend" />
  <img src="https://img.shields.io/badge/armazenamento-SQLite%20%2B%20blobs%20SHA--256-ede4d3?style=flat-square&labelColor=10303f" alt="Armazenamento" />
  <img src="https://img.shields.io/github/actions/workflow/status/allyxzs/airbridge/backend.yml?style=flat-square&label=CI&labelColor=10303f" alt="CI" />
  <img src="https://img.shields.io/badge/licen%C3%A7a-MIT-ede4d3?style=flat-square&labelColor=10303f" alt="MIT" />
</div>

## O problema

Quando a internet é lenta, medida ou ausente, a comunidade perde acesso a
material de estudo, serviços locais e uns aos outros. O AirBridge mantém uma
camada local independente: cada nó guarda conteúdo, roda serviços e troca
dados autorizados com nós próximos — sem depender de conectividade externa.

![Demonstração real: painel, sincronização, biblioteca, nós e filas](docs/assets/demo.gif)

## O que mudou na v10

A transferência entre pares passou a funcionar de ponta a ponta: o hello
assinado devolve o catálogo de material da comunidade (antes vinha vazio) e o
download entre pares serve o material para pares aprovados que assinam a
requisição com Ed25519 (antes respondia 503 — nenhum fetch completava).
Material privado nunca é anunciado nem servido a pares, e também não pode ser
baixado nem republicado por outro usuário. Entram ainda: catálogo de pares no
centro de sincronização com fetch em um toque (e fila offline quando o nó não
responde), sessões com hash no banco, senhas longas além do limite do bcrypt,
cota que não despeja a biblioteca, senhas de fila sem número duplicado,
configuração tolerante a valores inválidos, beacon assinado na porta
configurada — e o login, que autenticava mas não saía da tela, agora navega
para o painel. Detalhes em `CHANGELOG.md` e `docs/upgrade-v9.5-to-v10.md`.

| Sincronização e catálogo de pares | Biblioteca offline |
|---|---|
| ![Centro de sincronização real](docs/assets/sync.png) | ![Biblioteca real](docs/assets/library.png) |
| **Nós e identidade** | **Filas de atendimento** |
| ![Tela de nós real](docs/assets/nodes.png) | ![Filas reais](docs/assets/queues.png) |

## Como funciona

```mermaid
flowchart LR
  UI[PWA React] <-->|REST + WebSocket| Node[Nó Go]
  Node --> SQLite[(SQLite + migrações)]
  Node --> Blobs[Blobs SHA-256]
  Node --> Queue[Fila durável de sync]
  Node <-->|hello assinado + catálogo + fetch assinado| Peer[Pares autorizados]
  Beacon[Beacon UDP na LAN] --> Node
```

A comunicação entre pares é em nível de aplicação: identidade Ed25519
persistente por nó, desafio-resposta em cada hello, download assinado com
nonce + timestamp (replay rejeitado) e verificação SHA-256 antes de gravar.
Não é roteamento mesh de IP e o AirBridge nunca promete acesso à internet.
A descoberta usa beacon UDP assinado na LAN + registro manual de pares para
redes restritivas (os dois nós registram um ao outro: id + chave pública +
endereço, mostrados na tela **Nodes**).

### Destaques

- **Identidade:** chave Ed25519 persistente; o ID deriva da chave pública e o
  registro valida essa relação.
- **Transferências:** fetch real entre pares com catálogo, fila durável
  (PENDING→CONNECTING→TRANSFERRING→VERIFYING→COMPLETED, com
  RETRYING/FAILED/CANCELLED), backoff exponencial, deduplicação e recuperação
  após reinício.
- **Armazenamento:** deduplicação por hash, dono do material, cota com
  despejo LRU que poupa conteúdo protegido e da biblioteca, restauração de
  arquivo perdido no re-upload, verificação de integridade.
- **Serviços da comunidade:** mensagens com moderação, avisos por prioridade,
  diretório de serviços e filas de senhas — tudo offline.
- **Segurança:** bcrypt (com senhas longas), cookies HttpOnly/SameSite,
  sessões com hash, RBAC (admin/operator/moderator/user/visitor), rate
  limiting, CORS/CSP estritos, material privado invisível para outros
  usuários e para pares.
- **Observabilidade:** `/healthz` (com id e chave pública), `/readyz`,
  métricas Prometheus, logs JSON estruturados e trilha de auditoria.
- **Frontend:** painel, nós, biblioteca, sincronização, mensagens, avisos,
  serviços, filas e diagnóstico; temas claro/escuro; PWA com service worker
  que nunca cacheia API nem tráfego de pares; fila offline no navegador.

## Começando

Requisitos: Go 1.27.4+, Node 24+ ou Docker com Compose.

```bash
# Stack completa (backend + interface pelo proxy)
docker compose up --build
# Interface: http://localhost:8088 — a primeira visita abre o setup do admin

# Desenvolvimento local
cd backend  && AIRBRIDGE_HTTP_ADDR=:8080 go run ./cmd/airbridge
cd frontend && npm install && npm run dev

# Verificação completa
make verify
```

O setup inicial cria o administrador localmente; não existem credenciais
padrão em código ou documentação. Configuração em `.env.example`.

## Demonstração com três nós

```bash
docker compose -f examples/three-node-compose.yml up --build
# nós em :8081 :8082 :8083 — registre os pares pela interface usando o
# id + chave pública de cada nó (GET /healthz) e o endereço alcançável.
```

O broadcast de descoberta pode não atravessar bridges de contêiner; o registro
manual é o caminho confiável e é totalmente suportado.

## Demonstração pública

O build do GitHub Pages serve o frontend real em modo demo explicitamente
rotulado, com dados ilustrativos: **https://allyxzs.github.io/airbridge/**.
O Pages hospeda só a demo estática — o backend Go e o SQLite não rodam lá;
implantações reais usam Docker, binário próprio ou os dois.

![Verificação no terminal](docs/assets/terminal.png)

## Documentação

`ARCHITECTURE.md` (módulos e fluxo de dados), `SECURITY.md` (modelo de
ameaças), `docs/upgrade-v9.5-to-v10.md` (upgrade), `docs/operations.md`
(backup/restauração), `openapi.yaml` (API), `CHANGELOG.md` (histórico) e
`DELIVERY_REPORT.md` (conteúdo e validação da entrega).

## Limites honestos

A troca entre pares é HTTP em nível de aplicação autenticado com Ed25519 —
não é transporte libp2p nem roteamento mesh de IP. Não há compartilhamento de
internet/QoS no sistema operacional nem transcrição de mídia; o mDNS é
representado pelo beacon UDP assinado (descoberta entre sub-redes pede registro
manual). Só material publicado como comunidade/público é anunciado e servido a
pares. A v10 foi verificada localmente com testes Go (incl. `-race`), builds do
frontend e um teste real de dois nós (catálogo, fetch assinado e download
idêntico byte a byte); builds de contêiner e o CI completo são conferidos no
GitHub Actions — veja `DELIVERY_REPORT.md`.

## Licença

MIT. O AirBridge não é sistema de emergência, médico ou meteorológico oficial.
Distribua apenas conteúdo e conectividade que a comunidade está autorizada a
compartilhar.
