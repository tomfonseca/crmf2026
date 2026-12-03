# Instalador LAB separado — definição e pacote integrado

## Autorização e estado

O operador adiou Authenticode por custo e inicialmente autorizou **os passos1 e2**:
definir/implementar a edição LAB e montar seu primeiro pacote integrado.
Depois autorizou explicitamente **o item3**, teste de instalação LAB acompanhado.
A primeira entrada x64 de0.1.8 foi tentada; o operador confirmou Sim nos avisos
LAB/UAC e relatou recusa nativa. Isso não conclui instalação nem aceite dos
passos seguintes. Não converter o adiamento sozinho em autorização de efeito.
[ADR0043](../adr/0043-isolated-unsigned-lab-installer-projection.md).

Há candidatos LAB unsigned0.1.8 x64/x86 montados e qualificados por inspeção e
fixtures. Não são preview/simulação: contêm o controlador/worker nativo, MSI
files-only, updater e agente reais, mas a jornada gráfica/instalação completa
**não foi aceita operacionalmente**. A entrada padrão0.1.8 falhou;0.1.9 x64
corrige um bloqueio reproduzido na custódia de ProgramData, sem nova execução
padrão. Ver [diagnóstico/correção](installer-lab-programdata-fix.md). Nenhum certificado/chave/raiz/confiança foi criado,
importado, acessado ou alterado. TD-WIN-001 continua aberto/adiado para produção.

## Separação da produção

- `scripts/build_installer_journey_lab.py` produz uma projeção privada de fontes
  sob o novo diretório de build, com hashes de origem/projeção. Não altera os
  arquivos Go/C#/builders de produção nem adiciona flag/tag/env de bypass.
- A projeção importa **setuplabfiles**, não setuppublisher. A implementação é
  template próprio em `installer/lab/`: guarda de arquivo NTFS local/read-only,
  single-link/no-reparse e binding compilado de máquina, **sem WinTrust nem
  alegação de editor autenticado**. A prontidão local LAB tem protocolo próprio
  `lab-agent-readiness-observation/v1` e `lab_file_custody_verified`, nunca
  `publisher_verified:true`. O verificador de produção permanece intacto.
- Nomes/pin de certificado não podem ser escolhidos pela interface/argv/env.
  Nenhum certificado real pode ser silenciosamente reinterpretado como LAB.
- Hash de MachineGuid é obtido localmente/read-only, view64 fixa, compilado em
  Go e C#; só o hash entra no candidato privado. Não é segredo, identidade de
  editor nem prova de segurança contra administrador. A restrição é para evitar
  uso acidental deste candidato em outro PC. Não publicar identificador bruto.
- Serviços: **CRMFLabAgent**, **CRMFLabUpdater**. Conta do agente:
  `NT SERVICE\CRMFLabAgent`; SID derivado do catálogo LAB e conferido pela API
  RtlCreateServiceSid, sem registrar serviço/conta. Updater mantém LocalSystem.
- ProgramFiles: `CRMF-LAB`; ProgramData: `CRMF-LAB`, `CRMF-LAB-Updater`,
  `CRMF-LAB-Installer-Journey`, admissão `CRMF-LAB-Loader-Admission-v1.json` e
  staging `CRMF-LAB-Loader-Stage-<uuid>`. Não usa raízes/identidade/arquivo aposentado
  da instalação anterior. As duas arquiteturas compartilham o catálogo LAB:
  não executar ambas como instalações independentes no mesmo PC.
- MSI tem ProductName/UpgradeCode próprios e diretório CRMF-LAB. Continua
  files-only:2 arquivos/2 ACLs exatas, sem tabelas de serviços, Registry ou
  CustomAction. AppSearch consulta somente o catálogo de serviços LAB.
- Título/barra nativa WPF exibem **LAB NÃO ASSINADO**. Antes do UAC há aviso
  explícito, com Não como padrão, somente homologação/não distribuir às lojas.
  O UAC continua real; políticas Windows que bloqueiem unsigned não são relaxadas.
- A cadeia mantém custódia pré-CLR/UAC, ambiente/handles fechados, pipe de segredos,
  origem central HTTPS fixa, filial imutável, DPAPI/ACLs e journal/fence originais.
  A política de editor NÃO existe no LAB; retenção de arquivo não a substitui.
- Retomada exige o guardião/capacidade original viva, nova consulta à árvore e
  ação explícita; operação incerta nunca é repetida. Perda do guardião continua
  fail-closed. SCM/MSI hosted effects não viram quiescentes por job vazio.
- Recibo gerenciado LAB tem scope incompatível com o builder de produção; o
  builder de assinatura permanece exigindo seu pin fonte. Receipt de build não
  equivale a publisher, execução instalada ou autorização de rede/ERP.

## Build e qualificação — ferramentas de desenvolvimento

Não são comandos para o cliente/instalação. Não iniciar MSI/binários avulsos.

```text
python scripts/build_installer_journey_lab.py --architecture amd64 --version 0.1.8 --package-directory <cache-offline> --wix-dll <WiX4> --output-directory <novo-diretorio>
python scripts/test_installer_journey_lab.py --lab-receipt <x64/lab-receipt.json> --lab-receipt <x86/lab-receipt.json> --output-directory <novo-diretorio-de-fixtures>
python -m unittest discover -s tests -p test_build_installer_journey_lab.py
```

Só consulta estática `--inspect-source`/`--inspect-bundle` roda nos artefatos.
Testes C# usam entrada própria de fixture, sem WPF/worker. Os candidatos não são
reassinados/promovidos/editados para fingir outra aprovação. Falhas de build são
preservadas; reconstrução é em novo diretório, sem reaproveitar helpers de operação.

## Evidência e limites

`.tools/installer-lab-v1/build-amd64-07/` e `build-386-03/`:16 passos de build/
verificação por arquitetura, incluindo MSI real lido mode0, máquina local/arquivo
retido e2 testes SID/ACL por arquitetura, sem skips/casos vazios aceitos.

`qualified-02/receipt.json`:22 verificações com resultados esperados, incluindo
plano real C# aceito canonicamente pelo Go LAB, rejeição desse plano pelo Go de
produção, serviço produção recusado no LAB, outra máquina recusada em fixture
compilada separada e regressão do publisher de produção nas duas arquiteturas.
São testes de fonte/primitivas, não prova de conta de serviço/ACL instalada/ERP.

Preservados: builds iniciais com falta de lock/licença na projeção, vet no código
WinTrust desnecessariamente copiado (substituído por package LAB próprio), erro
na assinatura do helper testenv e seleção SID sem casos. Builds finais exigem
2 PASS reais por suite LAB/SID; não usar os candidatos intermediários como aceite.

O incremento histórico dos passos1–2 não executou entrada padrão/UAC/WPF/MSI.
No item3 posterior houve uma única entrada padrão0.1.8 x64 e relato humano de Sim
no LAB/UAC, seguida de aviso nativo de falha. Não foi confirmado staging/WPF,
instalação MSI ou efeito SCM; inventários delimitados seguintes não encontraram
as raízes/serviços/produtos selecionados. Ausência não é prova universal de writers.
Não houve pairing/revogação/código novo, ERP/arquivo aposentado ou limpeza; houve
somente nova consulta central read-only após desbloqueio local da chave original.
O candidato corrigido0.1.9 x64 está compilado/qualificado, não executado. Prévia
Downloads intocada. Nova tentativa exige gates frescos e acompanhamento humano;
não repetir o launcher consumido nem reativar captura/rehearsal ERP.
