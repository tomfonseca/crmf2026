# UAC com origem retida e retomada no guardião original

O entry nativo verifica o editor e mantém arquivo/ancestrais NTFS originais antes
do UAC. Eleva o mesmo EXE uma vez por ShellExecuteExW, sem comando shell nem
credencial própria; o filho revalida origem, pares nativos de pipe/PID e
Volume/FileID/SHA256 antes de escrever qualquer estado. O filho entra em job sem
kill/breakaway e duplica somente QUERY/READ_CONTROL ao pai. ACK perdido conserva
o mesmo processo/job: não autoriza outra elevação ou abandono dos descendentes.

Interrupção gráfica retém a capacidade/lock no guardião nativo original, sem
serviço ou auto-start novo. Outra invocação admitida do MESMO arquivo pode pedir
continuação por pipe local BA/SYSTEM e identidade de processo/editor/arquivo;
Next ainda consulta o job original e só então transfere a custódia. UI ativa não
recebe segundo despacho. Falha da UI com árvore positivamente encerrada conserva
**falha**, permitindo apenas uma nova sessão explicitamente solicitada que começa
por Inspect e mantém os fences do produto. Não vira “pausa/sucesso confirmado”.

Perder o guardião/capacidade continua recusando reabertura por journal, PID ou
nome de objeto. Uma fixture confirmou que OpenJobObject pode retornar NOT_FOUND
ainda com processo associado vivo após fechar a última handle: existência do
objeto kernel e disponibilidade do nome não são a mesma prova. Não implementar
recuperação automática usando essa ausência. Jobs não cobrem brokers SCM/MSI;
seus efeitos permanecem reconciliados por seus protocolos, nunca repetidos.

Fixtures Go com UAC real x64/x86 comprovaram o mecanismo nativo, sem verificar
editor positivo nem executar produto. Fonte/fixtures/candidatos privados não são
aceite de UAC da distribuição assinada, editor ou instalação.
Assinatura operacional continua obrigatória; adiamento da contratação não barra
fonte/testes e não autoriza raiz LAB, certificado criado/importado ou bypass.
