#!/usr/bin/env python3
# vuln_gate.py — CI 漏洞门禁：govulncheck / npm audit 基线 diff 只拦新增（纪律 3.2）
# 用法：govulncheck -json ./... | python3 scripts/vuln_gate.py --mode go --baseline docs/vuln_baseline_go.txt
#       npm audit --json --registry=https://registry.npmjs.org | python3 scripts/vuln_gate.py --mode npm --baseline docs/vuln_baseline_npm.txt
#       python3 scripts/vuln_gate.py --selftest
# 退出码 0=无新增，1=发现新增/到期漏洞，2=输入为空或扫描协议无效（fail-closed）
#
# 豁免机制：
#   基线条目格式：
#     <GO-ID 或 GHSA-ID> | DUE:YYYY-MM-DD | RUNTIME:yes/no | REASON:... | OWNER:...
#   到期日已过 = 视为新增（强制复核），避免"历史漏洞永久忽略"。
#
# 2026-11-30 Wave 1 安全加固：
#   1. 新增 valid_npm_scan()：拒绝 npm audit 网络/源站错误 JSON（{"error":...}）假绿；
#   2. 修复 check_go() 零 finding 回退 osv_ids 定时炸弹：有 config 协议头即严格只看 finding；
#   3. 修复 check_go() 无 DUE 条目被误判为「不在基线」的双端语义不一致；
#   4. 重构 check_npm() 传递链归约：通过 via 反向传播图归约至根因 GHSA ID 匹配基线，
#      禁止裸包名白名单静默放行该包未来披露的新 CVE；
#   5. 新增 --selftest 反向验证（8 组正反用例）。

import argparse
import datetime
import json
import re
import sys

GHSA_RE = re.compile(r"GHSA-[A-Za-z0-9]{4}-[A-Za-z0-9]{4}-[A-Za-z0-9]{4}", re.I)


def parse_baseline_entry(line):
    """解析基线条目 → (id, due_date)。返回 id 与可选到期日。"""
    line = line.strip()
    if not line or line.startswith("#"):
        return None, None
    m = re.match(r"^(GO-\d+-\d+|GHSA-[A-Za-z0-9-]+|@?[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)?)", line)
    if not m:
        print(f"[vuln_gate WARN] 基线行无法解析（该豁免不生效）: {line[:60]}", file=sys.stderr)
        return None, None
    vid = m.group(1)
    due = None
    dm = re.search(r"DUE:(\d{4}-\d{2}-\d{2})", line)
    if dm:
        try:
            due = datetime.date.fromisoformat(dm.group(1))
        except ValueError:
            due = None
    return vid, due


def load_go_baseline(baseline_path):
    """从基线文件读取在案的 GO-XXXX-XXXX ID → {id: due_date}"""
    entries = {}
    with open(baseline_path, "r", encoding="utf-8") as f:
        for line in f:
            vid, due = parse_baseline_entry(line)
            if vid and vid.startswith("GO-"):
                entries[vid] = due
    return entries


def load_npm_baseline(baseline_path):
    """从基线文件读取在案的 GHSA-XXXX 条目 → {id_upper: due_date}。
    若存在历史裸包名条目，显式告警且不作为 GHSA 豁免通配符。
    """
    entries = {}
    with open(baseline_path, "r", encoding="utf-8") as f:
        for line in f:
            vid, due = parse_baseline_entry(line)
            if not vid:
                continue
            key = vid.upper()
            if not key.startswith("GHSA-"):
                print(
                    f"[vuln_gate WARN] npm 基线含裸包名条目 '{vid}'：已忽略（为防掩盖新 CVE，npm 基线只认根因 GHSA-ID）",
                    file=sys.stderr,
                )
                continue
            entries[key] = due
    return entries


def check_go(data, baseline_ids, today=None):
    """解析 govulncheck -json（NDJSON）并按基线裁决。

    govulncheck v1 JSON 协议（含顶层 config 对象）：
      - 严格仅统计 finding 段的 osv ID（真实可达调用链）；
      - 即使 finding 为空、osv 非空，也绝不回退 osv_ids（避免修复后反被不可达 osv 误报）。
    无 config 对象（极早期旧版协议）才回退 osv_ids。
    """
    finding_ids = set()
    osv_ids = set()
    has_config = False
    decoder = json.JSONDecoder()
    pos = 0
    s = data.strip()
    while pos < len(s):
        while pos < len(s) and s[pos] in " \t\n\r":
            pos += 1
        if pos >= len(s):
            break
        try:
            obj, end = decoder.raw_decode(s, pos)
            pos = end
            if not isinstance(obj, dict):
                continue
            if "config" in obj and isinstance(obj["config"], dict):
                has_config = True
            if "finding" in obj:
                f = obj["finding"]
                if isinstance(f, dict) and isinstance(f.get("osv"), str) and f["osv"].startswith("GO-"):
                    finding_ids.add(f["osv"])
            elif "osv" in obj:
                v = obj["osv"]
                if isinstance(v, dict) and isinstance(v.get("id"), str) and v["id"].startswith("GO-"):
                    osv_ids.add(v["id"])
        except json.JSONDecodeError:
            pos += 1

    ids_found = finding_ids if has_config else (finding_ids if finding_ids else osv_ids)
    new = []
    today = today or datetime.date.today()
    for vid in sorted(ids_found):
        if vid not in baseline_ids:
            new.append(f"{vid} (不在基线)")
            continue
        due = baseline_ids[vid]
        if due is not None and due < today:
            new.append(f"{vid} (基线豁免已到期 {due}，强制复核)")
    return new


def valid_go_scan(data):
    """只接受完整 govulncheck v1 NDJSON 及可识别的 config，拒绝错误文本/半段 JSON 假绿。"""
    decoder = json.JSONDecoder()
    pos = 0
    objects = 0
    valid_config = False
    try:
        while pos < len(data):
            while pos < len(data) and data[pos] in " \t\n\r":
                pos += 1
            if pos >= len(data):
                break
            obj, end = decoder.raw_decode(data, pos)
            pos = end
            objects += 1
            config = obj.get("config") if isinstance(obj, dict) else None
            if (
                isinstance(config, dict)
                and config.get("scanner_name") == "govulncheck"
                and config.get("protocol_version")
                and str(config.get("go_version", "")).startswith("go")
            ):
                valid_config = True
    except (json.JSONDecodeError, TypeError):
        return False
    return objects > 0 and valid_config


def valid_npm_scan(data):
    """校验 npm audit --json 协议合法性：拒绝 {"error": ...} 或残缺结构制造假绿。"""
    try:
        obj = json.loads(data) if isinstance(data, str) else data
    except (json.JSONDecodeError, TypeError):
        return False
    if not isinstance(obj, dict):
        return False
    if "error" in obj:
        return False
    # npm 7+ (auditReportVersion >= 2)
    if isinstance(obj.get("auditReportVersion"), int) and isinstance(obj.get("vulnerabilities"), dict):
        meta = obj.get("metadata")
        return isinstance(meta, dict) and isinstance(meta.get("vulnerabilities"), dict)
    # npm 6 legacy format
    if isinstance(obj.get("advisories"), dict) and isinstance(obj.get("metadata"), dict):
        return True
    return False


def _extract_ghsa_from_via_dict(via):
    url = str(via.get("url") or "")
    m = GHSA_RE.search(url)
    if m:
        return m.group(0).upper()
    if url:
        tail = url.rstrip("/").rsplit("/", 1)[-1].upper()
        if tail.startswith("GHSA-"):
            return tail
    src = via.get("source")
    if src is not None:
        return f"ADVISORY-{src}"
    return None


def _resolve_npm_v2_roots(vulns, pkg, memo, stack):
    """沿 via 依赖传播链解析 pkg 的全部根因公告 ID 集合（含环路保护）。"""
    if pkg in memo:
        return memo[pkg]
    if pkg in stack:
        return set()
    stack.add(pkg)
    roots = set()
    entry = vulns.get(pkg)
    if isinstance(entry, dict):
        for via in entry.get("via", []):
            if isinstance(via, dict):
                aid = _extract_ghsa_from_via_dict(via)
                if aid:
                    roots.add(aid)
            elif isinstance(via, str) and via in vulns:
                roots.update(_resolve_npm_v2_roots(vulns, via, memo, stack))
    stack.discard(pkg)
    memo[pkg] = roots
    return roots


def _iter_npm_findings(findings):
    """统一迭代 npm audit 报告条目，产出 {'label': str, 'root_ids': set[str]}。"""
    vulns = findings.get("vulnerabilities")
    if isinstance(vulns, dict) and vulns:
        memo = {}
        for pkg, v in sorted(vulns.items()):
            roots = _resolve_npm_v2_roots(vulns, pkg, memo, set())
            title = ""
            for via in v.get("via", []):
                if isinstance(via, dict) and via.get("title"):
                    title = via["title"]
                    break
            label = f"{pkg}（{v.get('severity', '?')}）{title}".strip()
            yield {"label": label, "root_ids": roots}
        return

    advisories = findings.get("advisories")
    if isinstance(advisories, dict) and advisories:
        for id_, adv in sorted(advisories.items()):
            roots = set()
            for field in (adv.get("github_advisory_id"), adv.get("url")):
                if isinstance(field, str):
                    m = GHSA_RE.search(field)
                    if m:
                        roots.add(m.group(0).upper())
            if not roots:
                roots.add(str(id_).upper())
            label = f"{id_} ({adv.get('module_name', '')}) {adv.get('title', '')}".strip()
            yield {"label": label, "root_ids": roots}


def check_npm(data, baseline_entries, today=None):
    findings = json.loads(data) if isinstance(data, str) else data
    new = []
    today = today or datetime.date.today()
    for item in _iter_npm_findings(findings):
        roots = item["root_ids"]
        if not roots:
            new.append(f"{item['label']} (无法解析根因 GHSA，fail-closed 阻断)")
            continue
        missing = sorted(r for r in roots if r not in baseline_entries)
        if missing:
            new.append(f"{item['label']} [{', '.join(missing)}] (不在基线)")
            continue
        expired = sorted(
            (r, baseline_entries[r])
            for r in roots
            if baseline_entries[r] is not None and baseline_entries[r] < today
        )
        if expired:
            detail = ", ".join(f"{r}@{d}" for r, d in expired)
            new.append(f"{item['label']} 基线豁免已到期 {detail}，强制复核")
    return new


def run_selftest():
    """门禁反向自测（8 组正反用例，覆盖 Go & npm 协议校验、归约豁免与到期阻断）。"""
    today = datetime.date(2026, 11, 30)
    future = datetime.date(2027, 1, 31)
    past = datetime.date(2026, 11, 1)

    # 1. npm error JSON 必须被 valid_npm_scan 拒收
    err_json = json.dumps({"error": {"code": "ENOTFOUND", "summary": "registry unreachable"}})
    assert not valid_npm_scan(err_json), "npm error JSON 应被判无效"

    # 2. npm 零漏洞合法报告必须通过
    clean_npm = json.dumps({
        "auditReportVersion": 2,
        "vulnerabilities": {},
        "metadata": {"vulnerabilities": {"info": 0, "low": 0, "moderate": 0, "high": 0, "critical": 0, "total": 0}},
    })
    assert valid_npm_scan(clean_npm), "合法零漏洞 npm 报告应通过协议校验"
    assert check_npm(clean_npm, {}, today=today) == []

    # 3. npm 传递链仅用根因 GHSA 即可覆盖全链，不需裸包名
    chain_npm = json.dumps({
        "auditReportVersion": 2,
        "vulnerabilities": {
            "leaf": {
                "severity": "low",
                "via": [{"name": "leaf", "title": "test issue", "url": "https://github.com/advisories/GHSA-1111-2222-3333"}],
            },
            "mid": {"severity": "low", "via": ["leaf"]},
            "top": {"severity": "low", "via": ["mid"]},
        },
        "metadata": {"vulnerabilities": {"low": 3, "total": 3}},
    })
    assert valid_npm_scan(chain_npm)
    assert len(check_npm(chain_npm, {}, today=today)) == 3, "无基线时 3 个节点均应阻断"
    assert check_npm(chain_npm, {"GHSA-1111-2222-3333": future}, today=today) == [], "仅登记根因 GHSA 应覆盖整条传递链"

    # 4. 裸包名绝不能掩盖新 GHSA
    assert len(check_npm(chain_npm, {"LEAF": future, "MID": future, "TOP": future}, today=today)) == 3, "裸包名不得豁免新 GHSA"

    # 5. 已到期 GHSA 必须阻断
    exp_res = check_npm(chain_npm, {"GHSA-1111-2222-3333": past}, today=today)
    assert len(exp_res) == 3 and all("已到期" in x for x in exp_res), "到期条目应全部阻断"

    # 6. Go 现代协议：0 finding + 1 osv 绝不回退 osv_ids
    go_cfg = json.dumps({"config": {"protocol_version": "v1.0.0", "scanner_name": "govulncheck", "go_version": "go1.26.11"}})
    go_osv = json.dumps({"osv": {"id": "GO-2099-0001"}})
    go_clean = go_cfg + "\n" + go_osv + "\n"
    assert valid_go_scan(go_clean)
    assert check_go(go_clean, {}, today=today) == [], "0 finding 时不得回退 osv_ids"

    # 7. Go 现代协议：新增 finding 必阻断；过期 DUE 必阻断；无 DUE 在案条目不误报「不在基线」
    go_hit = go_clean + json.dumps({"finding": {"osv": "GO-2099-0002"}}) + "\n"
    assert check_go(go_hit, {}, today=today) == ["GO-2099-0002 (不在基线)"]
    assert check_go(go_hit, {"GO-2099-0002": past}, today=today) == [f"GO-2099-0002 (基线豁免已到期 {past}，强制复核)"]
    assert check_go(go_hit, {"GO-2099-0002": None}, today=today) == [], "无 DUE 在案条目不应误报不在基线"

    # 8. Go 非法文本必拒收
    assert not valid_go_scan("govulncheck: error loading packages")
    print("[vuln_gate --selftest] ALL 8 CHECKS PASSED")


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--mode", choices=["go", "npm"])
    p.add_argument("--baseline")
    p.add_argument("--selftest", action="store_true", help="运行门禁正反自测")
    args = p.parse_args()

    if args.selftest:
        run_selftest()
        sys.exit(0)

    if not args.mode or not args.baseline:
        p.error("非 --selftest 模式下必须提供 --mode 与 --baseline")

    data = sys.stdin.read()

    if not data.strip():
        print("⛔ 门禁输入为空：扫描工具未产出任何输出（工具链故障？）")
        print("   可能原因：govulncheck 不在 PATH / go 工具链缺失 / npm audit 网络失败 / 管道断裂。")
        print("   按 fail-closed 判为失败；修复工具链后重跑（不得以空输入视为通过）。")
        sys.exit(2)

    if args.mode == "go":
        if not valid_go_scan(data):
            print("⛔ govulncheck 输出协议无效或缺少可识别 config；按扫描失败处理，拒绝假绿")
            sys.exit(2)
        baseline_ids = load_go_baseline(args.baseline)
        new = check_go(data, baseline_ids)
        for vid in new:
            print(f"  NEW: {vid}")
        bl_size = len(baseline_ids)
    else:
        if not valid_npm_scan(data):
            print("⛔ npm audit 输出协议无效或包含 error 字段；按扫描失败处理，拒绝假绿")
            sys.exit(2)
        baseline_entries = load_npm_baseline(args.baseline)
        new = check_npm(data, baseline_entries)
        for item in new:
            print(f"  NEW: {item}")
        bl_size = len(baseline_entries)

    if new:
        print(f"\n⛔ {len(new)} 条新增/到期漏洞（超出基线），阻断交付。")
        print("   若须豁免：更新基线文件并标注根因 ID + 原因 + DUE:YYYY-MM-DD 复核期限（纪律 6.2），PR 内做完再重跑。")
        sys.exit(1)
    print(f"✅ 无新增漏洞（基线 {bl_size} 条在案）")
    sys.exit(0)


if __name__ == "__main__":
    main()
