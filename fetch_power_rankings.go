// Fortnite Power Rankings 順位表を公式サイトの内部APIから取得して JSON 出力する。(Go)
//
// ■ 特定したAPI
//     GET https://www.fortnite.com/competitive/power-rankings.data?region={REGION}&page={PAGE}
//
//   - fortnite.com/competitive/power-rankings は React Router v7 製アプリで、
//     順位表の描画に上記「.data」ローダーエンドポイントを使用している。
//   - レスポンスは React Router の turbo-stream 形式
//     (インデックス参照を多用したフラットな JSON 配列)。
//   - 主なフィールド:
//       leaderboardRows / leaderboardTotalPages / leaderboardCurrentPage
//       各 row: rank(PR順位) / deltaPosition(順位変動) / displayName(プレイヤー名) /
//               score(PRレーティング) / peakScore / deltaScore / country / id
//   - region は NAC / EU / BR / ASIA / ME / OCE などを指定。
//
// 使い方:
//     go run fetch_power_rankings.go [REGION] [MAX_PAGES]
//     例) go run fetch_power_rankings.go NAC 2
//         go run fetch_power_rankings.go EU        // 全ページ取得
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const base = "https://www.fortnite.com/competitive/power-rankings.data"

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// RankingOut は出力する 5 項目。
type RankingOut struct {
	Rank       interface{} `json:"rank"`       // PR順位
	Change     interface{} `json:"change"`     // 可変した数(順位変動)
	PlayerName interface{} `json:"playerName"` // プレイヤー名
	PRRating   interface{} `json:"prRating"`   // PRレーティング
	Region     string      `json:"region"`     // リージョン
}

// decodeTurboStream は turbo-stream のフラット配列をオブジェクトグラフへ復元する。
func decodeTurboStream(text string) interface{} {
	line := strings.SplitN(text, "\n", 2)[0]
	var flat []interface{}
	if err := json.Unmarshal([]byte(line), &flat); err != nil {
		panic(err)
	}
	memo := map[int]interface{}{}

	var dec func(idx int) interface{}
	dec = func(idx int) interface{} {
		if idx < 0 { // undefined / hole / ±Inf / NaN などの特殊値
			return nil
		}
		if v, ok := memo[idx]; ok {
			return v
		}
		var out interface{}
		switch v := flat[idx].(type) {
		case []interface{}: // 配列要素は参照インデックス
			arr := make([]interface{}, len(v))
			for i, ref := range v {
				arr[i] = dec(int(ref.(float64)))
			}
			out = arr
		case map[string]interface{}: // キーは "_<index>"、値も参照インデックス
			m := map[string]interface{}{}
			for k, ref := range v {
				ki, _ := strconv.Atoi(strings.TrimPrefix(k, "_"))
				key := fmt.Sprintf("%v", dec(ki))
				m[key] = dec(int(ref.(float64)))
			}
			out = m
		default: // スカラー
			out = v
		}
		memo[idx] = out
		return out
	}
	return dec(0)
}

// findLeaderboard はデコード済みツリーから leaderboardRows を持つノードを探す。
func findLeaderboard(node interface{}) map[string]interface{} {
	switch v := node.(type) {
	case map[string]interface{}:
		if _, ok := v["leaderboardRows"]; ok {
			return v
		}
		for _, child := range v {
			if found := findLeaderboard(child); found != nil {
				return found
			}
		}
	case []interface{}:
		for _, child := range v {
			if found := findLeaderboard(child); found != nil {
				return found
			}
		}
	}
	return nil
}

func fetchPage(client *http.Client, region string, page int) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s?region=%s&page=%d", base, region, page)
	const retries = 3
	var lastErr error
	for attempt := 0; attempt < retries; attempt++ {
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "*/*")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(1500*(attempt+1)) * time.Millisecond)
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
			// 403/429/5xx は Cloudflare の bot 対策やレート制限の可能性。指数バックオフで再試行
			if resp.StatusCode == 403 || resp.StatusCode == 429 || resp.StatusCode >= 500 {
				time.Sleep(time.Duration(1500*(attempt+1)) * time.Millisecond)
				continue
			}
			return nil, lastErr
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		data := findLeaderboard(decodeTurboStream(string(body)))
		if data == nil {
			return nil, fmt.Errorf("leaderboardRows が見つかりませんでした")
		}
		return data, nil
	}
	return nil, lastErr
}

func fetchRankings(region string, maxPages int) ([]RankingOut, error) {
	client := &http.Client{Timeout: 30 * time.Second}

	first, err := fetchPage(client, region, 1)
	if err != nil {
		return nil, err
	}
	totalPages := 1
	if tp, ok := first["leaderboardTotalPages"].(float64); ok {
		totalPages = int(tp)
	}
	if maxPages > 0 && maxPages < totalPages {
		totalPages = maxPages
	}

	var rows []interface{}
	rows = append(rows, first["leaderboardRows"].([]interface{})...)
	for page := 2; page <= totalPages; page++ {
		fmt.Fprintf(os.Stderr, "fetching page %d/%d\r", page, totalPages)
		data, err := fetchPage(client, region, page)
		if err != nil {
			return nil, err
		}
		rows = append(rows, data["leaderboardRows"].([]interface{})...)
		time.Sleep(150 * time.Millisecond) // 過負荷を避けるための小休止
	}
	fmt.Fprintln(os.Stderr)

	out := make([]RankingOut, 0, len(rows))
	for _, r := range rows {
		row, _ := r.(map[string]interface{})
		out = append(out, RankingOut{
			Rank:       row["rank"],
			Change:     row["deltaPosition"],
			PlayerName: row["displayName"],
			PRRating:   row["score"],
			Region:     region,
		})
	}
	return out, nil
}

func main() {
	region := "NAC"
	if len(os.Args) > 1 {
		region = os.Args[1]
	}
	maxPages := 0
	if len(os.Args) > 2 {
		maxPages, _ = strconv.Atoi(os.Args[2])
	}

	data, err := fetchRankings(region, maxPages)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(data, "", "  ")
	fmt.Println(string(b))
	_ = os.WriteFile(fmt.Sprintf("power_rankings_%s.json", region), b, 0644)
}
