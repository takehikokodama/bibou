// Package gen は性能の計測に使う架空のテストデータを作る。
// 名前や内容はすべて架空のもので、実在のプロジェクトや業務とは関係がない。
package gen

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

var tags = []*model.Tag{
	{Name: "work", Description: "仕事", Color: "blue"},
	{Name: "home", Description: "家のこと", Color: "green"},
	{Name: "meeting", Description: "会議・議事録", Color: "yellow", Prefix: "{date} "},
	{Name: "project-a", Description: "架空のプロジェクトA", Color: "magenta"},
	{Name: "project-b", Description: "架空のプロジェクトB", Color: "cyan"},
	{Name: "idea", Description: "思いつき", Color: "214"},
	{Name: "errand", Description: "用事", Color: "bright-red"},
}

var (
	verbs   = []string{"確認する", "まとめる", "送る", "調べる", "直す", "読む", "書く", "片付ける", "予約する", "見直す"}
	objects = []string{"見積もり", "資料", "議事録", "請求書", "設計メモ", "テスト計画", "週報", "発表スライド", "申込書", "手順書", "買い物リスト", "メールの返信"}
	phrases = []string{
		"前回の続きから進める。", "関係者に共有してから決める。", "期限の前日までに下書きを用意する。",
		"気になる点をメモしておく。", "急ぎではないが忘れないように。", "必要なら相談する。",
	}
)

// Write は dir に n 件の項目と、それが使うタグを書く。既存のデータがあれば上書きせずにエラーにする。
// 同じ seed なら同じ内容になる。
func Write(dir string, n int, now time.Time, seed int64) error {
	for _, name := range []string{store.ItemsFile, store.TagsFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return fmt.Errorf("%s がすでにあります。空のディレクトリを指定してください", filepath.Join(dir, name))
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	r := rand.New(rand.NewSource(seed))
	var buf bytes.Buffer
	for i := 1; i <= n; i++ {
		b, err := model.Encode(item(r, int64(i), n, now))
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(dir, store.ItemsFile), buf.Bytes(), 0o600); err != nil {
		return err
	}

	buf.Reset()
	for _, tg := range tags {
		b, err := model.Encode(tg)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return os.WriteFile(filepath.Join(dir, store.TagsFile), buf.Bytes(), 0o600)
}

func item(r *rand.Rand, id int64, n int, now time.Time) *model.Item {
	// 古いものから順に、およそ2年分に散らす
	created := now.Add(-time.Duration(n-int(id)+1) * 2 * time.Hour).Truncate(time.Second)
	it := &model.Item{
		ID:       id,
		Title:    objects[r.Intn(len(objects))] + "を" + verbs[r.Intn(len(verbs))],
		Priority: r.Intn(4),
		Status:   model.StatusOpen,
		Created:  created,
		Updated:  created,
	}
	if r.Intn(3) == 0 {
		it.Title = fmt.Sprintf("%s %s", created.Format("2006-01-02"), it.Title)
	}
	if r.Intn(2) == 0 {
		var b strings.Builder
		for j := r.Intn(6) + 1; j > 0; j-- {
			b.WriteString(phrases[r.Intn(len(phrases))])
			b.WriteString("\n")
		}
		it.Body = strings.TrimRight(b.String(), "\n")
	}
	for j := r.Intn(3); j > 0; j-- {
		name := tags[r.Intn(len(tags))].Name
		if !slices.Contains(it.Tags, name) {
			it.Tags = append(it.Tags, name)
		}
	}
	if r.Intn(2) == 0 {
		it.Due = now.AddDate(0, 0, r.Intn(120)-60).Format("2006-01-02")
	}
	if r.Intn(10) == 0 {
		it.Star = true
	}
	if r.Intn(10) < 3 {
		it.Status = model.StatusDone
		it.Updated = created.Add(time.Duration(r.Intn(72)) * time.Hour)
		if it.Updated.After(now) {
			it.Updated = now
		}
	}
	if r.Intn(20) == 0 {
		t := it.Updated
		it.DeletedAt = &t
	}
	if r.Intn(5) == 0 {
		it.Source = fmt.Sprintf("notes/mtg/%s.md", created.Format("0102"))
	}
	return it
}
