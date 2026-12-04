# Instalador simplificado do agente (piloto)

Substitui, para o piloto, a jornada de 40 telas, o bootstrap do updater e a
edição LAB. O código antigo continua no repositório até ser arquivado.

## O que a pessoa na loja faz

1. Abre `CRMF-Agente-<versão>-x64.msi` e confirma o UAC.
2. **Conectar à loja**: digita o código de pareamento do QG e a senha do usuário
   de leitura do ERP. Porta (3306) e usuário (`crmf_leitura`) vêm preenchidos.
3. **Instalando**: o MSI copia o agente, registra o serviço e roda a configuração.
4. Aparece uma mensagem com o resultado: "Loja conectada" (rede e loja vindas da
   central) ou o que deu errado. Depois, a tela "Instalação concluída".

Se algo falhar, os arquivos ficam instalados. **Menu Iniciar → CRMF → Configurar
CRMF** abre a mesma configuração no console (pede o UAC) para tentar de novo.

## Como funciona

- `installer/simple/CrmfAgente.wxs`: MSI WiX padrão, sem extensões. Instala
  `agent.exe` em `Program Files\CRMF Agente`, registra `CRMFAgent`
  (`NT SERVICE\CRMFAgent`, início automático) e cria o atalho. `MajorUpgrade`
  cuida das atualizações; em atualização a tela de conexão é pulada.
- Após registrar o serviço, duas ações elevadas obrigatórias preparam a execução:
  `setup-service-recovery` configura a API nativa SCM (reinício em 60 s na primeira,
  segunda e demais falhas, reset em 86400 s, inclusive saídas não zero sem crash);
  `setup-logs --state ...` cria/valida o sidecar privado completo, com marcador e ACL
  para SYSTEM, administradores e o SID fixo de `NT SERVICE\CRMFAgent`.
  Falha nessas ações impede concluir o MSI. Não iniciam o serviço, acessam ERP ou
  criam identidade. As tabelas MSI ServiceConfig não são usadas (aviso WiX WIX1149).
- O sidecar permanece em `C:\ProgramData\CRMF.logs`, fora do inventário de estado
  para preservar rollback. Diretórios existentes inseguros/parciais não são adotados.
  O JSONL registra início e resultado de ciclo; o resultado inclui `duration_ms`.
  Eventos de Aplicação 100/101 indicam falha de ciclo/heartbeat, e 102 identifica a
  etapa que interrompeu a execução para inspeção, sem texto do ERP.
- `agent setup` (`cmd/agent/setup.go`), rodado pelo MSI como SYSTEM:
  1. se o serviço já está rodando, não faz nada;
  2. se já existe `C:\ProgramData\CRMF`, retoma: pareado → só inicia o serviço;
     pareamento incerto → confirma com a chave original; só iniciado → pareia;
  3. senão: valida o código na central (`/v1/devices/install/prevalidate`, não
     consome o código), testa o ERP (`source.Diagnose`), grava a configuração
     protegida (`managed.Create`, DPAPI), pareia e inicia o serviço.
  Nunca apaga nem substitui estado existente.
- Resultado sem segredos em `C:\ProgramData\CRMF-Setup\resultado.json`;
  `agent setup-result` mostra a mensagem. Sucesso grava
  `HKLM\SOFTWARE\CRMF\Agente\Configured=1`.

## Gerar o MSI (Windows)

```
python scripts/tasks.py installer  # versão 0.3.1, x64 e x86; não instala
# Para outra versão:
python scripts/build_simple_installer.py --version 0.3.1
python scripts/build_simple_installer.py --version 0.3.1 --architecture 386
```

Saída em `dist/`. `--origin` troca a central (padrão `https://api.crmfarma.app.br`).

## Limites aceitos no piloto

- MSI sem assinatura: o Windows mostra o aviso do SmartScreen.
- A senha do ERP vai do MSI ao `agent setup` pela linha de comando de um processo
  SYSTEM (não visível a usuários comuns; propriedades ocultas nos logs do MSI).
- Sem updater automático: atualizar = rodar o MSI novo.
- Servidor do ERP precisa ser este computador e o banco `gerente` (regra já
  existente em `source.Config`).
- A coleta contínua depende do que o serviço do agente já faz hoje (presença e
  envio de lotes preparados); o instalador não muda isso.
