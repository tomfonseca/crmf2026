import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AuthFailure, useScope } from "@crmf/auth";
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
            <ul className="network-user-list">
              {page.items.map((u) => (
                <li key={u.id} className="panel network-user-card">
                  <div>
                    <h3>{u.name}</h3>
                    <p>{u.email}</p>
                    <p>
                      Situação: <strong>{statuses[u.status]}</strong>
                    </p>
                  </div>
                  <div>
                    <h4>Permissões cadastradas</h4>
                    {u.grants.length === 0 ? (
                      <p>Sem permissões cadastradas.</p>
                    ) : (
                      <ul>
                        {u.grants.map((g, i) => (
                          <li key={i}>
                            {roles[g.role]}
                            {g.store_id ? (
                              <>
                                <br />
                                <span className="muted small">
                                  ID da loja: <code>{g.store_id}</code>
                                </span>
                              </>
                            ) : (
                              " — todas as lojas da rede"
                            )}
                            {g.seller_code !== undefined && (
                              <>
                                <br />
                                <span className="muted small">
                                  Referência de vendedor cadastrada:{" "}
                                  {g.seller_code}
                                </span>
                              </>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>
                </li>
              ))}
            </ul>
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
