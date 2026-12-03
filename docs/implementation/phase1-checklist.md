# Fase 1 — Backlog completo; piloto tem fila própria

> **Não executar esta lista linearmente para liberar o piloto.** A prioridade
> é o [piloto em duas fases](pilot-two-phases.md), conforme ADR0020.
> Os IDs/status abaixo são preservados como backlog do produto completo;
> segurança necessária ao recorte continua obrigatória, mas M1 completo,
> QG comercial, cobrança, MSI/OTA e e-mail não são gates do piloto.

Plano vigente: [VPS-first](vps-first-plan.md), [ADR0018](../adr/0018-vps-first-production-strategy.md).

`[x]` implementado/validado no escopo indicado; `[ ]` pendente; `⏭` ignorado pelo usuário.
Checks locais não equivalem a deploy, CI remoto da alteração, merge ou aceite público.
M0 foi encerrado com ressalvas explícitas; M1 continua parcial. IDs existentes
foram preservados; 309–336 foram replanejados para VPS e 382–500 detalham novas
unidades. AWS/GCP não são mais pré-requisitos da primeira produção.

Ordem por dependência no plano vinculado, não necessariamente numérica. Itens
440–450 são avaliação/migração futura e não condicionam o aceite inicial da fase 1;
437 só se aplica se 100 lojas fizerem parte do perfil aprovado. Nenhuma compra,
upgrade, envio real, mudança DNS ou novo onboarding administrativo é autorizado
por esta lista. Mailpit continua local; não há liberação automática dos guards.

## M0 — Fundação

1. [x] Criar monorepo Go e workspace React/TypeScript.
2. [x] Criar comandos de desenvolvimento, geração, teste e build.
3. [x] Subir ambiente local isolado do ERP restaurado.
4. [x] Configurar migrações e consultas SQL geradas.
5. [x] Configurar contratos OpenAPI e clientes gerados.
6. [x] Configurar lint, testes e verificações de segurança.
7. [x] Criar base Terraform de homologação — histórico Azure preservado.
8. [x] Publicar borda web de homologação com DNS e HTTPS.
9. [x] Concluir CI do PR #27 — revisão b3151ad, sem incluir alterações posteriores.
10. ⏭ Configurar proteção de main e revisão obrigatória.
11. ⏭ Revisar os PRs pendentes individualmente.
12. ⏭ Integrar somente PRs aprovados.
13. [x] Registrar aceite formal do M0 — encerrado com ressalvas.

## M1 — Autenticação e conta

14. [x] Separar identidade e controle por schemas e permissões.
15. [x] Criar administrador inicial por comando protegido.
16. [x] Implementar senha Argon2id e bloqueio de senhas comuns.
17. [x] Implementar bloqueio progressivo e limite por IP.
18. [x] Implementar sessões opacas e cookies seguros.
19. [x] Separar sessões QG e cliente.
20. [x] Implementar login com senha.
21. [x] Implementar cadastro inicial de passkey.
22. [x] Implementar verificação de passkey.
23. [x] Exigir MFA para usuários internos.
24. [x] Implementar códigos de recuperação de uso único.
25. [x] Implementar logout.
26. [x] Implementar troca da própria senha.
27. [x] Implementar listagem das próprias sessões.
28. [x] Implementar encerramento das próprias sessões.
29. [x] Implementar consumo de link de redefinição.
30. [x] Implementar formulário de nova senha.
31. [x] Implementar pedido de recuperação sem consulta síncrona à conta.
32. [x] Implementar fila protegida e limites de recuperação.
33. [x] Implementar entrega local separada pelo Mailpit.
34. [x] Testar recuperação HTTP preservando a mesma passkey.
35. [ ] Listar passkeys cadastradas na conta.
36. [ ] Cadastrar passkey adicional com prova atual.
37. [ ] Remover passkey com prova atual.
38. [ ] Impedir remoção do último fator obrigatório.
39. [ ] Regenerar códigos de recuperação com prova atual.
40. [ ] Invalidar códigos anteriores após regeneração.
41. [ ] Implementar configuração de MFA obrigatório por rede.
42. [ ] Aplicar mudança de política MFA às sessões existentes.
43. [ ] Implementar envio de recuperação pelo provedor transacional escolhido.
44. [ ] Testar recuperação no navegador sem interceptar a API.
45. [ ] Validar passkey com autenticador físico.
46. [ ] Validar autenticação pública com custódia aprovada.
47. [ ] Encerrar dependência operacional do Keycloak legado.

## M1 — Usuários, convites e autorização

48. [x] Resolver usuário, papéis e lojas pela sessão.
49. [x] Separar autorização QG e cliente.
50. [x] Revalidar grants e estados durante o acesso.
51. [x] Revogar sessões após mudanças sensíveis.
52. [x] Implementar listagem autorizada de usuários da rede.
53. [x] Implementar criação de convite.
54. [x] Reservar quota de usuário atomicamente.
55. [ ] Implementar entrega do convite; validar localmente e depois com provedor real aprovado.
56. [ ] Implementar aceite de convite de uso único, válido por 72 horas.
57. [ ] Implementar formulário de aceite sem sessão automática.
58. [ ] Implementar alteração de papel.
59. [ ] Implementar alteração das lojas permitidas.
60. [ ] Implementar desativação de usuário.
61. [ ] Impedir concessão de permissões superiores às do operador.
62. [ ] Implementar cadastro autorizado de usuários internos.
63. [ ] Implementar convite do primeiro administrador de cada rede.
64. [ ] Testar cada operação pelos cinco papéis.
65. [ ] Testar usuário tentando acessar outra rede.
66. [ ] Testar funcionário tentando acessar outro vendedor.

## M1 — Planos, redes e lojas

67. [x] Implementar cadastro e edição de planos.
68. [x] Impedir exclusão de plano em uso.
69. [x] Resolver limites e módulos efetivos.
70. [x] Implementar cadastro e edição comercial de redes.
71. [x] Provisionar schema e role isolados por rede.
72. [x] Implementar provisionamento retomável em processo separado.
73. [x] Validar isolamento por conexão real de tenant.
74. [x] Implementar cadastro e edição de lojas.
75. [x] Aplicar quota transacional de lojas.
76. [x] Implementar emissão e revogação de código de pareamento.
77. [ ] Implementar troca de plano da assinatura.
78. [ ] Implementar edição validada dos overrides.
79. [ ] Implementar suspensão de rede.
80. [ ] Implementar reativação de rede.
81. [ ] Implementar cancelamento de rede.
82. [ ] Bloquear login de assinatura suspensa.
83. [ ] Bloquear API de cliente de assinatura suspensa.
84. [ ] Incluir módulos e limites autorizados em `/me`.
85. [ ] Aplicar bloqueio de módulos em cada rota correspondente.
86. [ ] Aplicar corte de histórico e informá-lo na resposta.
87. [ ] Aplicar permissões de plano nos menus.
88. [ ] Demonstrar criação completa de rede pelo QG.
89. [ ] Registrar aceite formal do M1.

## M2 — Conector Linx Big

90. [x] Restaurar a base de referência.
91. [x] Inventariar tabelas, colunas e relações inferidas.
92. [x] Reconciliar amostras de vendas com evidências autorizadas.
93. [x] Criar verificação de colunas proibidas.
94. [ ] Concluir verificação de integridade da base restaurada.
95. [ ] Confirmar fuso horário dos movimentos.
96. [ ] Confirmar chave estável de venda e item.
97. [ ] Fechar regras de cancelamento.
98. [ ] Fechar regras de devolução.
99. [ ] Fechar regras de arredondamento.
100. [ ] Definir cursor confiável ou estratégia equivalente.
101. [ ] Definir reconciliação para alterações sem cursor confiável.
102. [ ] Resolver origem e ausência do custo.
103. [ ] Registrar ADR do CMV.
104. [ ] Escrever SQL de vendas quentes.
105. [ ] Escrever SQL de reconciliação.
106. [ ] Escrever SQL de produtos.
107. [ ] Escrever SQL de vendedores.
108. [ ] Escrever SQL de estoque.
109. [ ] Criar YAML versionado do conector.
110. [ ] Implementar mapeador de vendas.
111. [ ] Implementar mapeador de produtos.
112. [ ] Cobrir todas as colunas utilizadas com testes.
113. [ ] Documentar usuário MariaDB somente leitura.
114. [ ] Registrar aceite formal do M2.

## M3 — Identidade e controle do dispositivo

115. [ ] Implementar consumo atômico do código de pareamento.
116. [ ] Implementar proteção contra adivinhação de códigos.
117. [ ] Gerar chave Ed25519 no dispositivo.
118. [ ] Implementar cadastro da chave pública.
119. [ ] Revogar dispositivo anterior ao reparar a mesma loja.
120. [ ] Implementar desafio de uso único, válido por 60 segundos.
121. [ ] Trocar desafio assinado por token de 15 minutos.
122. [ ] Validar dispositivo, tenant e loja em cada requisição.
123. [ ] Implementar revogação de dispositivo.
124. [ ] Implementar configuração derivada do plano.
125. [ ] Implementar download e verificação do conector assinado.
126. [ ] Implementar recebimento de heartbeat.
127. [ ] Implementar entrega e confirmação de comandos.
128. [ ] Implementar comando de antecipação da trilha fria.
129. [ ] Implementar comando de ressincronização.
130. [ ] Implementar envio de diagnóstico sem segredos.

## M3 — Extração e envio pelo agente

131. [ ] Implementar armazenamento de segredos com DPAPI.
132. [ ] Implementar estado e fila persistentes em SQLite.
133. [ ] Implementar agendador com prioridade da trilha quente.
134. [ ] Aplicar intervalo do plano com jitter.
135. [ ] Executar consultas ERP somente leitura.
136. [ ] Ler dados em páginas.
137. [ ] Escrever Parquet tipado com compressão.
138. [ ] Calcular checksum do arquivo.
139. [ ] Confirmar lote e cursor atomicamente na fila local.
140. [ ] Implementar sobreposição segura do cursor.
141. [ ] Usar horário de referência do ERP.
142. [ ] Recuperar trilha fria perdida após reinicialização.
143. [ ] Implementar limite e pausa por spool cheio.
144. [ ] Implementar anúncio de lote.
145. [ ] Gerar URL temporária de upload restrita a um objeto.
146. [ ] Implementar upload direto ao armazenamento de objetos.
147. [ ] Implementar confirmação de upload.
148. [ ] Enfileirar processamento atomicamente com a confirmação.
149. [ ] Implementar deduplicação de lotes.
150. [ ] Implementar retry de upload com backoff.
151. [ ] Excluir arquivo local somente após confirmação segura.
152. [ ] Aplicar limite de 256 MB por lote.
153. [ ] Aplicar limites de frequência por dispositivo e stream.
154. [ ] Aplicar carência de ingestão após suspensão.
155. [ ] Manter heartbeat aceito durante suspensão comercial.

## M3 — Serviço Windows e MSI

156. [ ] Registrar serviço `CRMFAgent`.
157. [ ] Registrar serviço `CRMFUpdater`.
158. [ ] Configurar contas dos serviços.
159. [ ] Configurar inicialização automática dos serviços.
160. [ ] Implementar rotação limitada de logs.
161. [ ] Implementar execução em modo console.
162. [ ] Criar instalador WiX.
163. [ ] Proteger parâmetros sensíveis contra logs do instalador.
164. [ ] Testar conexão ERP durante instalação.
165. [ ] Testar pareamento durante instalação.
166. [ ] Desfazer instalação incompleta com segurança.
167. [ ] Validar instalação silenciosa.
168. [ ] Validar desinstalação.
169. [ ] Validar builds Windows amd64.
170. [ ] Demonstrar lote real chegando ao armazenamento como `uploaded`.
171. [ ] Registrar aceite formal do M3.

## M4 — Modelo analítico e processamento

172. [x] Criar dimensão de produtos — schema v2, validado localmente.
173. [x] Criar dimensão de vendedores — schema v2, validado localmente.
174. [x] Criar fato de itens de venda — schema v2, validado localmente.
175. [ ] Criar fato de estoque diário.
176. [ ] Criar staging por lote.
177. [ ] Criar partições mensais.
178. [ ] Implementar consumo River no worker comum.
179. [ ] Serializar processamento por tenant e loja.
180. [ ] Recalcular e validar checksum recebido.
181. [ ] Validar versão, colunas e tipos do Parquet.
182. [ ] Implementar quarentena.
183. [ ] Carregar staging por `COPY`.
184. [ ] Implementar upsert de vendas incrementais.
185. [ ] Implementar substituição transacional da janela reconciliada.
186. [ ] Implementar atualização completa de produtos.
187. [ ] Implementar atualização completa de vendedores.
188. [ ] Implementar snapshots de estoque.
189. [ ] Recalcular agregado diário de loja.
190. [ ] Recalcular agregado horário.
191. [ ] Recalcular agregado por produto.
192. [ ] Recalcular agregado por categoria.
193. [ ] Recalcular agregado por vendedor.
194. [ ] Atualizar resumo `store_today`.
195. [ ] Publicar agregado reduzido em `platform`.
196. [ ] Confirmar processamento e atualizar última carga.
197. [ ] Implementar retries limitados de falhas transitórias.
198. [ ] Testar reprocessamento idempotente.
199. [ ] Implementar varredura de uploads não confirmados.
200. [ ] Implementar manutenção antecipada de partições.
201. [ ] Implementar retenção por plano.
202. [ ] Implementar reprocessamento a partir do bruto.
203. [ ] Implementar migração sequencial dos tenants.
204. [ ] Reconciliar janeiro–abril/2026 nas três lojas pelo pipeline completo.
205. [ ] Registrar aceite formal do M4.

## M5 — API de indicadores

206. [ ] Implementar lojas autorizadas e saúde dos dados.
207. [ ] Implementar resumo de indicadores.
208. [ ] Implementar comparação com período anterior equivalente.
209. [ ] Implementar série diária.
210. [ ] Implementar série horária com limite de período.
211. [ ] Implementar mix.
212. [ ] Implementar curva ABC paginada.
213. [ ] Implementar consulta e detalhe de produto.
214. [ ] Implementar ranking de vendedores.
215. [ ] Restringir funcionário à própria linha e posição.
216. [ ] Implementar comparativo de lojas.
217. [ ] Implementar resumo de hoje.
218. [ ] Implementar leitura de metas.
219. [ ] Implementar gravação autorizada de metas.
220. [ ] Implementar exportação CSV autorizada.
221. [ ] Informar atualização dos dados por loja.
222. [ ] Implementar ETag dos indicadores.
223. [ ] Testar ausência de dados sem inventar valores.

## M5 — Dash real

224. [x] Criar demonstração sintética separada de desempenho e metas.
225. [x] Criar base compartilhada de autenticação e temas.
226. [ ] Consolidar componentes do design system autorizado.
227. [ ] Completar wrappers dos gráficos exigidos.
228. [ ] Conectar filtro global de período à URL.
229. [ ] Conectar seletor de lojas ao escopo autorizado.
230. [ ] Implementar Visão geral com API real.
231. [ ] Implementar Hoje com atualização automática.
232. [ ] Implementar Mix com API real.
233. [ ] Implementar Produtos com API real.
234. [ ] Implementar Lojas com API real.
235. [ ] Implementar Vendedores com API real.
236. [ ] Conectar Meu desempenho à API real.
237. [ ] Conectar Metas à API real.
238. [ ] Implementar tela de usuários da rede.
239. [ ] Mostrar bloqueios de módulo pelo plano.
240. [ ] Mostrar avisos de atraso e indisponibilidade.
241. [ ] Identificar valores do dia como parciais.
242. [ ] Disponibilizar tabelas alternativas aos gráficos.
243. [ ] Validar teclado, contraste e responsividade.
244. [ ] Executar fluxos reais dos três papéis de cliente.
245. [ ] Registrar aceite formal do M5.

## M6 — QG completo

246. [x] Implementar shell e navegação do QG.
247. [x] Implementar telas reais de planos.
248. [x] Implementar cadastro comercial e preparação de redes.
249. [x] Implementar telas reais de lojas.
250. [x] Implementar tela de emissão de pareamento.
251. [ ] Completar aba de assinatura da rede.
252. [ ] Completar aba de usuários da rede.
253. [ ] Completar aba de cobrança da rede.
254. [ ] Implementar API de listagem de dispositivos.
255. [ ] Implementar tela de saúde dos dispositivos.
256. [ ] Implementar ação de revogação.
257. [ ] Implementar envio autorizado de comandos.
258. [ ] Permitir comandos ao suporte conforme a spec.
259. [ ] Implementar API de consulta de lotes.
260. [ ] Implementar monitor de envios.
261. [ ] Implementar detalhe de erro do lote.
262. [ ] Implementar ação autorizada de reprocessamento.
263. [ ] Implementar consulta de versões de conectores.
264. [ ] Implementar ativação de conector assinado.
265. [ ] Implementar API do painel global.
266. [ ] Conectar painel global somente a `platform`.
267. [ ] Implementar consulta de auditoria.
268. [ ] Implementar tela de auditoria.
269. [ ] Exigir confirmação digitada nas ações destrutivas.
270. [ ] Testar QG completo com administrador e suporte.
271. [ ] Demonstrar operação sem acesso manual ao banco.
272. [ ] Registrar aceite formal do M6.

## Cobrança

273. [ ] Implementar interface `billing.Gateway`.
274. [ ] Implementar adaptador de teste sem cobrança real.
275. [ ] Definir integração operacional adotada.
276. [ ] Implementar validação de assinatura do webhook.
277. [ ] Persistir eventos com idempotência.
278. [ ] Atualizar assinatura a partir dos eventos.
279. [ ] Suspender inadimplência após dez dias.
280. [ ] Calcular carência de ingestão de trinta dias.
281. [ ] Reativar assinatura após pagamento confirmado.
282. [ ] Exibir eventos de cobrança no QG.
283. [ ] Testar eventos de cobrança duplicados.

## M7 — Releases e OTA

284. [ ] Gerar chave de assinatura offline sob custódia aprovada.
285. [ ] Implementar comando de assinatura de release.
286. [ ] Implementar manifesto assinado.
287. [ ] Implementar pipeline de release do agente.
288. [ ] Implementar pipeline de release do conector.
289. [ ] Configurar assinatura Authenticode.
290. [ ] Assinar agente com Authenticode.
291. [ ] Implementar cadastro de release como rascunho.
292. [ ] Implementar publicação e retirada de release.
293. [ ] Implementar tela de releases.
294. [ ] Implementar definição de versão-alvo.
295. [ ] Implementar distribuição em ondas.
296. [ ] Implementar consulta de versão-alvo pelo updater.
297. [ ] Validar arquitetura, checksum e assinatura.
298. [ ] Implementar troca segura do executável do serviço.
299. [ ] Confirmar nova versão por heartbeat e acesso ao ERP.
300. [ ] Implementar rollback automático.
301. [ ] Registrar falha e impedir repetição da versão defeituosa.
302. [ ] Manter somente versão atual e anterior.
303. [ ] Implementar vigilância do serviço parado.
304. [ ] Implementar atualização do próprio updater.
305. [ ] Garantir migrações SQLite compatíveis com rollback.
306. [ ] Testar rejeição de binário adulterado.
307. [ ] Testar OTA com rollback forçado no Windows.
308. [ ] Registrar aceite formal do M7.

## Produção VPS — itens de infraestrutura replanejados

309. [ ] Aprovar plano e recursos da VPS HostGator.
310. [x] Aprovar modelo de custódia de produção na VPS — ADR0022; adapter pendente.
311. [x] Registrar decisão VPS-first e avaliação futura AWS/GCP — ADR0018.
312. [ ] Criar Compose exclusivo de produção.
313. [ ] Criar redes privadas dos serviços.
314. [ ] Criar banco PostgreSQL de controle.
315. [ ] Configurar retenção dos backups de produção.
316. [ ] Criar roles restritos dos processos de serviço.
317. [ ] Criar namespace de objetos raw.
318. [ ] Configurar versionamento dos objetos.
319. [ ] Configurar ciclo de vida dos objetos.
320. [ ] Validar URLs assinadas de upload sem credenciais expostas.
321. [ ] Provisionar a custódia de produção aprovada.
322. [ ] Validar versões fixadas dos segredos.
323. [ ] Configurar registro de imagens imutáveis.
324. [ ] Subir API somente na rede privada.
325. [ ] Criar execução privilegiada isolada do migrador.
326. [ ] Configurar provedor transacional de produção.
327. [ ] Publicar front-ends compilados na VPS.
328. [ ] Configurar domínio de ingestão autorizado.
329. [ ] Validar origens públicas exatas.
330. [ ] Configurar autenticação restrita do deploy VPS.
331. [ ] Implementar pipeline de deploy do backend VPS.
332. [ ] Implementar pipeline de deploy dos front-ends VPS.
333. [ ] Configurar promoção manual de produção e releases.
334. [ ] Testar persistência e renovação HTTPS.
335. [ ] Demonstrar restauração de backup fora da produção.
336. [ ] Validar rollback sem destruir dados ou volumes.

## Observabilidade, segurança e LGPD

337. [ ] Instrumentar traces com OpenTelemetry.
338. [ ] Definir nomes e labels das métricas obrigatórias.
339. [ ] Propagar IDs de tenant, loja e dispositivo nos contextos.
340. [ ] Criar alerta de lote falho ou em quarentena.
341. [ ] Criar alerta de fila envelhecida.
342. [ ] Criar alerta de taxa de erros HTTP.
343. [ ] Criar alerta de loja sem atualização.
344. [ ] Criar alerta de falhas de OTA.
345. [ ] Testar isolamento de identidade entre redes.
346. [ ] Testar isolamento físico de schemas e roles.
347. [ ] Testar escopo aleatório por propriedade.
348. [ ] Testar isolamento de prefixos e URLs assinadas de objetos.
349. [ ] Testar que QG não consulta fatos de tenant.
350. [ ] Auditar logs contra exposição de segredos e dados pessoais.
351. [ ] Criar registro de tratamento em `docs/lgpd.md`.
352. [ ] Implementar exclusão de dados pessoais após cancelamento.
353. [ ] Implementar exclusão do schema após o prazo previsto.
354. [ ] Documentar exceções autorizadas de retenção.
355. [ ] Documentar recuperação de custódia sem resetar o administrador.

## M8 — Piloto e encerramento

356. [ ] Confirmar topologia das três lojas.
357. [ ] Confirmar versões Windows e Linx Big suportadas.
358. [ ] Medir atraso entre PDV e banco da loja.
359. [ ] Criar simulador de trezentos dispositivos.
360. [ ] Executar carga durante uma hora.
361. [ ] Demonstrar processamento p95 abaixo de sessenta segundos.
362. [ ] Demonstrar indicadores p95 abaixo de quinhentos milissegundos.
363. [ ] Instalar agente na primeira loja.
364. [ ] Validar operação da primeira loja.
365. [ ] Instalar agente na segunda loja.
366. [ ] Validar operação da segunda loja.
367. [ ] Instalar agente na terceira loja.
368. [ ] Validar operação da terceira loja.
369. [ ] Demonstrar venda na tela Hoje em até cinco minutos.
370. [ ] Reconciliar as três lojas por sete dias consecutivos.
371. [ ] Testar quatro horas sem internet, sem perda.
372. [ ] Testar recuperação da trilha fria após desligamento noturno.
373. [ ] Demonstrar rollback de release defeituosa em até dez minutos.
374. [ ] Demonstrar parada de envio após revogação em até quinze minutos.
375. [ ] Demonstrar mudança de intervalo após troca de plano em até dois minutos.
376. [ ] Validar saúde e estado dos lotes apresentados no QG.
377. [ ] Executar testes de isolamento em produção controlada.
378. [ ] Finalizar runbook de instalação.
379. [ ] Obter aceite dos critérios do piloto.
380. [ ] Registrar aceite formal do M8.
381. [ ] Declarar a spec da fase 1 concluída — sem exigir migração futura de cloud.

## Novas unidades — dimensionamento e risco

382. [ ] Definir se 200 usuários significa cadastrados ou simultâneos.
383. [ ] Definir quantidade de lojas da primeira produção.
384. [ ] Estimar itens de venda por dia no perfil inicial.
385. [ ] Estimar espaço para a retenção especificada.
386. [ ] Medir CPU e I/O disponíveis na VPS.
387. [ ] Comparar planos HostGator com o perfil medido.
388. [ ] Autorizar eventual custo de upgrade antes da contratação.
389. [ ] Definir perda máxima aceitável de dados — RPO.
390. [ ] Definir tempo máximo aceitável de recuperação — RTO.
391. [ ] Registrar aceite do risco de VPS única.

## Novas unidades — custódia e acesso de produção

392. [x] Selecionar modelo nativo VPS de custódia — ADR0022; implementação pendente.
393. [ ] Definir versionamento da chave de autenticação.
394. [ ] Implementar adapter de chave de produção VPS.
395. [ ] Implementar adapter de credenciais dos tenants VPS.
396. [ ] Testar recusa de inicialização sem segredo obrigatório.
397. [ ] Testar recusa de versão incorreta do segredo.
398. [ ] Testar permissões de custódia por processo.
399. [ ] Testar recuperação da custódia por backup autorizado.
400. [ ] Aprovar procedimento de acesso administrativo de produção.
401. [ ] Implementar procedimento sem resetar o administrador local.
402. [ ] Validar RP ID e passkeys públicos com identidade descartável.

## Novas unidades — e-mail independente de cloud

403. [ ] Selecionar provedor de e-mail transacional.
404. [ ] Definir domínio e endereço remetente.
405. [ ] Aprovar custos e limites de envio.
406. [ ] Definir contrato de transporte independente de provedor.
407. [ ] Implementar e testar adapter do provedor escolhido.
408. [ ] Configurar ou validar SPF autorizado.
409. [ ] Configurar ou validar DKIM autorizado.
410. [ ] Validar DMARC preservando a política existente.

## Novas unidades — armazenamento independente de cloud

411. [ ] Selecionar fornecedor/local de armazenamento de objetos.
412. [ ] Definir contrato de armazenamento independente de provedor.
413. [ ] Implementar adapter do armazenamento escolhido.
414. [ ] Adaptar readiness para o armazenamento real.
415. [ ] Testar URL assinada restrita ao objeto e método.
416. [ ] Testar recusa de escrita fora do prefixo do tenant.
417. [ ] Testar recusa de URL expirada.
418. [ ] Testar proibição de sobrescrever bruto confirmado.
419. [ ] Demonstrar recuperação de objeto removido indevidamente.

## Novas unidades — implantação e operação VPS

420. [ ] Fixar imagens base do backend por digest.
421. [ ] Separar configuração de produção das configurações locais.
422. [ ] Definir limite global de conexões PostgreSQL.
423. [ ] Definir orçamento de memória por processo.
424. [ ] Aplicar limite global aos pools por tenant.
425. [ ] Distribuir reconciliações para evitar pico conjunto.
426. [ ] Configurar rotação de logs em produção.
427. [ ] Criar alerta de pouco espaço em disco.
428. [ ] Criar alerta de pressão de memória.
429. [ ] Criar alerta de expiração de certificado.
430. [ ] Criar alerta de falha de backup.
431. [ ] Ensaiar deploy com dados descartáveis em ambiente isolado.
432. [ ] Testar indisponibilidade explícita de e-mail não configurado.
433. [ ] Validar recuperação pública mantendo a mesma passkey.
434. [ ] Validar convite público de ponta a ponta.
435. [ ] Separar suíte de manutenção da suíte de backend ativo.
436. [ ] Validar carga do perfil de usuários aprovado.
437. [ ] Validar perfil de 100 lojas somente se entrar no escopo aprovado.
438. [ ] Executar backup durante reconciliação e consultas.
439. [ ] Documentar capacidade realmente comprovada.

## Crescimento futuro — não bloqueia aceite da fase 1

440. [ ] Reavaliar custos/capacidade no marco de 200 usuários ou antes por métricas.
441. [ ] Comparar arquitetura e custos AWS.
442. [ ] Comparar arquitetura e custos GCP.
443. [ ] Decidir entre ampliar VPS ou migrar para cloud.
444. [ ] Planejar migração de custódia sem perder versões ou fatores.
445. [ ] Ensaiar migração de bancos em ambiente isolado.
446. [ ] Ensaiar migração dos objetos e checksums.
447. [ ] Ensaiar virada e rollback de DNS.
448. [ ] Aprovar custo e janela da eventual migração.
449. [ ] Executar somente a migração explicitamente autorizada.
450. [ ] Revalidar isolamento e acesso após a migração.

## Novas unidades — release e abertura da produção

451. [ ] Salvar as alterações atuais em commit de release identificável.
452. [ ] Executar CI remoto da revisão de release.
453. [ ] Construir e escanear imagens de produção fora da VPS.
454. [ ] Criar banco PostgreSQL de analytics.
455. [ ] Aplicar migrações de controle em produção.
456. [ ] Aplicar migrações de plataforma em produção.
457. [ ] Aplicar migrações River em produção.
458. [ ] Subir provisioner com custódia e credenciais exclusivas.
459. [ ] Subir worker somente para rotinas já implementadas/aceitas.
460. [ ] Validar liveness da API privada.
461. [ ] Validar readiness contra dependências reais.
462. [ ] Validar atributos dos cookies públicos.
463. [ ] Validar CORS com credenciais e origens exatas.
464. [ ] Configurar apenas proxies realmente confiáveis.
465. [ ] Criar backup verificado antes das migrações.
466. [ ] Abrir proxy da API para validação pública autorizada.
467. [ ] Testar login e operações públicas sem interceptação.
468. [ ] Ensaiar retorno à manutenção preservando dados/certificados.

## Desdobramentos — comportamentos separados de unidades anteriores

469. [ ] Implementar mapeador de vendedores — desdobramento de 111.
470. [ ] Implementar mapeador de estoque — desdobramento de 111.
471. [ ] Recalcular agregado por fabricante — desdobramento de 192.
472. [ ] Recalcular agregado por genérico — desdobramento de 192.
473. [ ] Configurar ACLs dos serviços Windows — desdobramento de 158.
474. [ ] Configurar recuperação dos serviços Windows — desdobramento de 159.
475. [ ] Assinar updater com Authenticode — desdobramento de 290.
476. [ ] Assinar MSI com Authenticode — desdobramento de 290.
477. [ ] Validar builds Windows 386 — desdobramento de 169.
478. [ ] Criar namespace de objetos quarantine — desdobramento de 317.
479. [ ] Criar namespace de objetos diagnostics — desdobramento de 317.
480. [ ] Criar namespace de objetos releases — desdobramento de 317.
481. [ ] Publicar contadores de lotes por estado — desdobramento de 338.
482. [ ] Publicar latência de processamento por stream — desdobramento de 338.
483. [ ] Publicar atraso da última carga por loja — desdobramento de 338.
484. [ ] Publicar profundidade e idade da fila — desdobramento de 338.
485. [ ] Publicar latência e erros HTTP por rota — desdobramento de 338.
486. [ ] Publicar saúde e versões dos dispositivos — desdobramento de 338.
487. [ ] Finalizar runbook de suporte — desdobramento de 378.
488. [ ] Finalizar runbook de incidentes — desdobramento de 378.
489. [ ] Testar eventos de cobrança inválidos — desdobramento de 283.
490. [ ] Testar eventos de cobrança fora de ordem — desdobramento de 283.

## Novas unidades — backup e barreiras de produção

491. [ ] Agendar backups automáticos do PostgreSQL.
492. [ ] Criptografar backups antes da transferência.
493. [ ] Armazenar backups fora da VPS.
494. [ ] Agendar ensaios periódicos de restauração.
495. [ ] Comprovar RPO em ensaio de recuperação.
496. [ ] Comprovar RTO em ensaio de recuperação.
497. [ ] Testar ausência de porta PostgreSQL pública.
498. [ ] Restringir privilégios dos containers de produção.
499. [ ] Validar contexto de build sem segredos, dumps ou ERP.
500. [ ] Testar barreira contra serviços/configurações de desenvolvimento em produção.
