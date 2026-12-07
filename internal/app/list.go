package app

import (
	"slices"
	"strings"

	"github.com/takehikokodama/bibou/internal/due"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// ListParams は一覧の絞り込みと並び順。空の値は既定を使う。
type ListParams struct {
	Status  string // open（既定）/ done / deleted / all。deleted 以外は削除済みを含めない
	Tag     string // 登録済みのタグ名
	NoTag   bool   // タグが1つも付いていないものだけ（TUI のホームの「タグなし」）。Tag とは同時に使えない
	Query   string // タイトル・本文・source を大文字小文字を区別せずに部分一致で探す
	Due     string // today / week（期限切れ＋今日〜6日後）/ overdue
	Star    bool   // スター付きだけ
	Sort    string // pri（既定）/ due / created / title
	Reverse bool
}

var (
	statuses  = []string{"open", "done", "deleted", "all"}
	dueRanges = []string{"today", "week", "overdue"}
	// SortKeys は並び順の種類。TUI の S で切り替える順でもある。
	SortKeys = []string{"pri", "due", "created", "title"}
)

func checkChoice(what, v string, choices []string) error {
	if v != "" && !slices.Contains(choices, v) {
		return inputf("%sの指定が不正です: %s（%s のどれか）", what, v, strings.Join(choices, " / "))
	}
	return nil
}

// List は条件に合う項目を並べて返す。
func (a *App) List(p ListParams) ([]*model.Item, error) {
	items, _, err := a.ListWithTags(p)
	return items, err
}

// ListWithTags は List と同じ一覧に加えて、登録済みのタグの定義を名前順に返す。読み込みは1回で済む（TUI で使う）。
func (a *App) ListWithTags(p ListParams) ([]*model.Item, []*model.Tag, error) {
	items, db, err := a.list(p)
	if err != nil {
		return nil, nil, err
	}
	tags := slices.Clone(db.Tags)
	slices.SortFunc(tags, func(x, y *model.Tag) int { return strings.Compare(x.Name, y.Name) })
	return items, tags, nil
}

func (a *App) list(p ListParams) ([]*model.Item, *store.DB, error) {
	if err := checkChoice("status ", p.Status, statuses); err != nil {
		return nil, nil, err
	}
	if err := checkChoice("期限の範囲", p.Due, dueRanges); err != nil {
		return nil, nil, err
	}
	if err := checkChoice("並び順", p.Sort, SortKeys); err != nil {
		return nil, nil, err
	}
	if p.NoTag && p.Tag != "" {
		return nil, nil, inputf("タグでの絞り込みと「タグなし」は同時に指定できません")
	}
	db, err := a.load()
	if err != nil {
		return nil, nil, err
	}
	if p.Tag != "" {
		if err := checkTags(db, []string{p.Tag}); err != nil {
			return nil, nil, err
		}
	}

	today := a.Now()
	todayStr := due.Format(today)
	weekEnd := due.Format(today.AddDate(0, 0, 6))
	query := strings.ToLower(p.Query)

	out := []*model.Item{}
	for _, it := range db.Items {
		switch p.Status {
		case "", "open":
			if it.Deleted() || it.Status != model.StatusOpen {
				continue
			}
		case "done":
			if it.Deleted() || it.Status != model.StatusDone {
				continue
			}
		case "deleted":
			if !it.Deleted() {
				continue
			}
		case "all":
			if it.Deleted() {
				continue
			}
		}
		if p.Tag != "" && !slices.Contains(it.Tags, p.Tag) {
			continue
		}
		if p.NoTag && len(it.Tags) > 0 {
			continue
		}
		if p.Star && !it.Star {
			continue
		}
		if p.Due != "" {
			if it.Due == "" {
				continue
			}
			switch p.Due {
			case "today":
				if it.Due != todayStr {
					continue
				}
			case "overdue":
				if it.Due >= todayStr {
					continue
				}
			case "week":
				if it.Due > weekEnd {
					continue
				}
			}
		}
		if query != "" && !matches(it, query) {
			continue
		}
		out = append(out, it)
	}
	SortItems(out, p.Sort, p.Reverse)
	return out, db, nil
}

func matches(it *model.Item, lowerQuery string) bool {
	return strings.Contains(strings.ToLower(it.Title), lowerQuery) ||
		strings.Contains(strings.ToLower(it.Body), lowerQuery) ||
		strings.Contains(strings.ToLower(it.Source), lowerQuery)
}

// SortItems は key（pri / due / created / title、空なら pri）で並べる。
// 同じ値のものは既定の順（優先度→期限）、最後に id の降順（新しい順。決定事項 55）で並べる。reverse なら全体を逆にする。
func SortItems(items []*model.Item, key string, reverse bool) {
	if key == "" {
		key = "pri"
	}
	keys := []string{key}
	for _, k := range []string{"pri", "due"} {
		if k != key {
			keys = append(keys, k)
		}
	}
	slices.SortStableFunc(items, func(x, y *model.Item) int {
		for _, k := range keys {
			if c := compareBy(k, x, y); c != 0 {
				return c
			}
		}
		return cmpInt(y.ID, x.ID)
	})
	if reverse {
		slices.Reverse(items)
	}
}

func compareBy(key string, x, y *model.Item) int {
	switch key {
	case "pri":
		return cmpInt(priorityRank(x.Priority), priorityRank(y.Priority))
	case "due":
		// 期限なしは最後
		switch {
		case x.Due == y.Due:
			return 0
		case x.Due == "":
			return 1
		case y.Due == "":
			return -1
		}
		return strings.Compare(x.Due, y.Due)
	case "created":
		return x.Created.Compare(y.Created)
	case "title":
		return strings.Compare(x.Title, y.Title)
	}
	return 0
}

// priorityRank は 1→2→3→0（なし）の順になるようにする。
func priorityRank(p int) int {
	if p == 0 {
		return 4
	}
	return p
}

func cmpInt[T int | int64](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
