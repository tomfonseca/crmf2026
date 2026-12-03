# Custódia da árvore nativa sem kill e continuação por capacidade viva

A saída do WPF não prova término dos workers descendentes. O launcher associa o
processo a um Job Object sem kill-on-close/breakaway **atomicamente na criação**
(`PROC_THREAD_ATTRIBUTE_JOB_LIST`), em vez de criar e depois atribuir/suspender:
falha de configuração/compatibilidade recusa sem fallback desprotegido ou órfão
suspenso que exigiria kill. Guarda original só é liberada após saída do processo
raiz e contagem nativa zero no mesmo job; erro de consulta preserva quarentena.

Para outra sessão gráfica, `RunContinuable` retém job/custódia/lock originais;
`Next` exige consulta nativa nova e transfere essa capacidade uma única vez,
com intent/result novos e limitados, sem sobrescrever o handoff anterior ou
repetir efeitos do produto. Fechamento/crash/perda da capacidade não autoriza
reconstituí-la por PID ausente, inspector encerrado ou booleano em journal.
A reabertura sem capacidade após handoff segue bloqueada.
[ADR0042](0042-guarded-uac-and-original-guardian-resume.md) registra o protocolo
posterior de nova invocação admitida para o MESMO guardião ainda vivo.

O job não controla os serviços SCM/Windows Installer hospedados pelo OS. Seus
efeitos continuam dependendo dos fences, recibos e reconciliação já existentes;
não há aceite de conta/ERP, pedido de UAC, assinatura substituta ou autorização
para terminar processos. Fonte/fixtures não são homologação operacional.

[Job lists](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute)
· [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects)
· [Informação básica](https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-jobobject_basic_accounting_information).
