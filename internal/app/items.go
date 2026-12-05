package app

import (
	"slices"
	"strings"
	"time"

	"github.com/takehikokodama/bibou/internal/due"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// AddParams は新規作成の内容。
type AddParams struct {
	Title    string
	Body     string
	Tags     []string // 指定した順に接頭辞を付ける
	Priority int
	Due      string // due.Parse が受け付ける書き方。空ならなし
	Source   string
	Star     bool
}

// EditParams はタイトル・本文の編集。nil のフィールドは変えない。
type EditParams struct {
	Title    *string
	Body     *string
	Tags     *[]string // 指定した順に置き換える。接頭辞は付けない
	Priority *int
	Due      *string // due.Parse が受け付ける書き方。空か none なら期限を外す
	Star     *bool
	Source   *string
}

func checkTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return inputf("タイトルを指定してください")
	}
	return nil
}

func checkPriority(p int) error {
	if p < 0 || p > 3 {
		return inputf("優先度は 0〜3 で指定してください（1=高、2=中、3=低、0=なし）: %d", p)
	}
	return nil
}

func parseDue(raw string, now time.Time) (string, error) {
	t, err := due.Parse(raw, now)
	if err != nil {
		return "", inputf("%s", err.Error())
	}
	return due.Format(t), nil
}

// checkTags は names がすべて登録済みかを確かめる。未登録のものがあれば、近い名前を候補として示す。
func checkTags(db *store.DB, names []string) error {
	registered := make([]string, len(db.Tags))
	for i, tg := range db.Tags {
		registered[i] = tg.Name
	}
	var msgs []string
	for _, n := range names {
		if slices.Contains(registered, n) {
			continue
		}
		msg := n
		if c := model.Suggest(n, registered); len(c) > 0 {
			msg += "（候補: " + strings.Join(c, ", ") + "）"
		}
		msgs = append(msgs, msg)
	}
	if len(msgs) > 0 {
		return inputf("未登録のタグです: %s", strings.Join(msgs, "、"))
	}
	return nil
}

func findTag(db *store.DB, name string) *model.Tag {
	for _, tg := range db.Tags {
		if tg.Name == name {
			return tg
		}
	}
	return nil
}

// Add は項目を新規作成する。タグに接頭辞があれば、指定した順にタイトルの先頭に付ける。
func (a *App) Add(p AddParams) (*Result, error) {
	if err := checkTitle(p.Title); err != nil {
		return nil, err
	}
	if err := checkPriority(p.Priority); err != nil {
		return nil, err
	}
	now := a.Now()
	dueDate := ""
	if p.Due != "" {
		var err error
		if dueDate, err = parseDue(p.Due, now); err != nil {
			return nil, err
		}
	}
	tags := dedupe(p.Tags)

	res := &Result{Undo: &Undo{}}
	err := a.update(func(db *store.DB) error {
		if err := checkTags(db, tags); err != nil {
			return err
		}
		var prefixes []string
		for _, n := range tags {
			prefixes = append(prefixes, findTag(db, n).Prefix)
		}
		it := &model.Item{
			ID:       db.NextID(),
			Title:    model.ApplyPrefix(p.Title, prefixes, now),
			Body:     p.Body,
			Tags:     tags,
			Priority: p.Priority,
			Status:   model.StatusOpen,
			Star:     p.Star,
			Due:      dueDate,
			Created:  now,
			Updated:  now,
			Source:   p.Source,
		}
		db.Items = append(db.Items, it)
		res.Items = []*model.Item{it}
		res.Undo.created = []int64{it.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// Edit はタイトルと本文を編集する。接頭辞は付けない。
func (a *App) Edit(id int64, p EditParams) (*Result, error) {
	if p.Title != nil {
		if err := checkTitle(*p.Title); err != nil {
			return nil, err
		}
	}
	if p.Priority != nil {
		if err := checkPriority(*p.Priority); err != nil {
			return nil, err
		}
	}
	dueDate := ""
	if p.Due != nil && *p.Due != "" && *p.Due != "none" {
		var err error
		if dueDate, err = parseDue(*p.Due, a.Now()); err != nil {
			return nil, err
		}
	}
	var tags []string
	var check func(db *store.DB) error
	if p.Tags != nil {
		tags = dedupe(*p.Tags)
		// タグの検証には最新のタグ定義が必要なので、ロックの中で確かめる。
		check = func(db *store.DB) error { return checkTags(db, tags) }
	}
	return a.mutateDB([]int64{id}, check, func(it *model.Item) error {
		if p.Title != nil {
			it.Title = *p.Title
		}
		if p.Body != nil {
			it.Body = *p.Body
		}
		if p.Tags != nil {
			it.Tags = tags
		}
		if p.Priority != nil {
			it.Priority = *p.Priority
		}
		if p.Due != nil {
			it.Due = dueDate
		}
		if p.Star != nil {
			it.Star = *p.Star
		}
		if p.Source != nil {
			it.Source = *p.Source
		}
		return nil
	})
}

func (a *App) setStatus(status string, ids []int64) (*Result, error) {
	return a.mutate(ids, func(it *model.Item) error {
		it.Status = status
		return nil
	})
}

// Done は項目を完了にする。
func (a *App) Done(ids ...int64) (*Result, error) { return a.setStatus(model.StatusDone, ids) }

// Reopen は項目を未完了に戻す。
func (a *App) Reopen(ids ...int64) (*Result, error) { return a.setStatus(model.StatusOpen, ids) }

// SetPriority は優先度を設定する（0は「なし」）。
func (a *App) SetPriority(p int, ids ...int64) (*Result, error) {
	if err := checkPriority(p); err != nil {
		return nil, err
	}
	return a.mutate(ids, func(it *model.Item) error {
		it.Priority = p
		return nil
	})
}

// SetDue は期限を設定する。raw が "none" なら期限を外す。
func (a *App) SetDue(raw string, ids ...int64) (*Result, error) {
	d := ""
	if raw != "none" {
		var err error
		if d, err = parseDue(raw, a.Now()); err != nil {
			return nil, err
		}
	}
	return a.mutate(ids, func(it *model.Item) error {
		it.Due = d
		return nil
	})
}

func (a *App) setStar(v bool, ids []int64) (*Result, error) {
	return a.mutate(ids, func(it *model.Item) error {
		it.Star = v
		return nil
	})
}

// Star はスターを付ける。
func (a *App) Star(ids ...int64) (*Result, error) { return a.setStar(true, ids) }

// Unstar はスターを外す。
func (a *App) Unstar(ids ...int64) (*Result, error) { return a.setStar(false, ids) }

// Label はタグを付け外しする。接頭辞は付けない。付けるタグも外すタグも登録済みでなければならない。
func (a *App) Label(add, remove []string, ids ...int64) (*Result, error) {
	if len(add) == 0 && len(remove) == 0 {
		return nil, inputf("付け外しするタグを指定してください（+タグ で付ける、-タグ で外す）")
	}
	for _, n := range add {
		if slices.Contains(remove, n) {
			return nil, inputf("同じタグを付けて外すことはできません: %s", n)
		}
	}
	// タグの検証には最新のタグ定義が必要なので、ロックの中で確かめる。
	check := func(db *store.DB) error {
		return checkTags(db, append(slices.Clone(add), remove...))
	}
	return a.mutateDB(ids, check, func(it *model.Item) error {
		tags := slices.DeleteFunc(slices.Clone(it.Tags), func(t string) bool { return slices.Contains(remove, t) })
		for _, n := range add {
			if !slices.Contains(tags, n) {
				tags = append(tags, n)
			}
		}
		it.Tags = tags
		return nil
	})
}

// Remove は削除の印を付ける。status はそのまま残す。すでに付いていれば何もしない。
func (a *App) Remove(ids ...int64) (*Result, error) {
	now := a.Now()
	return a.mutate(ids, func(it *model.Item) error {
		if it.DeletedAt == nil {
			it.DeletedAt = &now
		}
		return nil
	})
}

// Restore は削除の印を外す。削除前の status に戻る。
func (a *App) Restore(ids ...int64) (*Result, error) {
	return a.mutate(ids, func(it *model.Item) error {
		it.DeletedAt = nil
		return nil
	})
}

// Get は項目を1件返す。削除済みの項目も返す。
func (a *App) Get(id int64) (*model.Item, error) {
	db, err := a.load()
	if err != nil {
		return nil, err
	}
	it := findItem(db, id)
	if it == nil {
		return nil, notFound(id)
	}
	return it, nil
}
