#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Fortnite Power Rankings 順位表を公式サイトの内部APIから取得して JSON 出力する。

■ 特定したAPI
    GET https://www.fortnite.com/competitive/power-rankings.data?region={REGION}&page={PAGE}

    - https://www.fortnite.com/competitive/power-rankings は React Router v7 製の
      アプリで、順位表の描画には上記「.data」ローダーエンドポイントを使用している。
    - レスポンスは React Router の turbo-stream 形式
      (インデックス参照を多用したフラットな JSON 配列)。
    - 主なフィールド:
        leaderboardRows        … 1ページ分(25件)の順位行
        leaderboardTotalPages  … 総ページ数(全 10,000 位まで=400ページ)
        leaderboardCurrentPage … 現在ページ
      各行(row):
        rank           … PR順位
        deltaPosition  … 順位の変動(可変した数)
        displayName    … プレイヤー名
        score          … PRレーティング
        peakScore / deltaScore / country / id … その他
    - region は NAC / EU / BR / ASIA / ME / OCE などを指定(activeRegion に反映される)。

使い方:
    python fetch_power_rankings.py [REGION] [MAX_PAGES]
    例) python fetch_power_rankings.py NAC 2
        python fetch_power_rankings.py EU        # 全ページ取得
"""
import json
import sys
import time
import urllib.error
import urllib.request

# Windows のコンソール(cp932 等)でも非ASCIIな選手名を出力できるようにする
try:
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")
except Exception:
    pass

BASE = "https://www.fortnite.com/competitive/power-rankings.data"
HEADERS = {
    "User-Agent": (
        "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
        "(KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
    ),
    "Accept": "*/*",
}


def decode_turbo_stream(text):
    """turbo-stream のフラット配列をオブジェクトグラフへ復元する。"""
    flat = json.loads(text.splitlines()[0])
    memo = {}

    def dec(idx):
        # 負のインデックスは undefined / hole / ±Inf / NaN などの特殊値
        if isinstance(idx, int) and idx < 0:
            return None
        if idx in memo:
            return memo[idx]
        v = flat[idx]
        if isinstance(v, list):
            out = [dec(e) for e in v]          # 配列要素は参照インデックス
        elif isinstance(v, dict):
            # キーは "_<index>"、値も参照インデックス
            out = {dec(int(k[1:])): dec(ref) for k, ref in v.items()}
        else:
            out = v                            # スカラーはそのまま
        memo[idx] = out
        return out

    return dec(0)


def find_leaderboard(node):
    """デコード済みツリーから leaderboardRows を持つノードを探す(ルートキー変更に強い)。"""
    if isinstance(node, dict):
        if "leaderboardRows" in node:
            return node
        for v in node.values():
            found = find_leaderboard(v)
            if found:
                return found
    elif isinstance(node, list):
        for v in node:
            found = find_leaderboard(v)
            if found:
                return found
    return None


def fetch_page(region, page, retries=3):
    url = "%s?region=%s&page=%d" % (BASE, region, page)
    last_err = None
    for attempt in range(retries):
        try:
            req = urllib.request.Request(url, headers=HEADERS)
            with urllib.request.urlopen(req, timeout=30) as resp:
                text = resp.read().decode("utf-8")
            data = find_leaderboard(decode_turbo_stream(text))
            if data is None:
                raise RuntimeError("leaderboardRows が見つかりませんでした")
            return data
        except urllib.error.HTTPError as e:
            last_err = e
            # 403/429/5xx は Cloudflare の bot 対策やレート制限の可能性。指数バックオフで再試行
            if e.code in (403, 429) or e.code >= 500:
                time.sleep(1.5 * (attempt + 1))
                continue
            raise
    raise last_err


def fetch_rankings(region="NAC", max_pages=None):
    first = fetch_page(region, 1)
    total_pages = first.get("leaderboardTotalPages") or 1
    if max_pages:
        total_pages = min(total_pages, max_pages)

    rows = list(first["leaderboardRows"])
    for page in range(2, total_pages + 1):
        sys.stderr.write("fetching page %d/%d\r" % (page, total_pages))
        rows.extend(fetch_page(region, page)["leaderboardRows"])
        time.sleep(0.15)  # 過負荷を避けるための小休止
    sys.stderr.write("\n")

    # 要求された5項目へ整形
    return [
        {
            "rank": r.get("rank"),              # PR順位
            "change": r.get("deltaPosition"),   # 可変した数(順位変動)
            "playerName": r.get("displayName"), # プレイヤー名
            "prRating": r.get("score"),         # PRレーティング
            "region": region,                   # リージョン
        }
        for r in rows
    ]


def main():
    region = sys.argv[1] if len(sys.argv) > 1 else "NAC"
    max_pages = int(sys.argv[2]) if len(sys.argv) > 2 else None
    data = fetch_rankings(region, max_pages)
    out = json.dumps(data, ensure_ascii=False, indent=2)
    print(out)
    with open("power_rankings_%s.json" % region, "w", encoding="utf-8") as f:
        f.write(out)


if __name__ == "__main__":
    main()
