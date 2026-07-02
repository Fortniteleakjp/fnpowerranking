# Fortnite Power Rankings 取得ツール

[https://www.fortnite.com/competitive/power-rankings](https://www.fortnite.com/competitive/power-rankings) の
パワーランキング順位表を、ページが内部で使用しているAPIから取得し、JSON として出力します。
実装は **Python / Go / JavaScript / TypeScript** の4種類です。

---

## 特定したAPI

順位表ページ（`fortnite.com/competitive/power-rankings`）は **React Router v7** 製のアプリで、
順位表データは以下の **ローダーエンドポイント（`.data`）** から取得しています。

```
GET https://www.fortnite.com/competitive/power-rankings.data?region={REGION}&page={PAGE}
```

| パラメータ | 説明 | 例 |
|-----------|------|----|
| `region`  | リージョン（`activeRegion` に反映される） | `NAC`, `EU`, `BR`, `ASIA`, `ME`, `OCE` |
| `page`    | ページ番号（1始まり・**1ページ25件**） | `1`, `2`, ... |

- **レスポンス形式**: React Router の **turbo-stream**（`Content-Type: text/x-script`）。
  インデックス参照を多用したフラットな JSON 配列で、そのままでは読めないため専用のデコードが必要です
  （各実装に `decodeTurboStream()` として同梱）。
- デコード後、`leaderboardRows` 配列に順位行が入っています。

### レスポンスの主なフィールド

| パス | 内容 |
|------|------|
| `leaderboardRows` | 1ページ分（25件）の順位行 |
| `leaderboardTotalPages` | 総ページ数（例: 400 = 全10,000位） |
| `leaderboardCurrentPage` | 現在ページ |
| `event` | 対象イベント（`eventId` / `eventWindowId`） |

### 1行（row）のフィールドと出力マッピング

| API フィールド | 出力キー | 意味（ご要望の項目） |
|----------------|----------|---------------------|
| `rank`          | `rank`       | **PR順位** |
| `deltaPosition` | `change`     | **可変した数（順位の変動）** |
| `displayName`   | `playerName` | **プレイヤー名** |
| `score`         | `prRating`   | **PRレーティング** |
| （リクエストの region） | `region` | **リージョン** |

> 参考: row にはこのほか `peakScore`（最高レーティング）, `deltaScore`（レーティング変動）,
> `country`（国コード）, `id`（アカウントID）も含まれます。

### 出力 JSON の例（`sample_output.json` に実データを同梱）

```json
[
  { "rank": 1, "change": 2,  "playerName": "big tryonа",     "prRating": 39499, "region": "NAC" },
  { "rank": 2, "change": 2,  "playerName": "BIG Malibuca 7", "prRating": 39300, "region": "NAC" },
  { "rank": 3, "change": -2, "playerName": "AG Scroll 10ǃ",  "prRating": 39218, "region": "NAC" }
]
```

---

## 使い方

いずれも `[REGION] [MAX_PAGES]` を引数に取ります（省略時は `NAC` / 全ページ）。
結果は標準出力と `power_rankings_{REGION}.json` の両方へ出力します。

```bash
# Python (追加ライブラリ不要)
python fetch_power_rankings.py NAC 2      # NAC の先頭2ページ(50件)
python fetch_power_rankings.py EU         # EU の全ページ

# JavaScript (Node.js 18+ / グローバル fetch を使用)
node fetch_power_rankings.js NAC 2

# TypeScript (依存導入後)
npm install
npx tsx fetch_power_rankings.ts NAC 2
#   もしくは  npm run build:ts && node dist/fetch_power_rankings.js NAC 2

# Go
go run fetch_power_rankings.go NAC 2
```

---

## ⚠️ 注意: Cloudflare の bot 対策について

この `.data` エンドポイントは **Cloudflare Bot Management** の背後にあり、
スクリプトからのアクセスは HTTP **403（challenge）** で弾かれることがあります
（ブラウザの User-Agent を付けても、リクエストが続くと遮断されます）。

各実装には 403/429/5xx に対する **指数バックオフのリトライ** を入れていますが、
チャレンジが継続する場合は以下が有効です。

1. **時間を置く / IPを変える**（レート制限起因のことがある）。
2. **実ブラウザの `cf_clearance` Cookie を取得して `Cookie` ヘッダに付与**する。
3. **Chrome の TLS フィンガープリントを模倣するクライアント**を使う。
   - Python: [`curl_cffi`](https://github.com/lexiforest/curl_cffi)（`impersonate="chrome"`）や `cloudscraper`
   - Go: [`utls`](https://github.com/refraction-networking/utls)
4. **ヘッドレスブラウザ**（Playwright / Puppeteer）でページを開き、
   `.data` URL をブラウザコンテキスト内で `fetch` する（最も確実）。

> 本ツールの `decodeTurboStream()` によるパース処理は、実際に取得した本番データで
> 4言語すべて同一の正しい結果になることを検証済みです（`sample_output.json` はその実データ）。
> 上記403はコードの不具合ではなく、サイト側のアクセス制御によるものです。

---

## ファイル一覧

| ファイル | 内容 |
|----------|------|
| `fetch_power_rankings.py` | Python 実装 |
| `fetch_power_rankings.js` | JavaScript (Node.js) 実装 |
| `fetch_power_rankings.ts` | TypeScript 実装 |
| `fetch_power_rankings.go` | Go 実装 |
| `sample_output.json` | 実データによる出力サンプル（NAC 先頭25件） |
| `package.json` / `tsconfig.json` | JS/TS 実行用の設定 |
"# fnpowerranking" 

---

## クレジット

本プロジェクトのコードは **Claude Code** を使用して制作しました。