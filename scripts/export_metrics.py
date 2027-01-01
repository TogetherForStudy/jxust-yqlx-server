"""在服务器汇总日志和业务指标，供管理端与 SSH 报表共用。"""
import argparse
import csv
import gzip
import io
import json
import math
import os
import subprocess
import sys
import tarfile
import tempfile
import zipfile
import zlib
from collections import Counter, defaultdict
from contextlib import ExitStack
from datetime import date, datetime, timedelta, timezone
from pathlib import Path

CST = timezone(timedelta(hours=8))
SUMMARY = ("summary", "daily", "hourly")
DETAIL = ("runtime", "issues", "routes", "codes", "questions", "projects", "telemetry")
DOWNLOAD = "POST /api/v0/materials/:md5/download"
HTTP = ["请求数", "4xx", "5xx", "HTTP错误率%", "业务错误", "慢请求≥1秒", "平均毫秒", "P95上界毫秒", "P99上界毫秒",
        "响应字节", "缓存检查", "缓存命中", "记录结果数的查询", "空结果"]
ACTIVITY = ["有记录分钟数", "平均QPS", "全站峰值QPS", "峰值时刻（北京时间）", *HTTP, "资料下载记录", "鉴权访问人数",
            "刷题人数", "练习次数", "练习人数", "学习次数", "学习人数", "未细分题目次数", "未保留异常样本次数",
            "恢复片段数", "恢复日志异常数", "未保留操作次数"]
QUALITY = ["练习会话", "学习会话", "完成会话", "完成率%", "上报答题量", "答对量", "正确率%", "刷题小时"]
MCP_HTTP = ["MCP " + label for label in HTTP[:10]]
RUNTIME = ["db_open", "db_in_use", "db_idle", "db_max_open", "db_wait_count", "db_wait_us",
           "tasks", "batches", "empty_polls", "batch_limit", "batch_failures", "batch_max_size", "batch_total_us", "batch_max_us",
           "queue_depth", "queue_depth_error", "cpu_pct", "iowait_pct", "available_mib",
           "disk_read_kib", "disk_write_kib"]


def safe(value):
    if isinstance(value, str) and value.lstrip().startswith(("=", "+", "-", "@")):
        return "'" + value
    return value


def write_table(write, name, header, rows):
    write(name, header)
    for row in rows:
        write(name, row)


def rate(n, total):
    return round(100 * n / total, 2) if total else ""


def is_mcp(route):
    return route.split(" ", 1)[-1].rstrip("/") == "/api/mcp"


class HTTPStats:
    def __init__(self):
        self.counts = Counter()
        self.latency = Counter()

    def add_route(self, route, row, bounds):
        for key in ("count", "us", "bytes", "slow", "cache_checks", "cache_hits", "searches", "empty"):
            self.counts[key] += row.get(key, 0)
        for status, count in (row["status"] or {}).items():
            self.counts[status[0] + "xx"] += count
        self.counts["biz"] += sum(row.get("codes", {}).values())
        if route == DOWNLOAD:
            self.counts["downloads"] += row["status"].get("200", 0)
        for bound, n in zip([*bounds, math.ceil(row["max_us"] / 1000)], row["latency"]):
            if n:
                self.latency[bound] += n

    def merge(self, other):
        self.counts.update(other.counts)
        self.latency.update(other.latency)

    def snapshot(self):
        return [self.counts, list(self.latency.items())]

    def restore(self, snapshot):
        counts, histogram = snapshot
        self.counts = Counter(counts)
        self.latency = Counter(dict(histogram))

    def percentile(self, p):
        target = math.ceil(self.counts["count"] * p / 100)
        for upper, n in sorted(self.latency.items()):
            target -= n
            if target <= 0:
                return upper
        return ""

    def http_metrics(self):
        c = self.counts
        n = c["count"]
        return {
            "requests": n, "client_errors": c["4xx"], "server_errors": c["5xx"],
            "business_errors": c["biz"], "slow": c["slow"], "bytes": c["bytes"],
            "average_ms": round(c["us"] / 1000 / n, 2) if n else None,
            "p95_ms": self.percentile(95) if n else None, "p99_ms": self.percentile(99) if n else None,
        }

    def http(self):
        c = self.counts
        values = self.http_metrics()
        return [c["count"], c["4xx"], c["5xx"], rate(c["4xx"] + c["5xx"], c["count"]), c["biz"], c["slow"],
                values["average_ms"], values["p95_ms"], values["p99_ms"], c["bytes"],
                c["cache_checks"], c["cache_hits"], c["searches"], c["empty"]]


class Traffic(HTTPStats):
    def __init__(self):
        super().__init__()
        self.peak = 0
        self.peak_at = ""
        self.minutes = 0

    def add_minute(self, stamp, values):
        self.minutes += 1
        peak = max(values)
        if peak > self.peak:
            self.peak = peak
            self.peak_at = f"{stamp:%Y-%m-%d %H:%M}:{values.index(peak):02d}"

    def merge(self, other):
        super().merge(other)
        self.minutes += other.minutes
        if other.peak > self.peak:
            self.peak, self.peak_at = other.peak, other.peak_at

    def coverage(self):
        return {"minutes": self.minutes, "peak_qps": self.peak, "peak_at": self.peak_at}


class Stats(Traffic):
    def __init__(self):
        super().__init__()
        self.mcp = HTTPStats()
        self.mini = Traffic()
        self.users = {"visit": set(), "study": set(), "practice": set()}
        self.incomplete = False
        self.missing = 0

    def merge(self, other):
        super().merge(other)
        self.mcp.merge(other.mcp)
        self.mini.merge(other.mini)
        self.missing += other.missing
        self.incomplete |= other.incomplete
        for mode in self.users:
            self.users[mode].update(other.users[mode])

    def unique(self, mode):
        if self.incomplete:
            return ""
        if mode == "review":
            return len(self.users["study"] | self.users["practice"])
        return len(self.users[mode])

    def row(self):
        c = self.counts
        if not self.minutes:
            return [0] + [""] * (len(ACTIVITY) - 1)
        return [self.minutes, round(c["count"] / (60 * self.minutes), 3), self.peak, self.peak_at,
                *self.http(), c["downloads"], self.unique("visit"), self.unique("review"),
                c["practice"], self.unique("practice"),
                c["study"], self.unique("study"), c["overflow"], c["omitted"],
                c["recovered"], c["journal_errors"], c["omitted_operations"]]


def quality(c):
    if not c:
        return [""] * len(QUALITY)
    return [c["practice"], c["study"], c["completed"], rate(c["completed"], c["practice"] + c["study"]),
            c["answers"], c["correct"], rate(c["correct"], c["answers"]), round(c["seconds"] / 3600, 2)]


def reviews(events):
    daily = defaultdict(Counter)
    projects = defaultdict(Counter)
    for row in events:
        if row["event"] != "review_session_summary":
            continue
        c = daily[row["day"]]
        metric, dimension = row["metric_key"], row["dimension"]
        count, value = row["count"], row["value_sum"]
        if metric == "mode":
            c[dimension] += count
            c["seconds"] += value
        elif metric == "summary" and dimension == "completed":
            c["completed"] += count
        elif metric == "summary" and dimension == "practice_answers":
            c["answers"] += count
            c["correct"] += value
        elif metric == "project":
            projects[dimension]["sessions"] += count
            projects[dimension]["seconds"] += value
        elif metric == "project_completed":
            projects[dimension]["completed"] += count
        elif metric == "project_correct":
            projects[dimension]["answers"] += count
            projects[dimension]["correct"] += value
    return daily, projects


def next_header(fp):
    """写入中断后，从下一个独立的 gzip 成员继续读取。"""
    suffix = b""
    while chunk := fp.read(65536):
        data = suffix + chunk
        start = data.find(b"\x1f\x8b\x08")
        if start >= 0:
            return data[start:]
        suffix = data[-2:]
    return b""


def entries(source, name, damage=None):
    try:
        fp = (source / name).open("rb") if isinstance(source, Path) else source.extractfile(name)
    except (KeyError, FileNotFoundError):
        return
    with fp:
        chunk = fp.read(65536)
        while chunk:
            start = fp.tell() - len(chunk)
            decoder = zlib.decompressobj(16 + zlib.MAX_WBITS)
            raw = bytearray()
            try:
                while not decoder.eof:
                    raw.extend(decoder.decompress(chunk))
                    chunk = decoder.unused_data if decoder.eof else fp.read(65536)
                    if not chunk and not decoder.eof:
                        raise EOFError
                # 校验整个成员和全部行后再计入报表，避免半条写入导致误计。
                rows = [json.loads(line) for line in raw.splitlines()]
            except (EOFError, zlib.error, ValueError):
                if damage is not None:
                    damage[name] += 1
                else:
                    print(f"{name} 偏移 {start} 处数据受损，已跳过该段", file=sys.stderr)
                fp.seek(start + 1)
                chunk = next_header(fp)
                continue
            yield from rows
            if not chunk:
                chunk = fp.read(65536)


def records(source, day, kind, damage=None):
    for prefix in ("", "bridge-"):
        for row in entries(source, f"{prefix}{kind}-{day}.jsonl.gz", damage):
            if kind == "issues" and row.get("action") == "slow_request" and is_mcp(row.get("route", "")):
                row["action"] = "mcp_slow"
            yield row


class DetailTables:
    """仅完整报表累计逐题和错误明细，运行指标直接写入 CSV。"""
    def __init__(self, write):
        self.write = write
        self.codes = Counter()
        self.questions = defaultdict(Counter)
        self.projects = defaultdict(Counter)


def compile_day(source, day, routes, detail, damage):
    hours = defaultdict(Stats)
    seconds = defaultdict(lambda: [0] * 60)
    mini_segments = defaultdict(list)
    for m in records(source, day, "metrics", damage):
        stamp = datetime.fromtimestamp(m["minute"], CST)
        hour = hours[stamp.hour]
        mini_segments[stamp].append((m.get("mini_program"), m["bounds_ms"]))
        per_second = seconds[stamp]
        for second, count in enumerate(m["seconds"]):
            per_second[second] += count
        for route, row in m.get("routes", {}).items():
            traffic = hour.mcp if is_mcp(route) else hour
            traffic.add_route(route, row, m["bounds_ms"])
            if routes is None:
                continue
            routes[route].add_route(route, row, m["bounds_ms"])
            if detail is None:
                continue
            for kind in ("status", "codes", "reasons"):
                for key, count in row.get(kind, {}).items():
                    detail.codes[route, kind, key] += count
        hour.incomplete |= m.get("participant_overflow", False)
        for token, flags in m.get("participants", {}).items():
            for bit, mode in ((1, "visit"), (2, "study"), (4, "practice")):
                if flags & bit:
                    hour.users[mode].add(token)
        for mode in ("study", "practice"):
            item = m[mode]
            hour.counts[mode] += item["count"]
            hour.counts["overflow"] += item.get("overflow", 0)
            if detail is not None:
                for qid, count in item.get("questions", {}).items():
                    detail.questions[qid][mode] += count
        hour.counts["omitted"] += m.get("omitted_examples", 0)
        for name in ("recovered", "journal_errors", "omitted_operations"):
            hour.counts[name] += int(m.get(name, 0))
        if detail is None:
            continue
        for project, count in m.get("projects", {}).items():
            detail.projects[project]["visits"] += count
        if "runtime" in m:
            detail.write("runtime", [str(stamp), *(m["runtime"].get(k, "") for k in RUNTIME)])
    for stamp, values in sorted(seconds.items()):
        hour = hours[stamp.hour]
        hour.add_minute(stamp, values)
        # 滚动发布时同一分钟可能跨版本，缺少来源的片段会使整个分钟不可比。
        segments = mini_segments[stamp]
        if any(mini is None for mini, _ in segments):
            continue
        counts = [0] * 60
        for mini, bounds in segments:
            hour.mini.add_route("", mini["http"], bounds)
            for second, count in enumerate(mini["seconds"]):
                counts[second] += count
        hour.mini.add_minute(stamp, counts)
    return hours


def archive_stamp(source, day):
    # 主实例与接流实例都可能补写或替换历史文件。
    stamp = []
    for prefix in ("", "bridge-"):
        try:
            st = (source / f"{prefix}metrics-{day}.jsonl.gz").stat()
            stamp.append([st.st_ino, st.st_size, st.st_mtime_ns, st.st_ctime_ns])
        except FileNotFoundError:
            stamp.append(None)
    return stamp


def read_rollup(path, stamp):
    try:
        with gzip.open(path, "rb") as stream:
            data = json.load(stream)
        if data["version"] != 2 or data["stamp"] != stamp:
            return None
        stats = Stats()
        stats.restore(data["http"])
        stats.mcp.restore(data["mcp"])
        stats.mini.restore(data["mini"])
        stats.mini.minutes, stats.mini.peak, stats.mini.peak_at = data["mini_coverage"]
        stats.minutes, stats.peak, stats.peak_at = data["coverage"]
        stats.incomplete = data["incomplete"]
        for mode in ("study", "practice"):
            stats.users[mode].update(data[mode])
        routes = defaultdict(HTTPStats)
        for route, snapshot in data["routes"].items():
            routes[route].restore(snapshot)
        return stats, routes
    except (OSError, EOFError, zlib.error, ValueError, KeyError, TypeError):
        return None


def write_rollup(path, stamp, stats, routes):
    # 仅供网页跨日合并。保留刷题去重标识和直方图，业务库指标每次实时查询。
    data = {"version": 2, "stamp": stamp, "http": stats.snapshot(), "mcp": stats.mcp.snapshot(),
            "mini": stats.mini.snapshot(), "mini_coverage": [stats.mini.minutes, stats.mini.peak, stats.mini.peak_at],
            "coverage": [stats.minutes, stats.peak, stats.peak_at], "incomplete": stats.incomplete,
            "practice": list(stats.users["practice"]), "study": list(stats.users["study"]),
            "routes": {route: item.snapshot() for route, item in routes.items()}}
    body = gzip.compress(json.dumps(data, separators=(",", ":")).encode(), compresslevel=2)
    if len(body) > 128 * 1024:
        return
    # 写入由报表目录锁串行化，异常退出也只留下一个可覆盖的临时文件。
    temp = path.parent / ".overview.tmp"
    try:
        with os.fdopen(os.open(temp, os.O_CREAT | os.O_WRONLY | os.O_TRUNC | os.O_NOFOLLOW, 0o600), "wb") as fp:
            fp.write(body)
        temp.replace(path)
    except OSError:
        pass  # 只读归档也能生成概览。


def overview_day(source, day, routes, damage):
    path = source / f".overview-{day}.json.gz"
    stamp = archive_stamp(source, day)
    cached = read_rollup(path, stamp) if any(stamp) else None
    if cached is None:
        per_route = defaultdict(HTTPStats)
        errors = Counter()
        hours = compile_day(source, day, per_route, None, errors)
        stats = merge_hours(hours)
        damage.update(errors)
        if stats.minutes and not errors and stamp == archive_stamp(source, day):
            write_rollup(path, stamp, stats, per_route)
    else:
        stats, per_route = cached
    for name, counts in per_route.items():
        routes[name].merge(counts)
    return stats


def merge_hours(hours):
    stats = Stats()
    for h in sorted(hours):
        stats.merge(hours[h])
    return stats


def aggregate(source, data, start, end, *, routes, damage, detail=None, overview=False):
    active = {row["day"]: row["active"] for row in data["days"] or []}
    signups = {row["day"]: row["new_users"] for row in data["signups"] or []}
    daily_quality, project_quality = reviews(data["events"] or [])
    if detail is not None:
        detail.projects.update(project_quality)
    overall, totals = Stats(), Counter()
    now = datetime.now(CST)
    oldest = now.date() - timedelta(days=364)
    cache_days = overview and start != end and isinstance(source, Path)
    if cache_days:
        for path in source.glob(".overview-????-??-??.json.gz"):
            try:
                cached_day = date.fromisoformat(path.name[10:20])
                if cached_day < oldest or not any(archive_stamp(source, cached_day)):
                    path.unlink()
            except (OSError, ValueError):
                continue
    for day_no in range((end - start).days + 1):
        current = start + timedelta(days=day_no)
        day = str(current)
        if cache_days and oldest <= current < now.date():
            hours = {}
            stats = overview_day(source, day, routes, damage)
        else:
            hours = compile_day(source, day, routes, detail, damage)
            stats = merge_hours(hours)
        expected = now.hour * 60 + now.minute if current == now.date() else 1440
        stats.missing = max(0, expected - stats.minutes)
        overall.merge(stats)
        totals.update(daily_quality[day])
        if stats.missing and damage is None:
            print(f"{day} 有 {stats.minutes}/{expected} 分钟记录，按已有数据统计", file=sys.stderr)
        yield day, stats, active.get(day, 0), signups.get(day, 0), daily_quality[day], hours
    yield None, overall, data["active"], sum(signups.values()), totals, {}


def report(source, data, start, end, write, summary, damage=None):
    if data["from"] != str(start) or data["through"] != str(end):
        raise ValueError("归档日期与指定日期不一致")
    routes = None if summary else defaultdict(HTTPStats)
    detail = None if summary else DetailTables(write)
    daily, hourly = [], []
    missing = 0
    if not summary:
        write("runtime", ["北京时间", *RUNTIME])
    for day, stats, active, signups, counts, hours in aggregate(
            source, data, start, end, routes=routes, damage=damage, detail=detail):
        if day is None:
            total = [start, end, active, signups, *stats.row(), *quality(counts), *stats.mcp.http()[:10]]
            missing = stats.missing
        else:
            daily.append([day, active, signups, *stats.row(), *quality(counts), *stats.mcp.http()[:10]])
            for h in sorted(hours):
                hourly.append([f"{day} {h:02}:00", *hours[h].row(), *hours[h].mcp.http()[:10]])
    write_table(write, "hourly", ["北京时间", *ACTIVITY, *MCP_HTTP], hourly)
    write("summary", ["开始", "结束", "去重活跃人数", "新增用户", *ACTIVITY, *QUALITY, *MCP_HTTP])
    write("summary", total)
    write_table(write, "daily", ["日期", "日活", "新增用户", *ACTIVITY, *QUALITY, *MCP_HTTP], daily)
    if detail is None:
        return missing
    titles = {str(row["id"]): row["name"] for row in data["projects"] or []}
    question_projects = {str(row["id"]): str(row["project_id"]) for row in data.get("questions") or []}
    events = data["events"] or []
    keys = ["action", "route", "status", "code", "latency_ms", "request_id", "reason", "trace", "count"]
    write("issues", ["北京时间", *keys])
    for day_no in range((end - start).days + 1):
        day = str(start + timedelta(days=day_no))
        for issue in records(source, day, "issues", damage):
            timestamp = datetime.fromtimestamp(issue["time"], CST)
            write("issues", [str(timestamp), *(issue.get(k, "") for k in keys)])
    write_table(write, "routes", ["路由", *HTTP], ([r, *s.http()] for r, s in
                sorted(routes.items(), key=lambda item: -item[1].counts["count"])))
    write_table(write, "codes", ["路由", "类型", "状态码或原因", "次数"],
                ([*key, count] for key, count in detail.codes.most_common()))
    for qid, counts in detail.questions.items():
        if qid in question_projects:
            detail.projects[question_projects[qid]].update(counts)
    write_table(write, "questions", ["题目ID", "题库ID", "练习次数", "学习次数"],
                ([qid, question_projects.get(qid, ""), c["practice"], c["study"]] for qid, c in
                 sorted(detail.questions.items(), key=lambda item: -sum(item[1].values()))))
    write_table(write, "projects", ["题库ID", "名称", "进入次数", "练习次数", "学习次数", "上报会话", "完成会话", "完成率%",
                                    "答题量", "答对量", "正确率%", "刷题小时"],
                ([pid, titles.get(pid, ""), c["visits"], c["practice"], c["study"], c["sessions"], c["completed"],
                  rate(c["completed"], c["sessions"]), c["answers"], c["correct"],
                  rate(c["correct"], c["answers"]), round(c["seconds"] / 3600, 2)]
                 for pid, c in sorted(detail.projects.items(), key=lambda item: -item[1]["visits"])))
    columns = ["day", "event", "metric_key", "dimension", "count", "value_sum"]
    write_table(write, "telemetry", columns, ([row[k] for k in columns] for row in events))
    return missing


def web_period(stats):
    site = HTTPStats()
    site.merge(stats)
    site.merge(stats.mcp)
    mini = stats.mini
    return {
        **stats.http_metrics(), **stats.coverage(),
        "site": {**site.http_metrics(), **stats.coverage()},
        "mini_program": {**mini.http_metrics(), **mini.coverage()} if mini.minutes else None,
        "mcp": stats.mcp.http_metrics(),
        "practice": stats.counts["practice"], "study": stats.counts["study"],
        "reviewers": None if stats.incomplete else stats.unique("review"),
        "omitted": stats.counts["omitted"],
    }


def web_overview(source, data, start, end, damage):
    routes = defaultdict(HTTPStats)
    result = {"daily": [], "hourly": []}
    for day, stats, active, signups, counts, hours in aggregate(
            source, data, start, end, routes=routes, damage=damage, overview=True):
        row = {**web_period(stats), "active": active, "signups": signups,
               "accuracy": rate(counts["correct"], counts["answers"]) if counts["answers"] else None,
               "answers": counts["answers"], "correct": counts["correct"]}
        if day is None:
            result["summary"] = row
            result["missing_minutes"] = stats.missing
            for name in ("recovered", "journal_errors", "omitted_operations"):
                result[name] = stats.counts[name]
        else:
            result["daily"].append({"day": day, **row})
            if start == end:
                result["hourly"] = [{"hour": h, **web_period(hours[h])} for h in sorted(hours)]
    result["routes"] = [{"route": name, **stats.http_metrics()} for name, stats in
                        sorted(routes.items(), key=lambda item: -item[1].counts["count"])]
    result["damaged"] = sum(damage.values())
    return result


def web_issues(source, start, end, query, damage):
    # 从最新日期开始，只在单日内对两种实例的样本合并排序。
    keyword = query.get("q", "").strip().casefold()
    action = query.get("action", "")
    limit = query["size"]
    skip = (query["page"] - 1) * limit
    items = []
    fields = ("action", "route", "reason", "request_id", "status", "code", "trace")
    for offset in range((end - start).days + 1):
        day = str(end - timedelta(days=offset))
        matches = []
        for issue in records(source, day, "issues", damage):
            if issue["action"] == "mcp_slow" and not action and not keyword:
                continue
            if action and issue["action"] != action:
                continue
            if keyword and not any(keyword in str(issue.get(k, "")).casefold() for k in fields):
                continue
            matches.append(issue)
        if skip >= len(matches):
            skip -= len(matches)
            continue
        matches.sort(key=lambda item: item["time"], reverse=True)
        items.extend(matches[skip:skip + limit + 1 - len(items)])
        skip = 0
        if len(items) > limit:
            break
    return {"items": items[:limit], "has_more": len(items) > limit, "damaged": sum(damage.values())}


def web_zip(source, data, start, end, summary, damage):
    # 每张表连续写入同一个 ZIP，逐行压缩，不在服务器上展开 CSV。
    with zipfile.ZipFile(sys.stdout.buffer, "w", zipfile.ZIP_DEFLATED, compresslevel=3) as archive:
        current, stream, writer = None, None, None

        def write(name, row):
            nonlocal current, stream, writer
            if name != current:
                if stream:
                    stream.close()
                stream = io.TextIOWrapper(archive.open(name + ".csv", "w"), encoding="utf-8-sig", newline="")
                writer = csv.writer(stream)
                current = name
            writer.writerow(map(safe, row))

        try:
            missing = report(source, data, start, end, write, summary, damage)
        finally:
            if stream:
                stream.close()
        warnings = []
        if missing:
            warnings.append(f"所选范围缺少 {missing} 分钟归档。统计基于现有数据，逐日覆盖见 daily.csv。")
        for name, n in sorted(damage.items()):
            warnings.append(f"{name} 已跳过 {n} 个受损片段。")
        if warnings:
            archive.writestr("warnings.txt", "\n".join(warnings))


def web_report(query):
    import fcntl

    # 与 SSH 导出的 flock -n . 共用目录锁，接流实例也在同一工作目录。
    lock = os.open(".", os.O_RDONLY)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        sys.exit(75)
    os.nice(15)
    data = query["data"]
    source = Path(data["log_dir"])
    start, end = date.fromisoformat(data["from"]), date.fromisoformat(data["through"])
    damage = Counter()
    mode = query["mode"]
    if mode in ("summary", "full"):
        web_zip(source, data, start, end, mode == "summary", damage)
        return
    if mode == "issues":
        result = web_issues(source, start, end, query["filter"], damage)
    else:
        result = web_overview(source, data, start, end, damage)
    json.dump(result, sys.stdout, ensure_ascii=False, separators=(",", ":"))


def serve(start, end, summary):
    # 旧程序会忽略子命令并启动 Web 服务和 Worker，先检查二进制里的帮助文本。
    check = subprocess.run(["grep", "-aqF", "gojxust export-metrics [--report-data", "./gojxust"])
    if check.returncode:
        sys.exit("请先发布支持服务器报表的 gojxust 版本")
    mode = "--summary-data" if summary else "--report-data"
    snapshot = subprocess.check_output(["./gojxust", "export-metrics", mode, str(start), str(end)])
    data = json.loads(snapshot)
    del snapshot
    # 多张表交错生成，首列标识目标表。直接压缩到 SSH，服务器无需暂存报表。
    with gzip.open(sys.stdout.buffer, "wt", encoding="utf-8", newline="", compresslevel=3) as stream:
        writer = csv.writer(stream)

        def send(name, row):
            writer.writerow([name, *row])

        report(Path(data["log_dir"]), data, start, end, send, summary)


def download(args, write):
    # 脚本随 SSH 标准输入交给容器，单实例、低 CPU 优先级、空闲 I/O 优先级。
    command = ["ssh", "-T", "--", args.host, "docker", "exec", "-i", "-w", "/app", "-e", "GOMAXPROCS=1",
               "gojxust", "flock", "-n", "-E", "75", ".", "nice", "-n", "15", "ionice", "-c", "3",
               "python3", "-", "--server", str(args.start), str(args.end)]
    if args.summary:
        command.append("--summary")
    with Path(__file__).open("rb") as script, tempfile.TemporaryFile() as result:
        proc = subprocess.run(command, stdin=script, stdout=result)
        if proc.returncode == 75:
            sys.exit("服务器已有报表正在生成，请稍后再试")
        if proc.returncode:
            sys.exit("服务器导出失败，请检查上方错误信息")
        size = result.tell()
        result.seek(0)
        with gzip.open(result, "rt", encoding="utf-8", newline="") as stream:
            for name, *row in csv.reader(stream):
                write(name, row)
    return size


def save_report(args, folder):
    tables = SUMMARY if args.summary else SUMMARY + DETAIL
    writers = {}
    with ExitStack() as files:
        def write(name, row):
            if name not in tables:
                raise ValueError(f"未知报表 {name}")
            if name not in writers:
                path = folder / (name + ".csv")
                fp = files.enter_context(path.open("x", encoding="utf-8-sig", newline=""))
                writers[name] = csv.writer(fp)
            writers[name].writerow(map(safe, row))

        if args.host:
            size = download(args, write)
        else:
            with tarfile.open(args.archive) as archive:
                data = json.load(archive.extractfile("business.json"))
                report(archive, data, args.start, args.end, write, args.summary)
            size = None
        if set(writers) != set(tables):
            raise ValueError("报表文件不完整")
    return size


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--host", help="1Panel 服务器 SSH 主机名")
    source.add_argument("--archive", type=Path, help="本地 export-metrics 生成的 tar 文件")
    source.add_argument("--server", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("--summary", action="store_true", help="只生成总览、每日和分小时报表")
    parser.add_argument("start", type=date.fromisoformat)
    parser.add_argument("end", type=date.fromisoformat)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if not 0 <= (args.end - args.start).days <= 365:
        parser.error("日期范围需为 1 至 366 天")
    if args.server:
        serve(args.start, args.end, args.summary)
        return
    suffix = "-summary" if args.summary else ""
    folder = args.out or Path("temp") / f"metrics-{args.start}-{args.end}{suffix}"
    if folder.exists():
        parser.error("输出目录已存在，请用 --out 指定新目录")
    folder.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=folder.parent) as staging:
        staged = Path(staging) / "report"
        staged.mkdir(mode=0o700)
        try:
            size = save_report(args, staged)
        except (EOFError, OSError, ValueError, csv.Error, tarfile.TarError, zlib.error) as exc:
            parser.error(f"报表读取失败，{exc}")
        staged.rename(folder)
    if size is not None:
        print(f"压缩报表 {size:,} 字节")
    print(folder.resolve())


if __name__ == "__main__":
    if sys.argv[1:] == ["--web"]:
        web_report(json.load(sys.stdin.buffer))
    else:
        main()
