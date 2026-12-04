# F9 — cold resiliente (entrega parcial)

## Implementado
- `history_parts.attempts` deixa de controlar elegibilidade. Satura em 2147483647
  (x86), sem esgotar tentativas; v6 existente não requer recriar tabelas/partes.
- Regressão sintética reproduz o estado autorizado de `history-copia/state.db`,
  aberto somente com `mode=ro`: dia 2026-12-02, parte 1, zero linhas, attempts=20,
  received=0. Fixture usa identidade e payload novos, sem copiar dados reais.
  Antes da correção: calls=1 após 25 novas tentativas; depois: calls=26, uma só
  captura e a mesma chave/geração. Também testa saturação x86.
- Relógio cold independente: recuo exponencial de 1–60 min, jitter de até 25%
  abaixo do teto de cada intervalo; reinício pode antecipar a próxima tentativa,
  mas não troca a chave nem relê geração pending. Sucesso/ociosidade zera recuo.
- Eventos Windows 101/104 incluem etapa e motivo de vocabulário fechado, com
  limite de um evento por par a cada 15 min por processo. Nunca texto de erro,
  corpo, título HTTP não confiável, caminho, token ou valor ERP.
- Cliente preserva status HTTP até em respostas inválidas/HTML, mantendo
  `errors.Is` dos sentinels. Recusas cold conhecidas conservam seu código.
- Gate de release extrai operações de `api/ingest.openapi.yaml` e valida o JSON
  adaptado da MESMA imagem/configuração instalada inventariada pela F7.
  Fallback humano `/v1/*` não conta como rota machine. O arquivo pipeline é um
  overlay: verifica todas as operações batches e capture-authorization que ele
  possui; autenticação/instalação continuam herdadas e verificadas no inventário
  completo. Não altera roteamento remoto nem inventa um Caddyfile instalado.
- Alvo installer produz MSI 0.4.2 x64/x86, não instala.

## Bloqueios — não declarar F9 integralmente concluída
- Causa do lote hot órfão de 14:15 NÃO determinada. Leitura de
  `C:/ProgramData/CRMF.logs` e `C:/ProgramData/CRMF/spool` recusada pelo SO.
  Não foram alteradas ACLs, serviço, instalação ou evidência para contornar isso.
  O antigo caminho INSERT-antes-do-arquivo existia antes de `0f6ed03`; o código
  atual já cria arquivo primeiro e conserva artefato em commit incerto. Isso
  não prova a causa do incidente posterior nem justifica outro reparo às cegas.
  Necessário: acesso autorizado de leitura/cópia sanitizada do catálogo e logs
  do intervalo 14:10–14:20, metadados de arquivos e eventos SCM/Application,
  além da identificação do binário 0.3.2 efetivamente executado.
- Autoteste real `CRMF_SERVICE_INTEGRATION=1 go test
  ./internal/agent/privatefs/servicetest -run TestVirtualServicePrivateFiles
  -count=1 -v` falhou explicitamente em ambos os arches: requer administrador
  elevado. Nenhum substituto de token ou instalação real foi usado.

## Validação
- lint-backend, test-backend, build-backend; Go Windows 386; harnesses
  agent-portable e sales-ingestion; integração PostgreSQL/MariaDB/Azurite;
  captura Mailpit e Trivy 0.76.2 HIGH/CRITICAL da imagem: executados localmente.
  O primeiro test-backend concorrente com build/lint atingiu timeout SCM; a
  repetição sequencial passou. Execução remota do GitHub não foi disparada.
- Leituras auxiliares: pacotes history/spool/managed/deviceclient/privatefs,
  serviço e testes vizinhos, scripts tasks/build/release, CI, Caddy/Compose,
  harnesses, README/runbook, glossário e ADR0044; necessárias para compatibilidade.
