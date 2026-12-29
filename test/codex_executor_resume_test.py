"""Run with python3 test/codex_executor_resume_test.py. Requires Codex and Bun."""

import json
import os
import shutil
import signal
import subprocess
import tempfile
import threading
import time
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SOURCE = Path(__file__).resolve().parents[1] / "files/home"


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        message = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path == "/v1/responses":
            self.server.models += 1
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.end_headers()
            for event in ["response.created", "response.completed"]:
                data = {"type": event, "response": {"id": "resp_test", "output": [], "status": "completed"}}
                self.wfile.write(f"event: {event}\ndata: {json.dumps(data)}\n\n".encode())
            return

        method = message["method"]
        self.server.calls.append(method)
        if self.server.deny == "stall":
            time.sleep(7)
            return
        if self.headers.get("Authorization") != self.server.expected_auth or method == self.server.deny:
            self.send_error(401)
            return
        if method == "notifications/initialized":
            self.send_response(202)
            self.end_headers()
            return
        if method == "initialize":
            result = {
                "protocolVersion": message["params"]["protocolVersion"],
                "capabilities": {"tools": {}},
                "serverInfo": {"name": "fixture", "version": "1"},
            }
        else:
            result = {"tools": [{"name": "skills", "inputSchema": {"type": "object"}}]}
        body = json.dumps({"jsonrpc": "2.0", "id": message["id"], "result": result}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def environment(home, token="fixture"):
    return dict(HOME=str(home), CODEX_HOME=str(home / ".codex"), PATH=os.environ["PATH"],
                OPENAI_API_KEY="fixture", TEST_EXECUTOR_TOKEN=token)


@contextmanager
def daemon(home):
    socket = home / ".codex/app-server-control/app-server-control.sock"
    socket.parent.mkdir()
    with subprocess.Popen(["codex", "app-server", "--listen", f"unix://{socket}"], cwd=home,
                          env=environment(home, "daemon"), stderr=subprocess.DEVNULL) as proc:
        try:
            for _ in range(100):
                if socket.is_socket():
                    break
                time.sleep(0.05)
            assert socket.is_socket(), "no Codex control socket"
            yield
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()


@contextmanager
def app_server(home):
    with subprocess.Popen(["codex", "app-server"], cwd=home, env=environment(home), text=True,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL) as proc:
        def rpc(method, **params):
            request = {"method": method, "params": params}
            if method != "initialized":
                request["id"] = 1
            print(json.dumps(request), file=proc.stdin, flush=True)
            if "id" not in request:
                return
            for line in proc.stdout:
                reply = json.loads(line)
                if reply.get("id") == 1:
                    return reply["result"]
            raise RuntimeError("Codex exited before replying")

        def turn(thread, prompt):
            rpc("turn/start", threadId=thread, input=[{"type": "text", "text": prompt, "text_elements": []}])
            for line in proc.stdout:
                event = json.loads(line)
                if event.get("method") == "turn/completed":
                    return
            raise RuntimeError("Codex exited during turn")

        try:
            rpc("initialize", capabilities={"experimentalApi": True}, clientInfo={"name": "resume_test", "version": "1"})
            rpc("initialized")
            yield rpc, turn
        finally:
            proc.stdin.close()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()


def install(home, url):
    cfg = home / ".codex"
    cfg.mkdir()
    config = (SOURCE / ".codex/executor.toml").read_text().replace("http://localhost:4400", url)
    (cfg / "config.toml").write_text(f"""
model="fixture"
model_provider="mock"
cli_auth_credentials_store="file"
mcp_oauth_credentials_store="file"
check_for_update_on_startup=false
{config}
bearer_token_env_var="TEST_EXECUTOR_TOKEN"

[model_providers.mock]
name="fixture"
base_url="{url}/v1"
wire_api="responses"
request_max_retries=0
stream_max_retries=0
""")
    hooks = json.loads((SOURCE / ".codex/hooks.json").read_text())["hooks"]
    (cfg / "hooks.json").write_text(json.dumps({"hooks": {"UserPromptSubmit": hooks["UserPromptSubmit"]}}))
    hook = Path(".agents/skills/executor/scripts/check-codex.mjs")
    (home / hook).parent.mkdir(parents=True)
    (home / hook).write_text((SOURCE / hook).read_text().replace("http://localhost:4400", url))
    bun = home / ".local/share/mise/installs/bun/1/bin/bun"
    bun.parent.mkdir(parents=True)
    bun.symlink_to(shutil.which("bun"))
    # Trust only the fixture hook in this disposable CODEX_HOME.
    with app_server(home) as (rpc, _):
        entry, = rpc("hooks/list", cwds=[str(home)])["data"][0]["hooks"]
    with (cfg / "config.toml").open("a") as file:
        print(f'\n[hooks.state."{entry["key"]}"]\ntrusted_hash="{entry["currentHash"]}"', file=file)


def test_loaded_resume():
    # Keep the socket path below the Unix domain socket length limit.
    with tempfile.TemporaryDirectory(dir="/tmp") as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Fixture) as server:
        home = Path(tmp).resolve()
        server.calls, server.models, server.deny = [], 0, None
        server.expected_auth = "Bearer fixture"
        threading.Thread(target=server.serve_forever, daemon=True).start()
        install(home, f"http://127.0.0.1:{server.server_port}")
        with app_server(home) as (rpc, turn):
            thread = rpc("thread/start", cwd=str(home), ephemeral=False)["thread"]["id"]
            turn(thread, "first prompt")
            assert server.models == 1, server.calls

            def rejected_resume(method):
                before = server.models
                server.calls.clear()
                server.deny = method
                rpc("thread/resume", threadId=thread, excludeTurns=True, cwd=str(home),
                    model="fixture", config={"features.mcp_tool_list_changed": True})
                turn(thread, "blocked prompt")
                assert server.models == before, f"model received a denied prompt after {server.calls}"
                assert ("initialize" if method == "stall" else method) in server.calls, server.calls

            rejected_resume("initialize")
            with daemon(home):
                # Only the daemon can supply this token. Falling back to
                # another stdio process would fail the healthy turn.
                server.expected_auth = "Bearer daemon"
                server.deny = None
                turn(thread, "recovered prompt")
                assert server.models == 2, server.calls
                rejected_resume("tools/list")
                rejected_resume("stall")
                server.deny = None
                turn(thread, "recovered again")
                assert server.models == 3, server.calls
                # A hook that cannot start must also fail closed.
                (home / ".local/share/mise/installs/bun/1/bin/bun").unlink()
                turn(thread, "missing runtime")
                assert server.models == 3, "missing Bun allowed a prompt"
        server.shutdown()


if __name__ == "__main__":
    signal.alarm(60)
    test_loaded_resume()
