# AirBridge

> Internet compartilhada, conhecimento local e serviços essenciais — mesmo quando a internet vai embora.

<div align="center">
  <img src="assets/airbridge-mark.svg" alt="AirBridge" width="128" />
  <br /><br />
  <img src="assets/dashboard-preview.svg" alt="AirBridge community network dashboard" width="920" />
  <br /><br />
  <a href="https://github.com/allyxzs/airbridge/actions"><img src="https://img.shields.io/badge/status-prototype-f4b860?style=flat-square&labelColor=10303f" alt="Prototype status" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-3fd0c9?style=flat-square&labelColor=10303f" alt="MIT license" /></a>
  <a href="https://github.com/allyxzs/airbridge"><img src="https://img.shields.io/badge/interface-community_network-ff6f59?style=flat-square&labelColor=10303f" alt="Community network interface" /></a>
</div>

## O que é o AirBridge?

AirBridge é uma plataforma de rede comunitária para distribuir conectividade, conteúdos e serviços entre dispositivos próximos. Ela foi pensada para comunidades isoladas ou com infraestrutura instável, onde uma rede local pode continuar sendo útil mesmo quando o link externo cai.

O projeto combina uma malha de nós, cache distribuído, biblioteca educacional offline, compartilhamento autorizado de arquivos, sincronização oportunista e observabilidade da infraestrutura em uma experiência simples para pessoas da comunidade e para quem cuida da rede.

## Visão do produto

A interface inicial transforma a operação da rede em uma paisagem legível: nós conectados aparecem como uma malha viva, conteúdos compartilhados viram uma biblioteca local, e a largura de banda é apresentada como um recurso comum que pode ser acompanhado e administrado.

![Fluxo de sincronização da malha](assets/network-flow.svg)

## Capacidades previstas

| Área | Papel no AirBridge |
| --- | --- |
| Rede comunitária | Descoberta, identificação e estado dos nós locais |
| Cache distribuído | Entrega local de conteúdos populares e redução de tráfego externo |
| Biblioteca offline | Conteúdos educacionais, saúde e agricultura disponíveis sem internet |
| Sincronização | Troca de mudanças quando algum nó recupera conectividade |
| Compartilhamento | Arquivos e serviços com autorização local |
| Largura de banda | Acompanhamento de uso e políticas de acesso justo |
| Serviços locais | Quadro comunitário, fila da clínica, troca de arquivos e clima |
| Monitoramento | Saúde dos nós, sinal, uso, alertas e última sincronização |

## Interface incluída

O protótipo web responsivo inclui uma visão geral operacional com indicadores de dispositivos ativos, nós conectados, solicitações da biblioteca e dados compartilhados. Também inclui uma visualização da malha comunitária, conteúdos em destaque, serviços locais e acompanhamento da cota diária de banda.

![Prévia animada da malha](assets/network-demo.svg)

## Como usar

Abra `index.html` em qualquer navegador moderno — a interface funciona inteiramente offline, sem dependências. Para compartilhar na rede local, sirva a pasta com qualquer servidor estático (`npm start` usa `npx serve`).

## Estrutura

```text
airbridge/
├── index.html                 # Interface principal
├── styles.css                 # Sistema visual responsivo
├── app.js                     # Interações leves da interface
├── assets/
│   ├── airbridge-mark.svg     # Marca vetorial
│   ├── dashboard-preview.svg  # Print vetorial do dashboard
│   ├── network-flow.svg       # Diagrama de arquitetura local
│   └── network-demo.svg       # Demonstração visual animada em SVG
├── LICENSE
└── README.md
```

## Princípios de design

**Local primeiro.** A experiência parte do que existe dentro da comunidade, não da dependência de um servidor distante.

**Estado compreensível.** Saúde, disponibilidade e sincronização aparecem em linguagem simples, com sinais visuais que não dependem apenas de cor.

**Acesso justo.** A rede é um bem compartilhado. O uso de banda é visível e pode ser administrado sem esconder o custo coletivo.

**Tecnologia com rosto humano.** A interface evita jargão de infraestrutura quando uma pessoa só precisa saber o que está disponível, o que precisa de atenção e o que pode fazer agora.

## Direção visual

A identidade usa a ideia de um porto ao entardecer: azul profundo para a infraestrutura, areia para a leitura, coral para ação e teal para sinais de vida. A malha de nós é o elemento memorável — uma cartografia abstrata da proximidade e da cooperação.

## Estado do projeto

Este repositório contém o primeiro protótipo visual e estrutural do AirBridge. A camada de dados, descoberta de nós, cache, autenticação, sincronização e políticas de rede são os próximos blocos de produto a serem conectados à interface.

## Licença

Distribuído sob a licença MIT. Consulte [`LICENSE`](LICENSE).
