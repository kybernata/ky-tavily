#!/usr/bin/env python3
"""Opt-in live Tavily acceptance through an unmodified Ky executable.

Uses a deterministic local Chat Completions peer, not a language model. Only
the real installed ky-tavily MCP process contacts Tavily. All targets/history
are disposable under --root; never point it at an operator's existing HOME.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import signal
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ky", required=True, type=Path)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--root", required=True, type=Path)
    parser.add_argument("--live-keyless", action="store_true", required=True,
                        help="explicitly authorize public keyless Tavily lookup")
    args = parser.parse_args()
    root = args.root.resolve()
    root.mkdir(parents=True, exist_ok=False)
    env = os.environ.copy()
    for key in ("KY_BASE_URL", "KY_MODEL", "KY_API_KEY", "KY_PROVIDER", "TAVILY_API_KEY"):
        env.pop(key, None)
    env.update(HOME=str(root / "home"), XDG_CONFIG_HOME=str(root / "config"),
               XDG_DATA_HOME=str(root / "data"), XDG_STATE_HOME=str(root / "state"),
               XDG_RUNTIME_DIR=str(root / "runtime"), TERM="dumb", NO_COLOR="1")
    (root / "runtime").mkdir(mode=0o700)
    (root / "home" / ".pi").mkdir(parents=True)
    binary, ky = str(args.binary.resolve()), str(args.ky.resolve())

    def run(command, **kwargs):
        r = subprocess.run(command, env=env, text=True, capture_output=True, timeout=45, **kwargs)
        if r.returncode:
            raise RuntimeError(f"{command[1:]} failed: {r.stderr}")
        return r

    for name in ("ky", "pi"):
        assert "installed" in run([binary, "install", name, "--access-mode", "keyless"]).stdout
        assert "current" in run([binary, "install", name, "--access-mode", "keyless"]).stdout
    main_config = root / "config" / "ky" / "config.yaml"
    disables = "mcp:\n  servers:\n    tavily:\n      enabled: false\nskills:\n  sources:\n    ky-tavily:\n      enabled: false\n"
    main_config.write_text(disables)
    run([binary, "install", "ky", "--access-mode", "keyless"])
    assert main_config.read_text() == disables, "reinstall overwrote operator disables"
    disabled_view = run([ky, "--explain-config"]).stdout
    assert disabled_view.count("enabled: false") == 2, "Ky did not apply main-file disables"
    (root / "disabled-effective-config.yaml").write_text(disabled_view)
    main_config.unlink()  # Test-owned overrides only; enable the live acceptance arrangement.
    explained = run([ky, "--explain-config"]).stdout
    (root / "effective-config.yaml").write_text(explained)
    assert "ky-tavily" in explained and "stdio" in explained
    state = {"requests": 0, "answer": "", "result": None, "error": None}
    settled = threading.Event()

    class Provider(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_POST(self):
            try:
                payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                state["requests"] += 1
                messages = payload["messages"]
                if state["requests"] == 1:
                    encoded = json.dumps(messages)
                    assert "untrusted evidence" in encoded, "installed skill body not expanded"
                    assert "researching-with-tavily" in encoded
                    names = [t["function"]["name"] for t in payload["tools"]]
                    search = next(n for n in names if n.startswith("mcp_tavily_search_"))
                    delta = {"tool_calls": [{"index": 0, "id": "tavily-live-284", "type": "function",
                              "function": {"name": search, "arguments": json.dumps({
                                  "query": "Go programming language official release history Go 1.26",
                                  "max_results": 3})}}]}
                    finish = "tool_calls"
                else:
                    assert state["requests"] == 2, "unexpected replay/provider call"
                    msg = messages[-1]
                    assert msg["role"] == "tool" and msg["tool_call_id"] == "tavily-live-284"
                    outer = json.loads(msg["content"])
                    assert not outer.get("isError", False), outer
                    result = outer.get("structuredContent")
                    if result is None:
                        result = json.loads(outer["content"][0]["text"])
                    assert result["access_mode"] == "keyless" and result["request_id"]
                    assert result["sources"], "live search returned no source evidence"
                    state["result"] = result
                    source = result["sources"][0]
                    state["answer"] = ("Search-excerpt evidence (not independent page verification): "
                                       + source["content"][:400] + " [" + source["title"] + "](" + source["url"] + ").")
                    delta, finish = {"content": state["answer"]}, "stop"
                event = json.dumps({"choices": [{"delta": delta, "finish_reason": finish}]})
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                self.wfile.write(("data: " + event + "\n\ndata: [DONE]\n\n").encode())
                self.wfile.flush()
                if state["requests"] == 2:
                    settled.set()
            except Exception as exc:
                state["error"] = repr(exc)
                self.send_error(500)
                settled.set()

    provider = ThreadingHTTPServer(("127.0.0.1", 0), Provider)
    thread = threading.Thread(target=provider.serve_forever, daemon=True)
    thread.start()
    flags = ["--store", str(root / "history"), "--base-url", f"http://127.0.0.1:{provider.server_port}/v1",
             "--model", "deterministic-acceptance-peer", "--key-env=", "--plain"]
    p = subprocess.Popen([ky, *flags], env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    reopened = None
    try:
        p.stdin.write(b"/skill:researching-with-tavily Find source evidence about Go 1.26 release history.\x04")
        p.stdin.flush()
        assert settled.wait(40), "Ky/provider/MCP acceptance timed out"
        assert state["error"] is None, state["error"]
        # Wait for Ky's retained completion rather than interrupting an active run.
        import time
        for _ in range(100):
            listing = json.loads(run([ky, "--store", str(root / "history"), "--list"]).stdout)
            if listing:
                session = listing[0].get("id", listing[0].get("conversation_id"))
                history = run([ky, "--store", str(root / "history"), "--history", session]).stdout
                records = json.loads(history)
                answers = [r["data"].get("content") for r in records
                           if r["kind"] == "message" and r["data"].get("role") == "assistant"]
                if state["answer"] in answers and records[-1]["kind"] == "run" and records[-1]["data"]["state"] == "settled":
                    break
            time.sleep(0.05)
        else:
            raise AssertionError("answer was not retained")
        p.send_signal(signal.SIGINT)
        stdout, stderr = p.communicate(timeout=10)
        (root / "transcript.txt").write_bytes(stdout)
        (root / "diagnostics.txt").write_bytes(stderr)
        assert p.returncode == 0, stderr
        history = run([ky, "--store", str(root / "history"), "--history", session]).stdout
        (root / "history.json").write_text(history)
        assert "skill_expansion" in history and "tavily-live-284" in history
        before = hashlib.sha256(history.encode()).hexdigest()
        reopened = subprocess.Popen([ky, *flags, "--resume", session], env=env,
                                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        time.sleep(0.5)
        reopened.send_signal(signal.SIGINT)
        ro, re = reopened.communicate(timeout=10)
        assert reopened.returncode == 0, re
        assert state["result"]["sources"][0]["url"] in ro.decode(), "reopen did not render retained source citations"
        assert state["requests"] == 2, "reopen inferred or replayed"
        after_history = run([ky, "--store", str(root / "history"), "--history", session]).stdout
        assert hashlib.sha256(after_history.encode()).hexdigest() == before, "reopen mutated retained records"
        (root / "reopened.txt").write_bytes(ro)
        (root / "live-result.json").write_text(json.dumps(state["result"], indent=2))
        print(json.dumps({"status": "passed", "session": session, "provider_requests": state["requests"],
                          "tavily_request_id": state["result"]["request_id"], "history_sha256": before,
                          "limitations": "real Tavily + actual Ky MCP/skill/history; deterministic provider, not live-model adherence"}))
    finally:
        if p.poll() is None:
            p.terminate()
            p.communicate(timeout=10)
        if reopened is not None and reopened.poll() is None:
            reopened.terminate()
            reopened.communicate(timeout=10)
        provider.shutdown()
        provider.server_close()
        thread.join()


if __name__ == "__main__":
    main()
