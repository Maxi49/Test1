#!/usr/bin/env python3
"""Antigravity PreToolUse guard enforcing Blind TDD and .env protection."""

import json
import os
import re
import sys

COORDINATOR_ID = "8aad1307-b368-48e1-8f3e-f65d4ac3bfcd"
SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
MODE_FILE = os.path.join(SCRIPT_DIR, "tdd-mode")

ORCHESTRATION_TOOLS = {
    "invoke_subagent",
    "send_message",
    "manage_subagents",
    "update_focus",
    "update_steps",
    "call_mcp_tool",
    "search_web",
}

WRITE_TOOLS = {
    "write_file",
    "write_to_file",
    "edit_file",
    "replace_file_content",
    "multi_replace_file_content",
}

ENV_PATTERN = re.compile(r"(^|[/\s\"'=])\.env($|[\s\"'])")
TEST_FILE_PATTERN = re.compile(r"_test\.go\b")
GUARD_FILE_PATTERN = re.compile(r"\.agents/(hooks\.json|tdd-guard\.py|tdd-mode)")
GO_TEST_CMD_PATTERN = re.compile(r"\bgo\s+test\b")


def respond(decision: str, reason: str = "") -> None:
    payload = {"decision": decision}
    if reason:
        payload["reason"] = reason
    sys.stdout.write(json.dumps(payload))
    sys.exit(0)


def read_mode() -> str:
    try:
        with open(MODE_FILE, "r", encoding="utf-8") as f:
            return f.read().strip().lower()
    except OSError:
        return "off"


def collect_strings(obj) -> list[str]:
    out: list[str] = []
    if isinstance(obj, str):
        out.append(obj)
    elif isinstance(obj, dict):
        for v in obj.values():
            out.extend(collect_strings(v))
    elif isinstance(obj, list):
        for item in obj:
            out.extend(collect_strings(item))
    return out


def extract_target_path(args: dict) -> str:
    for key in ("Path", "path", "TargetFile", "target_file", "AbsolutePath", "file_path"):
        val = args.get(key)
        if isinstance(val, str):
            return val
    return ""


def main() -> None:
    try:
        data = json.load(sys.stdin)
    except Exception:
        respond("allow")

    conv_id = str(data.get("conversationId", ""))
    if conv_id == COORDINATOR_ID:
        respond("allow")

    tool_call = data.get("toolCall") or {}
    tool_name = str(tool_call.get("name", "")).lower()
    if tool_name in ORCHESTRATION_TOOLS:
        respond("allow")

    args = tool_call.get("args") or {}
    all_text = "\n".join(collect_strings(args))
    target_path = extract_target_path(args)

    # Always prevent subagents from modifying guard files.
    if GUARD_FILE_PATTERN.search(all_text):
        if tool_name in WRITE_TOOLS or tool_name == "run_command":
            respond("deny", "Access denied: subagents cannot modify or tamper with .agents TDD guard configuration.")

    # Always protect real .env files (while allowing .env.example).
    if ENV_PATTERN.search(all_text):
        respond("deny", "Security guard: subagents cannot access .env files directly.")

    mode = read_mode()

    if mode == "blind_impl":
        # Block any direct access to *_test.go files or running `go test`.
        if TEST_FILE_PATTERN.search(all_text):
            respond("deny", "Blind TDD guard: implementation agent is not permitted to read, search, or modify *_test.go files.")
        if tool_name == "run_command":
            cmd = str(args.get("CommandLine") or args.get("command") or "")
            if GO_TEST_CMD_PATTERN.search(cmd) or "_test" in cmd:
                respond("deny", "Blind TDD guard: implementation agent cannot run `go test` or inspect test files.")
            if re.search(r"\b(grep|rg|ag|ack|find|cat|head|tail|sed|awk|less|more)\b", cmd) and "backend" in cmd and "--glob" not in cmd and "--exclude" not in cmd:
                # Allow safe listing/building; deny broad shell greps that could leak *_test.go contents
                if re.search(r"\b(grep|rg|cat|head|tail|sed|awk)\b", cmd):
                    respond("deny", "Blind TDD guard: use targeted non-test paths or exclude *_test.go so test implementations remain hidden.")

    elif mode == "test_author":
        # Allow writing/editing ONLY *_test.go files (and testdata/).
        if tool_name in WRITE_TOOLS and target_path:
            if not (target_path.endswith("_test.go") or "/testdata/" in target_path):
                respond("deny", "TDD test_author guard: Test Agent may only create or modify *_test.go files, not production implementation files.")

    respond("allow")


if __name__ == "__main__":
    main()
