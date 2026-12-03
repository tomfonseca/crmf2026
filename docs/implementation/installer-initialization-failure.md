# Falha inicial tipada: encerrar guardas sem abandonar efeitos

## Problema

A mensagem genérica58 podia significar falha de `JourneyPackageAuthority.Open`
ou exceção posterior do runner WPF/backend. Não se pode transformar esse número
em prova de que nenhum worker foi despachado: o runner pode ter iniciado efeitos.
`RunContinuable` conservava corretamente a custódia dessa incerteza, mas uma falha
real de abertura anterior ao backend também mantinha um guardião sem utilidade.

## Distinção implementada no fonte

O entry chama `OpenAndRun` com dois delegates fixos: a fábrica real da autoridade
e o runner WPF real. Não há flag, ambiente ou entrada do usuário que escolha
outra fábrica ou emita o status. A fábrica apenas admite/retém arquivos e prepara
os payloads; **não pode construir backend, iniciar workers, serviços, MSI ou rede**.
Esse é o invariante que permite a distinção:

- falha ou null da fábrica, sem invocar o runner:74 reservado;
- exceção do runner, tentativa do runner de retornar74, ou falha de Dispose:58;
- demais retornos do runner continuam0/72/73 conforme o controlador;
- o resultado74 é erro, nunca instalação ou ausência global de escritores.

No módulo nativo, somente74 no **primeiro** handoff não entra na retenção para
Next. Continua sendo necessário comprovar saída da raiz e término integral do
job original, com política nativa íntegra, além de fechar escopo/guardas com
sucesso. Qualquer espera/consulta/close incerto conserva custódia/quarentena.
A saída final é falha; `handoff_unconfirmed:true` e
`operational_confirmed:false` permanecem no resultado. Não nasce capacidade de
continuação, não se repete Run e não se apaga estágio ou admissão permanente.

Em uma sessão retomada,74 **continua retido como falha**: podem existir efeitos
SCM/MSI de sessões anteriores. Ausência de descendentes no job não resolve esses
efeitos. O protocolo não recebe novo comando público de encerramento/retry/reset.

## Testes e limites

- Regressão nativa falhou antes da mudança:74 inicial conservava retenção inútil;
  os casos de consulta/close continuam exigindo prova original.
- Teste C# atravessa o mesmo `OpenAndRun` usado pelo Main: fábrica falha/null,
  runner falha, Dispose falha, retorno normal e tentativa de retornar74 pelo
  runner. Falhou antes da distinção e passou depois.
- Fixture Windows adicional usa o launcher/job real e um processo Go sintético
  pessoal com descendente. Mesmo após a raiz retornar74, a execução não termina
  enquanto o descendente está ativo; após saída normal dele, fecha uma vez e
  continua retornando erro. Não usa serviço, UI de produto ou UAC.
- Suíte staging x64/x86 e fixtures C# x64/x86 passaram; evidência privada em
  `.tools/installer-initialization-exit-v1/`. Não é aceite de instalação.

## Não é correção retroativa do LAB0.1.9 em memória

A tentativa antiga contém o Main genérico58 e o coordenador antigo. Corrigir o
fonte não modifica processos carregados, não converte seu resultado58 em74 e não
permite trocar seus bytes. Nenhum encerramento/limpeza do LAB antigo foi feito
para validar esta mudança. Continua proibido inferir custódia/quiescência de
PID/pipe/job-name ausente ou de um journal.

A tentativa atual permanece preservada. Um eventual encerramento externo
excepcional exigiria autorização explícita separada da autorização genérica de
continuar, conferência administrativa e prova adequada dos processos/escopos e
possíveis efeitos. Esta implementação não fornece nem executa esse procedimento.
Sem isso, não existe retomada segura já disponível para carregar fonte nova na
tentativa antiga. Assinatura permanece adiada e o gate de editor não foi alterado.
