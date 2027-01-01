"""在 1Panel 主容器更新期间，用临时 HTTP 实例承接流量。"""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time


APP = Path("/opt/gojxust/gojxust")
RELEASE = Path(__file__).resolve().parent
OLD = RELEASE / "gojxust"
NEW = RELEASE / "apiserver"
PRIMARY = "gojxust"
BRIDGE = "gojxust-http-only"
PROXY = "1Panel-openresty-LyXA"
SITES = Path("/opt/1panel/www/sites")
ROUTES = ("wx.ntrun.com/proxy/root.conf", "wx.ntrun.com/proxy/sse.conf", "mcp.ntrun.com/proxy/root.conf")
MAIN_PORT = 8089
TEMP_PORT = 18089


def run(*args):
    return subprocess.check_output(args, text=True, timeout=75).strip()


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def wait_for(check, seconds, description):
    deadline = time.monotonic() + seconds
    last_error = None
    while time.monotonic() < deadline:
        try:
            if check():
                return
        except (subprocess.CalledProcessError, ValueError) as error:
            last_error = error
        time.sleep(0.5)
    raise RuntimeError(description) from last_error


def health(port):
    if port:
        target = [f"http://127.0.0.1:{port}/health?ready=true"]
    else:
        target = ["--resolve", "wx.ntrun.com:443:127.0.0.1", "https://wx.ntrun.com/health?ready=true"]
    return json.loads(run("curl", "--noproxy", "*", "-fs", "--max-time", "3", *target))


def ready(port, http_only, legacy=False):
    data = health(port)
    if legacy:
        return data.get("status") == "ok"
    return data.get("status") == "ready" and data.get("http_only") is http_only


def check_auth(port):
    for host, path in (("wx.ntrun.com", "/api/v0/user/profile"), ("mcp.ntrun.com", "/api/mcp")):
        status = run("curl", "--noproxy", "*", "-sS", "--max-time", "3", "-o", "/dev/null",
                     "-w", "%{http_code}", "-H", f"Host: {host}", f"http://127.0.0.1:{port}{path}")
        if status != "401":
            raise RuntimeError(f"{host}{path} 鉴权检查返回 {status}")


def workers():
    processes = run("docker", "top", PROXY, "-eo", "pid,args")
    return {row.split()[0] for row in processes.splitlines() if "nginx: worker process" in row}


def switch(configs, to_bridge, legacy=False):
    # 只改三个站点片段中的上游地址，保留 TLS、Host、SSE 和其他 1Panel 设置。
    for path, original in configs.items():
        routed = original.replace(f"127.0.0.1:{MAIN_PORT};", f"127.0.0.1:{TEMP_PORT};")
        if path.read_text() not in (original, routed):
            raise RuntimeError(f"发布中配置已被其他操作修改: {path}")
        tmp = path.with_suffix(".release")
        shutil.copy2(path, tmp)
        tmp.write_text(routed if to_bridge else original)
        tmp.replace(path)

    run("docker", "exec", PROXY, "nginx", "-t")
    previous = workers()
    if not previous:
        raise RuntimeError("未找到 OpenResty worker")
    run("docker", "exec", PROXY, "nginx", "-s", "reload")
    wait_for(lambda: ready(None, to_bridge, legacy), 20, "公网域名回源检查失败")
    # 心跳会让空闲的 MCP GET 一直保持连接。只通知已切出且支持排空的进程。
    if not workers().isdisjoint(previous) and health(MAIN_PORT if to_bridge else TEMP_PORT).get("mcp_drain"):
        if to_bridge:
            run("docker", "exec", PRIMARY, "kill", "-USR1", primary_pid(digest(OLD)))
        else:
            run("docker", "kill", "--signal=USR1", BRIDGE)
    # reload 返回时旧 worker 仍可能服务上传或 SSE，必须等它们退出。
    wait_for(lambda: workers().isdisjoint(previous), 300, "旧连接仍在处理，保留两个实例")
    if not ready(None, to_bridge, legacy):
        raise RuntimeError("切换后回源检查失败")
    print("OpenResty 已切换到", BRIDGE if to_bridge else PRIMARY, flush=True)


def primary_pid(expected):
    pid = run("docker", "exec", PRIMARY, "pidof", "gojxust")
    if not pid.isdigit():
        raise RuntimeError("主进程数量异常")
    actual = run("docker", "exec", PRIMARY, "sha256sum", f"/proc/{pid}/exe").split()[0]
    if actual != expected:
        raise RuntimeError("运行中的主进程与预期版本不符")
    return pid


def start_bridge(binary):
    image = run("docker", "inspect", "-f", "{{.Image}}", PRIMARY)
    network = run("docker", "inspect", "-f", "{{.HostConfig.NetworkMode}}", PRIMARY)
    run("docker", "run", "-d", "--name", BRIDGE, "--restart", "unless-stopped",
        "--log-driver", "json-file", "--log-opt", "max-size=10m", "--log-opt", "max-file=2",
        "--label", f"gojxust.release={RELEASE.name}",
        "--network", network, "-p", f"127.0.0.1:{TEMP_PORT}:{MAIN_PORT}",
        "-v", f"{APP.parent}:/app", "-v", f"{binary}:/bridge:ro", "-w", "/app",
        "-e", "TZ=Asia/Shanghai", "-e", "GOJXUST_HTTP_ONLY=true", "-e", f"SERVER_PORT={MAIN_PORT}",
        "--entrypoint", "/bridge", image)


def stop_bridge():
    run("docker", "stop", "-t", "55", BRIDGE)
    run("docker", "rm", BRIDGE)


def install(binary):
    staged = APP.with_name("gojxust.next")
    shutil.copy2(binary, staged)
    staged.chmod(0o755)
    staged.replace(APP)


def replace_primary(old_hash, new_hash, legacy):
    pid = primary_pid(old_hash)
    if not ready(TEMP_PORT, True):
        raise RuntimeError("临时实例已失去就绪状态")
    install(NEW)
    try:
        # 1Panel 的 PID 1 是 bash，直接通知 Go 进程排空在途请求和 Worker。
        run("docker", "exec", PRIMARY, "kill", "-TERM", pid)
        wait_for(lambda: run("docker", "inspect", "-f", "{{.State.Status}}", PRIMARY) == "exited",
                 55, "旧主实例尚未退出")
        run("docker", "start", PRIMARY)
        wait_for(lambda: ready(MAIN_PORT, False), 60, "主实例未就绪")
        primary_pid(new_hash)
        check_auth(MAIN_PORT)
    except Exception:
        print("主实例启动失败，恢复旧版本", flush=True)
        install(OLD)
        run("docker", "restart", "-t", "10", PRIMARY)
        wait_for(lambda: ready(MAIN_PORT, False, legacy), 60, "回滚未就绪，继续由临时实例服务")
        primary_pid(old_hash)
        raise


def finish():
    # 中断后可以在同一备份目录重试收尾，避免误停其他发布启动的容器。
    owner = run("docker", "inspect", "-f", '{{index .Config.Labels "gojxust.release"}}', BRIDGE)
    current = digest(APP)
    if owner != RELEASE.name or current not in (digest(OLD), digest(NEW)):
        raise RuntimeError("发布目录与当前实例不匹配")
    primary_pid(current)
    legacy = health(MAIN_PORT).get("status") == "ok"
    if not ready(MAIN_PORT, False, legacy):
        raise RuntimeError("主实例异常，保留临时实例")
    check_auth(MAIN_PORT)
    configs = {SITES / route: (RELEASE / route).read_text() for route in ROUTES}
    switch(configs, False, legacy)
    stop_bridge()


def publish(expected):
    if digest(NEW) != expected or OLD.exists():
        raise RuntimeError("上传文件校验失败或发布目录已使用")
    old_hash = digest(APP)
    primary_pid(old_hash)
    legacy = health(MAIN_PORT).get("status") == "ok"
    if not ready(None, False, legacy):
        raise RuntimeError("当前主实例未就绪")
    check_auth(MAIN_PORT)
    configs = {}
    for route in ROUTES:
        path = SITES / route
        original = path.read_text()
        if original.count(f"proxy_pass http://127.0.0.1:{MAIN_PORT};") != 1:
            raise RuntimeError(f"未知的上游配置: {path}")
        configs[path] = original
        backup = RELEASE / route
        backup.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, backup)
    shutil.copy2(APP, OLD)
    if digest(OLD) != old_hash:
        raise RuntimeError("主程序备份校验失败")
    # 首次升级前的二进制不支持 HTTP-only。后续用已上线版本托管旧接口。
    start_bridge(NEW if legacy else OLD)
    try:
        wait_for(lambda: ready(TEMP_PORT, True), 30, "临时实例未就绪")
        check_auth(TEMP_PORT)
    except Exception:
        stop_bridge()
        raise

    try:
        switch(configs, True)
        replace_primary(old_hash, expected, legacy)
    finally:
        finish()
    print("发布成功", expected)


if __name__ == "__main__":
    os.umask(0o077)
    with open("/run/lock/gojxust-release.lock", "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if sys.argv[1] == "--finish":
            finish()
        else:
            publish(sys.argv[1])
