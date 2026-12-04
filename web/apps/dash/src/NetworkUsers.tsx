import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AuthFailure, useScope } from "@crmf/auth";
import { Badge } from "@crmf/ui";
import { type UsersClient, canReadUsers, usersMessage } from "./users-client";

const statuses = {
  invited: "Convidado",
  active: "Ativo",
  disabled: "Desativado",
};
const roles = {
  network_admin: "Administrador da rede",
  store_manager: "Gerente de loja",
  employee: "Colaborador",
};
export function NetworkUsers({
  client,
  onExpired,
}: {
  client?: UsersClient;
  onExpired: () => void;
}) {
  const scope = useScope();
  const [after, setAfter] = useState("");
  const allowed = canReadUsers(scope);
  const query = useQuery({
    queryKey: [
      "network-users",
      scope.user_id,
      scope.tenant_id,
      scope.grants,
      after,
    ],
    queryFn: ({ signal }) => client!.list(scope, after, signal),
    enabled: allowed && !!client,
    retry: false,
    gcTime: 0,
    staleTime: 0,
    refetchOnWindowFocus: false,
  });
  useEffect(() => {
    if (query.error instanceof AuthFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  if (!allowed)
    return (
      <p role="alert">
        Somente administradores da rede podem consultar os usuários.
      </p>
    );
  if (!client)
    return (
      <p role="alert">
        A consulta de usuários não está disponível neste ambiente.
      </p>
    );
  const page = query.isSuccess && !query.isFetching ? query.data : undefined;
  return (
    <section
      className="network-users"
      aria-label="Consulta de usuários da rede"
    >
      <p className="live-data-notice">
        Consulta somente leitura. Convites, alterações de acesso e associação ao
        vendedor do ERP não são realizados por esta tela.
      </p>
      <div className="panel-heading">
        <h2>Lista de usuários</h2>
        <button
          className="button"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          Atualizar usuários
        </button>
      </div>
      {query.isError ? (
        <div className="alert alert--error" role="alert">
          <p>{usersMessage(query.error)}</p>
          <button className="button" onClick={() => void query.refetch()}>
            Tentar novamente
          </button>
        </div>
      ) : !page ? (
        <p role="status">Carregando usuários da rede…</p>
      ) : (
        <>
          <p role="status">
            {page.items.length} usuário(s) nesta página.{" "}
            {page.next_cursor ? "Há mais usuários." : "Fim da lista."}
          </p>
          {page.items.length === 0 ? (
            <p>Nenhum usuário encontrado nesta página.</p>
          ) : (
            <div className="panel users-table-panel">
              <div
                className="table-scroll"
                tabIndex={0}
                role="region"
                aria-label="Usuários da rede, role horizontalmente para mais colunas"
              >
                <table className="users-table">
                  <caption className="sr-only">
                    Usuários e permissões cadastradas
                  </caption>
                  <thead>
                    <tr>
                      {[
                        "Usuário",
                        "Papel",
                        "Lojas",
                        "Vendedor no ERP",
                        "Situação",
                        "Último acesso",
                      ].map((h) => (
                        <th scope="col" key={h}>
                          {h}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {page.items.map((u) => (
                      <tr key={u.id}>
                        <th scope="row">
                          <strong>{u.name}</strong>
                          <span className="muted small user-email">
                            {u.email}
                          </span>
                        </th>
                        <td>
                          {u.grants.length
                            ? u.grants.map((g, i) => (
                                <div key={i}>{roles[g.role]}</div>
                              ))
                            : "Sem permissões cadastradas."}
                        </td>
                        <td>
                          {u.grants.length
                            ? u.grants.map((g, i) => (
                                <div key={i}>
                                  {g.store_id ? (
                                    <>
                                      <span className="muted small">
                                        ID da loja:{" "}
                                      </span>
                                      <code>{g.store_id}</code>
                                    </>
                                  ) : (
                                    "Todas as lojas da rede"
                                  )}
                                </div>
                              ))
                            : "Sem lojas autorizadas"}
                        </td>
                        <td>
                          {u.grants.length
                            ? u.grants.map((g, i) => (
                                <div key={i}>
                                  {g.seller_code ?? "Sem vínculo"}
                                </div>
                              ))
                            : "Sem vínculo"}
                        </td>
                        <td>
                          <Badge
                            tone={
                              u.status === "active"
                                ? "success"
                                : u.status === "invited"
                                  ? "warning"
                                  : "neutral"
                            }
                          >
                            {statuses[u.status]}
                          </Badge>
                        </td>
                        <td className="muted">Indisponível</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <p className="table-footer">
                Último acesso, nomes das lojas e limites do plano não são
                disponibilizados nesta consulta.
              </p>
            </div>
          )}
        </>
      )}
      <nav aria-label="Paginação de usuários" className="filters-row">
        <button
          className="button"
          disabled={!after || query.isFetching}
          onClick={() => setAfter("")}
        >
          Primeira página
        </button>
        <button
          className="button"
          disabled={!page?.next_cursor || query.isFetching}
          onClick={() => {
            if (page?.next_cursor) setAfter(page.next_cursor);
          }}
        >
          Próxima página
        </button>
      </nav>
    </section>
  );
}
