// Package app は項目とタグの操作（ロジック層）。CLI と TUI の両方から使う。
//
// 書き込みを伴う操作は store.Update の中で行い、1つでも不正な入力があれば何も書き込まない。
// エラーは、入力の誤り（IsInput）とファイル操作の失敗（store.IsIO）に分かれる。
package app

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// App はロジック層の入り口。
type App struct {
	store *store.Store
	// Now は現在時刻を返す。テストでは固定の時刻に差し替える。
	Now func() time.Time
	// Warn は読めない行があったときに呼ばれる。nil なら何もしない。
	Warn func(store.Warning)
}

func New(s *store.Store) *App {
	return &App{store: s, Now: time.Now}
}

// InputError は入力の誤り（存在しないid、未登録のタグなど）を表す。
type InputError struct{ msg string }

func (e *InputError) Error() string { return e.msg }

func inputf(format string, args ...any) error {
	return &InputError{msg: fmt.Sprintf(format, args...)}
}

// IsInput は err が入力の誤りかを返す。
func IsInput(err error) bool {
	var e *InputError
	var ie *ImportError
	return errors.As(err, &e) || errors.As(err, &ie)
}

// Result は項目を変更する操作の結果。
type Result struct {
	Items []*model.Item // 操作の対象になった項目（指定した順）
	Undo  *Undo         // この操作を元に戻すための情報
}

func (a *App) warn(db *store.DB) {
	if a.Warn == nil || db == nil {
		return
	}
	for _, w := range db.Warnings {
		a.Warn(w)
	}
}

// load は読み取りだけの操作のために読み込む。ファイルが前回から変わっていなければ前回の結果を使う。
// 返した DB の項目やタグを書き換えてはいけない。
func (a *App) load() (*store.DB, error) {
	db, err := a.store.LoadShared()
	if err != nil {
		return nil, err
	}
	a.warn(db)
	return db, nil
}

func (a *App) update(fn func(*store.DB) error) error {
	db, err := a.store.Update(fn)
	if err != nil {
		return err
	}
	a.warn(db)
	return nil
}

func findItem(db *store.DB, id int64) *model.Item {
	for _, it := range db.Items {
		if it.ID == id {
			return it
		}
	}
	return nil
}

func notFound(id int64) error { return inputf("id %d の項目はありません", id) }

// mutate は ids の項目それぞれに f を適用する。
// 1つでも存在しない id があるか f がエラーを返せば、何も書き込まない。
// 変わった項目だけ updated を更新し、元に戻すための情報を記録する。
func (a *App) mutate(ids []int64, f func(it *model.Item) error) (*Result, error) {
	return a.mutateDB(ids, nil, f)
}

// mutateDB は mutate と同じ。check があれば、ロックの中で読み直した db を使って最初に検証する。
func (a *App) mutateDB(ids []int64, check func(db *store.DB) error, f func(it *model.Item) error) (*Result, error) {
	if len(ids) == 0 {
		return nil, inputf("id を指定してください")
	}
	ids = dedupe(ids)
	res := &Result{Undo: &Undo{}}
	err := a.update(func(db *store.DB) error {
		if check != nil {
			if err := check(db); err != nil {
				return err
			}
		}
		items := make([]*model.Item, len(ids))
		for i, id := range ids {
			if items[i] = findItem(db, id); items[i] == nil {
				return notFound(id)
			}
		}
		now := a.Now()
		for _, it := range items {
			before := snapshot(it)
			if err := f(it); err != nil {
				return err
			}
			if !sameFields(&before, it) {
				it.Updated = now
				res.Undo.changes = append(res.Undo.changes, change{id: it.ID, before: before, after: snapshot(it)})
			}
		}
		res.Items = items
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func dedupe[T comparable](vs []T) []T {
	seen := make(map[T]bool, len(vs))
	out := make([]T, 0, len(vs))
	for _, v := range vs {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// ---- 元に戻す ----

// Undo は操作を元に戻すための情報。操作で変わったフィールドとその前後の値を持つ。
type Undo struct {
	changes    []change
	created    []int64     // 新規作成した項目。戻すときは削除の印を付ける（idは再利用しないため）
	tagChanges []tagChange // タグの並び（order）の変更
}

// tagChange はタグの order の変更。戻すときは、order が after のままのタグだけ before に戻す。
type tagChange struct {
	name          string
	before, after int
}

type change struct {
	id            int64
	before, after model.Item
}

// Undo は u の操作を元に戻す。戻すのは操作で変わったフィールドだけで、
// その後にほかのプロセスが変えたフィールドはそのまま残す。
// 結果の Undo を使うと、元に戻した操作をやり直せる。
func (a *App) Undo(u *Undo) (*Result, error) {
	if u.Empty() {
		return &Result{Undo: &Undo{}}, nil
	}
	res := &Result{Undo: &Undo{}}
	err := a.update(func(db *store.DB) error {
		now := a.Now()
		apply := func(it *model.Item, restore func(it *model.Item)) {
			before := snapshot(it)
			restore(it)
			if !sameFields(&before, it) {
				it.Updated = now
				res.Undo.changes = append(res.Undo.changes, change{id: it.ID, before: before, after: snapshot(it)})
			}
			res.Items = append(res.Items, it)
		}
		for _, c := range u.changes {
			it := findItem(db, c.id)
			if it == nil {
				return notFound(c.id)
			}
			apply(it, func(it *model.Item) { restoreFields(it, &c.before, &c.after) })
		}
		for _, id := range u.created {
			it := findItem(db, id)
			if it == nil {
				return notFound(id)
			}
			apply(it, func(it *model.Item) {
				if it.DeletedAt == nil {
					it.DeletedAt = &now
				}
			})
		}
		// タグの並び。その後に消されたタグや、ほかで並びが変わったタグはそのままにする
		for _, c := range u.tagChanges {
			if tg := findTag(db, c.name); tg != nil && tg.Order == c.after {
				tg.Order = c.before
				res.Undo.tagChanges = append(res.Undo.tagChanges, tagChange{name: c.name, before: c.after, after: c.before})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// snapshot は項目のフィールドを複製する（スライスとポインタも複製する）。
func snapshot(it *model.Item) model.Item {
	c := *it
	c.Tags = slices.Clone(it.Tags)
	if it.DeletedAt != nil {
		t := *it.DeletedAt
		c.DeletedAt = &t
	}
	return c
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// sameFields は利用者が変更できるフィールドが同じかを返す（updated は比べない）。
func sameFields(a, b *model.Item) bool {
	return a.Title == b.Title && a.Body == b.Body && slices.Equal(a.Tags, b.Tags) &&
		a.Priority == b.Priority && a.Status == b.Status && a.Star == b.Star &&
		a.Due == b.Due && sameTime(a.DeletedAt, b.DeletedAt) && a.Source == b.Source
}

// restoreFields は before と after で違うフィールドだけを before の値に戻す。
func restoreFields(it, before, after *model.Item) {
	if before.Title != after.Title {
		it.Title = before.Title
	}
	if before.Body != after.Body {
		it.Body = before.Body
	}
	if !slices.Equal(before.Tags, after.Tags) {
		it.Tags = slices.Clone(before.Tags)
	}
	if before.Priority != after.Priority {
		it.Priority = before.Priority
	}
	if before.Status != after.Status {
		it.Status = before.Status
	}
	if before.Star != after.Star {
		it.Star = before.Star
	}
	if before.Due != after.Due {
		it.Due = before.Due
	}
	if !sameTime(before.DeletedAt, after.DeletedAt) {
		it.DeletedAt = nil
		if before.DeletedAt != nil {
			t := *before.DeletedAt
			it.DeletedAt = &t
		}
	}
	if before.Source != after.Source {
		it.Source = before.Source
	}
}

// Empty は戻すものがない（操作で何も変わらなかった）かを返す。
func (u *Undo) Empty() bool {
	return u == nil || len(u.changes) == 0 && len(u.created) == 0 && len(u.tagChanges) == 0
}
