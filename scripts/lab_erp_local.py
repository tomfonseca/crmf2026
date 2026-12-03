"""LABORATÓRIO: deixa a cópia restaurada do ERP acessível ao agente neste PC.

1. Liga o container da cópia restaurada (continua sem rede, só leitura global).
2. Cria/atualiza o usuário crmf_leitura@localhost com a senha que você digitar
   e somente SELECT em gerente.movment (o que o agente exige).
3. Abre 127.0.0.1:13307 repassando para o socket do MariaDB dentro do container.
   Deixe esta janela aberta durante o teste; Ctrl+C encerra o acesso.

Uso:  python scripts\\lab_erp_local.py            (cria crmf_leitura)
      python scripts\\lab_erp_local.py --so-acesso (usa um usuário que já existe)
Depois: Configurar CRMF (menu Iniciar) com porta 13307 e usuário crmf_leitura.
Não é usado nas lojas.
"""
from __future__ import annotations

import getpass
import json
import socket
import subprocess
import sys
import threading
import time

CID = "500e1b701ec69406ed3f62360d7e32f54a1bad7aa6cc832c5db34ae2d680fcb0"
USER = "crmf_leitura"
PORT = 13307


def run(args, **kw):
    return subprocess.run(args, check=True, capture_output=True, timeout=kw.pop("timeout", 30), **kw)


def inspect():
    return json.loads(run(["docker", "inspect", CID]).stdout)[0]


def sql(q: str, secret: str = "") -> str:
    p = subprocess.run(["docker", "exec", "-i", "--user", "0:0", CID, "mysql", "--protocol=socket", "--user=root",
                        "--batch", "--raw", "--skip-column-names"], input=q.encode(), capture_output=True, timeout=30)
    if p.returncode != 0:
        err = p.stderr.decode(errors="replace").strip()
        if secret:
            err = err.replace(secret, "***")
        sys.exit("O MariaDB recusou o comando: " + err)
    return p.stdout.decode().strip()


def quote(s: str) -> str:
    return "'" + s.replace("\\", "\\\\").replace("'", "\\'") + "'"


def start_source() -> None:
    x = inspect()
    if x["HostConfig"]["NetworkMode"] != "none" or x["HostConfig"]["PortBindings"]:
        sys.exit("O container da cópia restaurada não está mais isolado da rede; parei sem mexer.")
    if not x["State"]["Running"]:
        print("Ligando a cópia restaurada do ERP...")
        run(["docker", "start", CID], timeout=60)
    deadline = time.monotonic() + 150
    while time.monotonic() < deadline:
        ok = subprocess.run(["docker", "exec", "--user", "0:0", CID, "mysqladmin", "--protocol=socket",
                             "--user=root", "ping", "--silent"], capture_output=True, timeout=10)
        if ok.returncode == 0:
            break
        time.sleep(2)
    else:
        sys.exit("O MariaDB da cópia restaurada não respondeu.")
    sql("SET GLOBAL read_only=ON;")
    print("MariaDB ligado:", sql("SELECT VERSION();"))


def ensure_reader() -> None:
    while True:
        pw = getpass.getpass(f"Defina a senha do usuário {USER}: ")
        if pw and pw == getpass.getpass("Repita a senha: "):
            break
        print("Senhas vazias ou diferentes; tente de novo.")
    u = f"{quote(USER)}@'localhost'"
    sql(f"FLUSH PRIVILEGES;"
        f"DROP USER IF EXISTS {u};"
        f"CREATE USER {u} IDENTIFIED BY {quote(pw)} WITH MAX_USER_CONNECTIONS 4;"
        f"GRANT SELECT ON gerente.movment TO {u};", secret=pw)
    pw = None
    print(f"Usuário {USER} pronto (somente SELECT em gerente.movment).")


def pump(src, dst_write, close):
    try:
        while True:
            b = src(65536)
            if not b:
                break
            dst_write(b)
    except (OSError, ValueError):
        pass
    finally:
        close()


def handle(conn: socket.socket) -> None:
    p = subprocess.Popen(["docker", "exec", "-i", "--user", "65534:65534", CID, "socat", "STDIO",
                          "UNIX-CONNECT:/run/mysqld/mysqld.sock"],
                         stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                         creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))

    def to_db(b):
        p.stdin.write(b)
        p.stdin.flush()

    def close_db():
        try:
            p.stdin.close()
        except OSError:
            pass

    t = threading.Thread(target=pump, args=(conn.recv, to_db, close_db), daemon=True)
    t.start()
    pump(p.stdout.read1, conn.sendall, lambda: None)
    try:
        conn.shutdown(socket.SHUT_RDWR)
    except OSError:
        pass
    conn.close()
    p.wait(timeout=10)


def relay() -> None:
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, getattr(socket, "SO_EXCLUSIVEADDRUSE", socket.SO_REUSEADDR), 1)
    s.bind(("127.0.0.1", PORT))
    s.listen(8)
    print(f"\nAcesso aberto em 127.0.0.1:{PORT}. Deixe esta janela aberta; Ctrl+C encerra.")
    print(f"Agora abra 'Configurar CRMF' e use porta {PORT} e usuário {USER}.")
    try:
        while True:
            c, _ = s.accept()
            threading.Thread(target=handle, args=(c,), daemon=True).start()
    except KeyboardInterrupt:
        print("Acesso encerrado.")
    finally:
        s.close()


if __name__ == "__main__":
    start_source()
    if "--so-acesso" not in sys.argv:
        ensure_reader()
    else:
        print("Mantendo os usuários existentes; só abrindo o acesso.")
    relay()
