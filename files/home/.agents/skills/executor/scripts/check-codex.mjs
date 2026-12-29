// Loaded threads skip MCP startup. Ask Codex for a new connection without
// a threadId so a cached tool list cannot authorize the next prompt.
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";

const home = process.env.CODEX_HOME || process.env.HOME + "/.codex";
const socketPath = home + "/app-server-control/app-server-control.sock";
const recovery = "Check that Executor is running, run `codex mcp login executor` if needed, then retry.";
let send;

function block(reason) {
  console.log(JSON.stringify({ decision: "block", reason: reason + " " + recovery }));
  process.exit(0);
}

// Leave time to report the failure before the five-second hook deadline.
setTimeout(() => block("Executor verification timed out."), 4000);

function initialize() {
  send({
    id: 1,
    method: "initialize",
    params: {
      capabilities: { experimentalApi: true },
      clientInfo: { name: "executor_auth_check", version: "1" },
    },
  });
}

function receive(line) {
  let reply;
  try {
    reply = JSON.parse(line);
  } catch {
    block("Codex returned an invalid response.");
  }
  const { id, result, error } = reply ?? {};
  if (error) block("Codex could not check Executor.");
  if (id === 1) {
    send({ method: "initialized", params: {} });
    send({
      id: 2,
      method: "mcpServerStatus/list",
      params: { serverName: "executor", detail: "toolsAndAuthOnly" },
    });
  }
  if (id === 2) {
    const server = result?.data?.[0];
    if (
      server?.name !== "executor" ||
      server.httpUrl !== "http://localhost:4400/mcp" ||
      !["oAuth", "bearerToken"].includes(server.authStatus) ||
      server.toolsError || !server.serverInfo ||
      server.tools?.skills?.inputSchema?.type !== "object"
    ) {
      block("Codex could not access Executor's tools.");
    }
    process.exit(0);
  }
}

// Standalone Codex sessions may have no daemon. A stdio server exits on
// EOF and handles its own credentials. Neither path starts a model turn.
function standalone() {
  const child = spawn("codex", ["app-server", "--listen", "stdio://"], {
    stdio: ["pipe", "pipe", "ignore"],
  });
  child.on("error", () => block("Could not start Codex."));
  child.on("exit", () => block("Codex exited during the Executor check."));
  createInterface({ input: child.stdout }).on("line", receive);
  send = message => child.stdin.write(JSON.stringify(message) + "\n");
  initialize();
}

const socket = new WebSocket("ws+unix://" + socketPath + ":/rpc");
socket.onopen = () => {
  socket.onerror = () => block("Lost the connection to Codex.");
  socket.onclose = socket.onerror;
  send = message => socket.send(JSON.stringify(message));
  initialize();
};
socket.onmessage = event => receive(event.data);
socket.onerror = standalone;
