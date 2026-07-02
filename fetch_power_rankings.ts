#!/usr/bin/env node
/*
 * Fortnite Power Rankings 順位表を公式サイトの内部APIから取得して JSON 出力する。(TypeScript)
 *
 * ■ 特定したAPI
 *     GET https://www.fortnite.com/competitive/power-rankings.data?region={REGION}&page={PAGE}
 *
 *   - fortnite.com/competitive/power-rankings は React Router v7 製アプリで、
 *     順位表の描画に上記「.data」ローダーエンドポイントを使用している。
 *   - レスポンスは React Router の turbo-stream 形式
 *     (インデックス参照を多用したフラットな JSON 配列)。
 *   - 主なフィールド:
 *       leaderboardRows / leaderboardTotalPages / leaderboardCurrentPage
 *       各 row: rank(PR順位) / deltaPosition(順位変動) / displayName(プレイヤー名) /
 *               score(PRレーティング) / peakScore / deltaScore / country / id
 *   - region は NAC / EU / BR / ASIA / ME / OCE などを指定。
 *
 * 使い方:
 *     npx tsx fetch_power_rankings.ts [REGION] [MAX_PAGES]
 *     もしくは:  npx tsc fetch_power_rankings.ts --target ES2022 --module commonjs --lib ES2022,DOM
 *                node fetch_power_rankings.js NAC 2
 */
import * as fs from "fs";

const BASE = "https://www.fortnite.com/competitive/power-rankings.data";
const HEADERS: Record<string, string> = {
  "User-Agent":
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
    "(KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36",
  Accept: "*/*",
};

/** API の 1 行(必要な項目のみ型付け) */
interface LeaderboardRow {
  rank: number;
  displayName: string;
  score: number;
  peakScore?: number;
  deltaScore?: number;
  deltaPosition: number;
  country?: string;
  id?: string;
}

interface LeaderboardData {
  leaderboardRows: LeaderboardRow[];
  leaderboardTotalPages: number;
  leaderboardCurrentPage: number;
}

/** 出力する 5 項目 */
interface RankingOut {
  rank: number;        // PR順位
  change: number;      // 可変した数(順位変動)
  playerName: string;  // プレイヤー名
  prRating: number;    // PRレーティング
  region: string;      // リージョン
}

type Json = null | boolean | number | string | Json[] | { [k: string]: Json };

/** turbo-stream のフラット配列をオブジェクトグラフへ復元する。 */
function decodeTurboStream(text: string): Json {
  const flat: Json[] = JSON.parse(text.split("\n")[0]);
  const memo = new Map<number, Json>();
  function dec(idx: number): Json {
    if (idx < 0) return null; // undefined / hole / ±Inf / NaN などの特殊値
    if (memo.has(idx)) return memo.get(idx)!;
    const v = flat[idx];
    let out: Json;
    if (Array.isArray(v)) {
      out = v.map((ref) => dec(ref as number)); // 配列要素は参照インデックス
    } else if (v && typeof v === "object") {
      const o: { [k: string]: Json } = {};
      for (const [k, ref] of Object.entries(v)) {
        o[String(dec(Number(k.slice(1))))] = dec(ref as number); // キーは "_<index>"
      }
      out = o;
    } else {
      out = v; // スカラー
    }
    memo.set(idx, out);
    return out;
  }
  return dec(0);
}

/** デコード済みツリーから leaderboardRows を持つノードを探す。 */
function findLeaderboard(node: Json): LeaderboardData | null {
  if (Array.isArray(node)) {
    for (const v of node) {
      const found = findLeaderboard(v);
      if (found) return found;
    }
  } else if (node && typeof node === "object") {
    if ("leaderboardRows" in node) return node as unknown as LeaderboardData;
    for (const v of Object.values(node)) {
      const found = findLeaderboard(v);
      if (found) return found;
    }
  }
  return null;
}

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

async function fetchPage(region: string, page: number, retries = 3): Promise<LeaderboardData> {
  const url = `${BASE}?region=${region}&page=${page}`;
  let lastErr: Error | undefined;
  for (let attempt = 0; attempt < retries; attempt++) {
    const res = await fetch(url, { headers: HEADERS });
    if (res.ok) {
      const data = findLeaderboard(decodeTurboStream(await res.text()));
      if (!data) throw new Error("leaderboardRows が見つかりませんでした");
      return data;
    }
    lastErr = new Error(`HTTP ${res.status} for ${url}`);
    // 403/429/5xx は Cloudflare の bot 対策やレート制限の可能性。指数バックオフで再試行
    if (res.status === 403 || res.status === 429 || res.status >= 500) {
      await sleep(1500 * (attempt + 1));
      continue;
    }
    throw lastErr;
  }
  throw lastErr!;
}

async function fetchRankings(region = "NAC", maxPages: number | null = null): Promise<RankingOut[]> {
  const first = await fetchPage(region, 1);
  let totalPages = first.leaderboardTotalPages || 1;
  if (maxPages) totalPages = Math.min(totalPages, maxPages);

  const rows: LeaderboardRow[] = [...first.leaderboardRows];
  for (let page = 2; page <= totalPages; page++) {
    process.stderr.write(`fetching page ${page}/${totalPages}\r`);
    rows.push(...(await fetchPage(region, page)).leaderboardRows);
    await sleep(150); // 過負荷を避けるための小休止
  }
  process.stderr.write("\n");

  // 要求された5項目へ整形
  return rows.map((r) => ({
    rank: r.rank,               // PR順位
    change: r.deltaPosition,    // 可変した数(順位変動)
    playerName: r.displayName,  // プレイヤー名
    prRating: r.score,          // PRレーティング
    region,                     // リージョン
  }));
}

async function main(): Promise<void> {
  const region = process.argv[2] || "NAC";
  const maxPages = process.argv[3] ? Number(process.argv[3]) : null;
  const data = await fetchRankings(region, maxPages);
  const out = JSON.stringify(data, null, 2);
  console.log(out);
  fs.writeFileSync(`power_rankings_${region}.json`, out, "utf-8");
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
