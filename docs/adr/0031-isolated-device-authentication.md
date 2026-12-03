# ADR0031 — Autenticação de dispositivo isolada da publicação

## Contexto

A emissão QG existe (ADR0010), mas não havia consumidor nem identidade de máquina.
O trabalho offline autorizado permite provar o protocolo sem MariaDB ou credenciais
reais. Código curto não pode virar senha geral, sessão humana ou seletor de tenant.

## Decisão

Implementar serviço com pareamento atômico, posse Ed25519, desafios de 60 segundos,
JWT EdDSA de até 15 minutos registrado por hash e vínculo/revogação rechecados no
PostgreSQL. Mensagens v1 pertencem a `internal/shared/deviceproof`, compartilhável
com o agente sem importar servidor. Um subrouter explícito e cliente OpenAPI são
exercitados por TLS real em banco descartável. Migração forward-only 00025, sem
aplicação automática em DEV, parceiros ou piloto. O router normal não o monta.

A assinatura exige chave própria e versão explícitas: sem geração/fallback no
construtor, reutilização de MFA/release ou chave privada do dispositivo. Projeção,
pin/custódia e ativação de produção serão implementados/revisados separadamente.
Identidade permite futura comunicação de heartbeat mesmo com rede suspensa, mas
não autoriza lotes: plano/loja/grace, módulos e budgets serão revalidados à parte.
Não entrega agente, UI de revogação, heartbeat, upload, fila ou carga analítica.

## Consequências

Tentativas válidas para o serviço são cobradas em contadores duráveis limitados;
corpos HTTP são estritos e limitados. Restam proteção de ingresso para tráfego
malformado, limites por dispositivo/operação, deadlines globais, limpeza agendada
e integração operacional antes da exposição. Pareamento com resposta incerta
preserva a chave original e exige conferir estado, nunca retry cego ou adoção.
O piloto publicado permanece control24/tenant2, sem novo dispositivo ou carga.
