package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// TagParams はタグの説明・色・接頭辞。nil のフィールドは変えない（作成時は空）。
type TagParams struct {
	Description *string
	Color       *string
	Prefix      *string
}

// TagUsage はタグと、それを使っている項目の件数（削除済みを含む）。
type TagUsage struct {
	Tag   *model.Tag
	Count int
}

var colorNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

// validateColor は色名（bright- 付きを含む）か 0〜255 の番号だけを許す。空はなし。
func validateColor(c string) error {
	if c == "" {
		return nil
	}
	if n, err := strconv.Atoi(c); err == nil && n >= 0 && n <= 255 && c == strconv.Itoa(n) {
		return nil
	}
	if slices.Contains(colorNames, strings.TrimPrefix(c, "bright-")) {
		return nil
	}
	return inputf("色の指定が不正です: %s（0〜255 の番号、または %s。bright-red のように bright- も付けられる）",
		c, strings.Join(colorNames, " / "))
}

func checkTagParams(p TagParams) error {
	if p.Color != nil {
		if err := validateColor(*p.Color); err != nil {
			return err
		}
	}
	if p.Prefix != nil {
		if err := model.ValidatePrefixTemplate(*p.Prefix); err != nil {
			return inputf("%s", err.Error())
		}
	}
	return nil
}

func applyTagParams(tg *model.Tag, p TagParams) {
	if p.Description != nil {
		tg.Description = *p.Description
	}
	if p.Color != nil {
		tg.Color = *p.Color
	}
	if p.Prefix != nil {
		tg.Prefix = *p.Prefix
	}
}

// TagCreate はタグを登録する。
func (a *App) TagCreate(name string, p TagParams) (*model.Tag, error) {
	if name == "" {
		return nil, inputf("タグ名を指定してください")
	}
	if !model.ValidTagName(name) {
		return nil, inputf("タグ名が不正です: %s（英小文字・数字・ハイフンのみ。先頭は英小文字か数字）", name)
	}
	if err := checkTagParams(p); err != nil {
		return nil, err
	}
	tg := &model.Tag{Name: name}
	applyTagParams(tg, p)
	err := a.update(func(db *store.DB) error {
		if findTag(db, name) != nil {
			return inputf("タグ %s はすでに登録されています", name)
		}
		db.Tags = append(db.Tags, tg)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tg, nil
}

// TagEdit はタグの説明・色・接頭辞を変更する。
func (a *App) TagEdit(name string, p TagParams) (*model.Tag, error) {
	if err := checkTagParams(p); err != nil {
		return nil, err
	}
	var tg *model.Tag
	err := a.update(func(db *store.DB) error {
		if err := checkTags(db, []string{name}); err != nil {
			return err
		}
		tg = findTag(db, name)
		applyTagParams(tg, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tg, nil
}

// TagRemove はタグの登録を消し、消したタグを返す。削除済みを含め、使っている項目があれば消せない。
func (a *App) TagRemove(name string) (*model.Tag, error) {
	var removed *model.Tag
	err := a.update(func(db *store.DB) error {
		if err := checkTags(db, []string{name}); err != nil {
			return err
		}
		if n := countUsage(db, name); n > 0 {
			return inputf("タグ %s は %d 件の項目で使われているため消せません（削除済みの項目を含む）", name, n)
		}
		removed = findTag(db, name)
		db.Tags = slices.DeleteFunc(db.Tags, func(tg *model.Tag) bool { return tg.Name == name })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

func countUsage(db *store.DB, name string) int {
	n := 0
	for _, it := range db.Items {
		if slices.Contains(it.Tags, name) {
			n++
		}
	}
	return n
}

// Tags は登録済みのタグを名前順に、使用件数（削除済みを含む）とともに返す。
func (a *App) Tags() ([]TagUsage, error) {
	db, err := a.load()
	if err != nil {
		return nil, err
	}
	out := make([]TagUsage, 0, len(db.Tags))
	for _, tg := range db.Tags {
		out = append(out, TagUsage{Tag: tg, Count: countUsage(db, tg.Name)})
	}
	slices.SortFunc(out, func(x, y TagUsage) int { return strings.Compare(x.Tag.Name, y.Tag.Name) })
	return out, nil
}
