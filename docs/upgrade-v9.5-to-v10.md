# AirBridge v9.5 → v10

A v10 faz a transferência entre pares funcionar de ponta a ponta e endurece o nó.
Mantenha o volume `/data` existente ao trocar o contêiner: a migração 003 é
aditiva (dono do blob, guarda de setup, índices) e roda sozinha na subida.

## O que muda para quem opera

- **Catálogo e download entre pares de verdade.** O hello assinado agora
  devolve o catálogo de material da comunidade (antes vinha vazio) e
  `GET /peer/blobs/{sha256}` serve o material para pares aprovados que assinam
  a requisição com Ed25519 (antes respondia 503). Material privado ou não
  registrado nunca é anunciado nem servido a pares.
- **Registro de par validado.** O ID precisa ser o derivado da chave pública e
  o endereço precisa ser uma URL http(s) válida. Registros antigos com ID que
  não bate com a chave param de funcionar — registre de novo com os valores da
  tela **Nodes** do outro nó (agora ela mostra id + chave pública deste nó).
- **Sessões com hash.** Tokens de sessão são guardados como SHA-256; sessões
  antigas em texto puro são convertidas no primeiro uso, sem deslogar ninguém.
- **Configuração tolerante.** Valores inválidos nas variáveis `AIRBRIDGE_*`
  caem para padrões seguros. `AIRBRIDGE_SEED_PEERS` foi removida (nunca foi
  usada); pares são registrados pela interface.
- **Beacon v10.** Anúncios UDP assinam porta + timestamp e são anunciados na
  porta configurada. Nós v9.5 e v10 não se descobrem pelo beacon (registro
  manual continua funcionando entre versões para o hello; o download assinado
  exige v10 dos dois lados).
- Service worker: cache `airbridge-shell-v10`.

## Verificação

`make verify` (gofmt + vet + testes Go + typecheck/build do frontend).
