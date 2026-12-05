package app

import (
	"strings"

	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// ToggleDone は項目ごとに完了と未完了を切り替える（TUI の e。決定事項 21）。
func (a *App) ToggleDone(ids ...int64) (*Result, error) {
	return a.mutate(ids, func(it *model.Item) error {
		if it.Status == model.StatusDone {
			it.Status = model.StatusOpen
		} else {
			it.Status = model.StatusDone
		}
		return nil
	})
}

// ToggleStar は、1件でもスターがなければ全件に付け、全件に付いていれば全件から外す（TUI の s。決定事項 42）。
// どちらにするかは、ロックの中で読み直した最新の値で決める。
func (a *App) ToggleStar(ids ...int64) (*Result, error) {
	star := false
	check := func(db *store.DB) error {
		for _, id := range ids {
			if it := findItem(db, id); it != nil && !it.Star {
				star = true
			}
		}
		return nil
	}
	return a.mutateDB(ids, check, func(it *model.Item) error {
		it.Star = star
		return nil
	})
}

// StepPriority は項目ごとに優先度を1段上げる（up）か下げる。
// 低い順に なし→3→2→1 で、端ではそれ以上動かない（TUI の + / -。決定事項 37）。
func (a *App) StepPriority(up bool, ids ...int64) (*Result, error) {
	order := []int{0, 3, 2, 1}
	return a.mutate(ids, func(it *model.Item) error {
		i := max(0, indexOf(order, it.Priority))
		if up {
			i = min(i+1, len(order)-1)
		} else {
			i = max(i-1, 0)
		}
		it.Priority = order[i]
		return nil
	})
}

func indexOf(vs []int, v int) int {
	for i, x := range vs {
		if x == v {
			return i
		}
	}
	return -1
}

// MatchQuery は query が項目のタイトル・本文・source に含まれるかを、大文字小文字を区別せずに返す。
// ls -q と TUI の検索で使う。空の query はすべてに一致する。
func MatchQuery(it *model.Item, query string) bool {
	return matches(it, strings.ToLower(query))
}
