"""DEEIX runner v1：stdin 单个 JSON；stdout 单个 JSON。

镜像必须提供 /usr/local/bin/python3 与本入口，且不得含秘密、VOLUME 或
后台服务。管理员以离线 digest 白名单启用；普通 Python 镜像不满足契约。
argv 在容器 /workspace 内执行，不经过宿主 shell。只传入显式文本快照，
默认无网络；未声明的生成文件在容器回收时销毁，不会合并回项目。
可选 exports 声明要导出的文件或目录，仅返回清单（路径/大小/哈希），
真实内容由控制平面在容器销毁前复制并再次校验。
"""
import hashlib
import json
import os
import selectors
import signal
import subprocess
import sys
import time
from pathlib import PurePosixPath


RUNNER_NAME = "deeix-agent-command"
RUNNER_VERSION = "1.0.0"
PROTOCOL_VERSION = 1
MAX_INPUT = 8 << 20
MAX_OUTPUT = 96 << 10
MAX_EXPORT_PATHS = 16
MAX_EXPORT_FILES = 128
MAX_EXPORT_FILE_BYTES = 8 << 20
MAX_EXPORT_TOTAL_BYTES = 64 << 20


def safe_export_path(name):
    if not isinstance(name, str) or not name or len(name) > 1024:
        return False
    path = PurePosixPath(name)
    if path.is_absolute() or str(path) != name:
        return False
    if any(part in (".", "..") for part in path.parts):
        return False
    return not any(ch in name for ch in ("\\", ":", "\x00"))


def validate_exports(raw):
    if raw is None:
        return []
    if not isinstance(raw, list) or len(raw) > MAX_EXPORT_PATHS:
        raise ValueError("导出路径数量超限")
    seen = set()
    for name in raw:
        if not safe_export_path(name) or name in seen:
            raise ValueError("无效导出路径")
        seen.add(name)
    ordered = sorted(raw)
    for left, right in zip(ordered, ordered[1:]):
        if right.startswith(left + "/"):
            raise ValueError("导出路径重叠")
    return ordered


def collect_exports(root, declarations):
    real_root = os.path.realpath(root)
    collected = []
    total = 0
    for decl in declarations:
        target = os.path.join(real_root, *decl.split("/"))
        if not os.path.lexists(target):
            continue
        real_target = os.path.realpath(target)
        if real_target != real_root and not real_target.startswith(real_root + os.sep):
            raise ValueError("导出路径越界")
        if os.path.islink(target):
            raise ValueError("导出不允许符号链接")
        if os.path.isfile(target):
            candidates = [target]
        elif os.path.isdir(target):
            candidates = []
            for dirpath, dirnames, filenames in os.walk(target, followlinks=False):
                dirnames.sort()
                for name in dirnames:
                    if os.path.islink(os.path.join(dirpath, name)):
                        raise ValueError("导出不允许符号链接目录")
                filenames.sort()
                candidates.extend(os.path.join(dirpath, name) for name in filenames)
        else:
            continue
        for candidate in candidates:
            if os.path.islink(candidate) or not os.path.isfile(candidate):
                raise ValueError("导出只允许普通文件")
            size = os.path.getsize(candidate)
            if size > MAX_EXPORT_FILE_BYTES:
                raise ValueError("导出单文件超过大小上限")
            total += size
            if total > MAX_EXPORT_TOTAL_BYTES:
                raise ValueError("导出总大小超过上限")
            if len(collected) >= MAX_EXPORT_FILES:
                raise ValueError("导出文件数超过上限")
            with open(candidate, "rb") as stream:
                data = stream.read()
            rel = os.path.relpath(candidate, real_root).replace(os.sep, "/")
            collected.append({"path": rel, "size": size,
                              "sha256": hashlib.sha256(data).hexdigest()})
    collected.sort(key=lambda item: item["path"])
    return collected


def run(request):
    if request.get("protocol") != 1:
        raise ValueError("不支持的 runner 协议")
    export_paths = validate_exports(request.get("exports"))
    files = request["files"]
    if len(files) > 256:
        raise ValueError("快照文件数超限")
    seen = set()
    total = 0
    for item in files:
        name = item["path"]
        path = PurePosixPath(name)
        if (not name or path.is_absolute() or str(path) != name
                or any(p in (".", "..") for p in path.parts)
                or "\\" in name or ":" in name or "\x00" in name or name in seen):
            raise ValueError("无效快照路径")
        seen.add(name)
        data = item["content"].encode("utf-8")
        total += len(data)
        if len(data) > 1 << 20 or total > 2 << 20:
            raise ValueError("快照大小超限")
        if hashlib.sha256(data).hexdigest() != item["sha256"]:
            raise ValueError("快照 hash 不匹配")
        parent = os.path.dirname(name)
        if parent:
            os.makedirs(parent, exist_ok=True)
        with open(name, "xb") as stream:
            stream.write(data)
    argv = request["argv"]
    if (not isinstance(argv, list) or not 1 <= len(argv) <= 64
            or not all(isinstance(a, str) and "\x00" not in a for a in argv)
            or not argv[0]):
        raise ValueError("无效 argv")
    timeout = min(max(float(request["timeout_seconds"]), 1), 30)
    stdout, stderr = bytearray(), bytearray()
    timed_out = False
    try:
        child = subprocess.Popen(argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                 stderr=subprocess.PIPE, start_new_session=True,
                                 env={"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": "/workspace",
                                      "TMPDIR": "/workspace", "LANG": "C.UTF-8"})
    except OSError as exc:
        return {"protocol": 1, "exit_code": 127, "stdout": "", "stderr": str(exc),
                "timeout": False, "snapshot_hash": request["snapshot_hash"],
                "persistent_changes": False, "exports": [], "export_error": ""}
    deadline = time.monotonic() + timeout
    selector = selectors.DefaultSelector()
    selector.register(child.stdout, selectors.EVENT_READ, stdout)
    selector.register(child.stderr, selectors.EVENT_READ, stderr)
    limited = False
    try:
        while selector.get_map():
            if time.monotonic() >= deadline:
                timed_out = True
                break
            for key, _ in selector.select(min(0.1, max(0, deadline-time.monotonic()))):
                data = os.read(key.fileobj.fileno(), 8192)
                if not data:
                    selector.unregister(key.fileobj)
                    continue
                remaining = MAX_OUTPUT - len(stdout) - len(stderr)
                key.data.extend(data[:remaining])
                if len(data) > remaining:
                    limited = True
                    break
            if limited:
                break
        if not timed_out and not limited:
            try:
                child.wait(timeout=max(0.001, deadline-time.monotonic()))
            except subprocess.TimeoutExpired:
                timed_out = True
    finally:
        # 即使命令主进程已退出，也清理同进程组后代；外层 Docker stop/rm 是最终边界。
        try:
            os.killpg(child.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        child.wait()
        selector.close()
        child.stdout.close()
        child.stderr.close()
    if limited:
        stderr.extend("\n输出超限，命令已终止".encode())
    exports, export_error = [], ""
    if export_paths:
        try:
            exports = collect_exports(os.getcwd(), export_paths)
        except ValueError as exc:
            # 导出失败不影响已获得的命令结果；控制平面不会为本次执行创建产物。
            export_error = str(exc)
    return {"protocol": 1, "exit_code": child.returncode, "output_limit": limited,
            "stdout": stdout.decode("utf-8", errors="replace"),
            "stderr": stderr.decode("utf-8", errors="replace"),
            "timeout": timed_out, "snapshot_hash": request["snapshot_hash"],
            "persistent_changes": False, "exports": exports, "export_error": export_error}


def main():
    if sys.argv[1:] == ["--healthcheck"]:
        sys.stdout.write(json.dumps({"runner": RUNNER_NAME, "version": RUNNER_VERSION,
                                     "protocol": PROTOCOL_VERSION, "status": "ok"},
                                    ensure_ascii=True))
        return
    if sys.argv[1:]:
        raise ValueError("不支持的 runner 参数")
    data = sys.stdin.buffer.read(MAX_INPUT + 1)
    if len(data) > MAX_INPUT:
        raise ValueError("输入大小超限")
    request = json.loads(data)
    os.chdir("/workspace")
    result = run(request)
    sys.stdout.write(json.dumps(result, ensure_ascii=True))


if __name__ == "__main__":
    main()
