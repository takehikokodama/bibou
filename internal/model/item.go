package model

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"
)

const (
	StatusOpen = "open"
	StatusDone = "done"
)

// Item は items.jsonl の1行にあたる項目。
type Item struct {
	ID        int64
	Title     string
	Body      string
	Tags      []string
	Priority  int    // 1=高、2=中、3=低、0=なし
	Status    string // StatusOpen または StatusDone
	Star      bool
	Due       string // YYYY-MM-DD。空ならなし
	Created   time.Time
	Updated   time.Time
	DeletedAt *time.Time // nil なら削除されていない
	Source    string

	// 知らないフィールド。書き戻すときにそのまま残す。
	extra map[string]jsontext.Value
	// 読み込んだときの行と値。変更がなければ、書き戻すときにこの行をそのまま使う。
	line   []byte
	orig   itemSnapshot
	loaded bool
}

// Deleted は削除の印が付いているかを返す。
func (it *Item) Deleted() bool { return it.DeletedAt != nil }

// Tag は tags.jsonl の1行にあたるタグの定義。
type Tag struct {
	Name        string
	Description string
	Color       string
	Prefix      string
	Order       int // ホームなどでの並び（1から）。0 は並びを決めていない（名前順で後ろ）。決定事項 63

	extra map[string]jsontext.Value
}

// itemJSON は items.jsonl の1行の形。フィールドの順番が書き出す順番になる。
// 知らないフィールドは Extra に入り、書き出すときは既知のフィールドの後にキーの名前順で並ぶ。
type itemJSON struct {
	ID        int64                     `json:"id"`
	Title     string                    `json:"title"`
	Body      string                    `json:"body"`
	Tags      []string                  `json:"tags"`
	Priority  int                       `json:"priority"`
	Status    *string                   `json:"status"`
	Star      bool                      `json:"star"`
	Due       *string                   `json:"due"`
	Created   string                    `json:"created"`
	Updated   string                    `json:"updated"`
	DeletedAt *string                   `json:"deleted_at"`
	Source    string                    `json:"source"`
	Extra     map[string]jsontext.Value `json:",embed"`
}

type tagJSON struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Color       string                    `json:"color"`
	Prefix      string                    `json:"prefix"`
	Order       int                       `json:"order,omitzero"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

var (
	// 読むとき：手で編集された行でも読めるものは読む（同じキーが2回あれば後のもの、不正な UTF-8 は U+FFFD）。
	decodeOpts = jsonv2.JoinOptions(jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	// 書くとき：知らないフィールドはキーの名前順。< > & はエスケープしない（v2 の既定）。
	encodeOpts = jsonv2.JoinOptions(jsonv2.Deterministic(true), jsontext.AllowInvalidUTF8(true))
)

func formatTime(t time.Time) string { return t.Format(time.RFC3339) }

func (it *Item) toJSON() *itemJSON {
	j := &itemJSON{
		ID: it.ID, Title: it.Title, Body: it.Body, Tags: it.Tags,
		Priority: it.Priority, Status: &it.Status, Star: it.Star,
		Created: formatTime(it.Created), Updated: formatTime(it.Updated), Source: it.Source,
		Extra: it.extra,
	}
	if j.Tags == nil {
		j.Tags = []string{}
	}
	if it.Due != "" {
		j.Due = &it.Due
	}
	if it.DeletedAt != nil {
		s := formatTime(*it.DeletedAt)
		j.DeletedAt = &s
	}
	return j
}

func (tg *Tag) toJSON() *tagJSON {
	return &tagJSON{Name: tg.Name, Description: tg.Description, Color: tg.Color, Prefix: tg.Prefix, Order: tg.Order, Extra: tg.extra}
}

// MarshalJSON は encoding/json から使うためのもの。中身は Encode と同じ。
func (it Item) MarshalJSON() ([]byte, error) { return Encode(&it) }

func (tg Tag) MarshalJSON() ([]byte, error) { return Encode(&tg) }

// UnmarshalJSON は既知のフィールドを読み、知らないフィールドは extra に残す。
// ないフィールドは既定値（status は open）にする。
func (it *Item) UnmarshalJSON(data []byte) error {
	return it.DecodeLine(bytes.Clone(data))
}

// DecodeLine は UnmarshalJSON と同じだが、line をコピーせずに保持する。
// 呼び出し側は、この後 line を書き換えてはいけない（ファイル全体を読んだバッファを共有して、コピーを省くため）。
func (it *Item) DecodeLine(data []byte) error {
	var j itemJSON
	if err := jsonv2.Unmarshal(data, &j, decodeOpts); err != nil {
		return decodeError(err)
	}
	*it = Item{
		ID: j.ID, Title: j.Title, Body: j.Body, Tags: j.Tags, Priority: j.Priority,
		Status: StatusOpen, Star: j.Star, Source: j.Source, extra: j.Extra,
	}
	if it.ID <= 0 {
		return errors.New("id がないか、正の整数ではありません")
	}
	if j.Status != nil && *j.Status != "" {
		if *j.Status != StatusOpen && *j.Status != StatusDone {
			return fmt.Errorf("status が不正です: %q", *j.Status)
		}
		it.Status = *j.Status
	}
	if j.Due != nil {
		it.Due = *j.Due
	}
	var err error
	if it.Created, err = parseTime("created", j.Created); err != nil {
		return err
	}
	if it.Updated, err = parseTime("updated", j.Updated); err != nil {
		return err
	}
	if j.DeletedAt != nil {
		t, err := parseTime("deleted_at", *j.DeletedAt)
		if err != nil {
			return err
		}
		it.DeletedAt = &t
	}
	it.line = data
	it.orig, it.loaded = it.takeSnapshot(), true
	return nil
}

func (tg *Tag) UnmarshalJSON(data []byte) error {
	var j tagJSON
	if err := jsonv2.Unmarshal(data, &j, decodeOpts); err != nil {
		return decodeError(err)
	}
	*tg = Tag{Name: j.Name, Description: j.Description, Color: j.Color, Prefix: j.Prefix, Order: max(0, j.Order), extra: j.Extra}
	if !ValidTagName(tg.Name) {
		return fmt.Errorf("タグ名が不正です: %q", tg.Name)
	}
	return nil
}

func decodeError(err error) error {
	var se *jsonv2.SemanticError
	if errors.As(err, &se) && se.JSONPointer != "" {
		return fmt.Errorf("%s が不正です: %v", se.JSONPointer.LastToken(), err)
	}
	return fmt.Errorf("JSONとして読めません: %v", err)
}

func parseTime(key, s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s が日時として読めません: %q", key, s)
	}
	return t, nil
}

// Encode は v を1行のJSONにする（末尾の改行なし）。< > & はエスケープしない。
func Encode(v any) ([]byte, error) {
	switch t := v.(type) {
	case *Item:
		v = t.toJSON()
	case *Tag:
		v = t.toJSON()
	}
	return jsonv2.Marshal(v, encodeOpts)
}

// itemSnapshot は読み込んだときのフィールドの値。
type itemSnapshot struct {
	id                               int64
	title, body, status, due, source string
	tags                             []string
	priority                         int
	star                             bool
	created, updated                 time.Time
	deletedAt                        *time.Time
}

func (it *Item) takeSnapshot() itemSnapshot {
	s := itemSnapshot{
		id: it.ID, title: it.Title, body: it.Body, status: it.Status, due: it.Due, source: it.Source,
		tags: slices.Clone(it.Tags), priority: it.Priority, star: it.Star,
		created: it.Created, updated: it.Updated,
	}
	if it.DeletedAt != nil {
		t := *it.DeletedAt
		s.deletedAt = &t
	}
	return s
}

// Modified は読み込んだときから値が変わったかを返す。読み込んでいない（新しく作った）項目は true。
func (it *Item) Modified() bool {
	if !it.loaded {
		return true
	}
	o := &it.orig
	sameDeleted := (o.deletedAt == nil) == (it.DeletedAt == nil) &&
		(o.deletedAt == nil || o.deletedAt.Equal(*it.DeletedAt))
	return !(o.id == it.ID && o.title == it.Title && o.body == it.Body && o.status == it.Status &&
		o.due == it.Due && o.source == it.Source && slices.Equal(o.tags, it.Tags) &&
		o.priority == it.Priority && o.star == it.Star &&
		o.created.Equal(it.Created) && o.updated.Equal(it.Updated) && sameDeleted)
}

// UnchangedLine は変更がなければ読み込んだときの行を返し、変更があれば nil を返す。
func (it *Item) UnchangedLine() []byte {
	if it.line == nil || it.Modified() {
		return nil
	}
	return it.line
}

// parallelThreshold 件以上なら、書き出しを複数の goroutine に分ける。
const parallelThreshold = 512

// EncodeItems は項目を1件1行で書き出す（各行の末尾に改行）。件数が多ければ並列に処理する。順番は items のまま。
func EncodeItems(items []*Item) ([]byte, error) {
	lines := make([][]byte, len(items))
	errs := make([]error, len(items))
	encodeRange := func(lo, hi int) {
		for i := lo; i < hi; i++ {
			lines[i], errs[i] = Encode(items[i])
		}
	}
	if workers := runtime.GOMAXPROCS(0); len(items) >= parallelThreshold && workers > 1 {
		var wg sync.WaitGroup
		chunk := (len(items) + workers - 1) / workers
		for lo := 0; lo < len(items); lo += chunk {
			wg.Go(func() { encodeRange(lo, min(lo+chunk, len(items))) })
		}
		wg.Wait()
	} else {
		encodeRange(0, len(items))
	}
	size := 0
	for i, b := range lines {
		if errs[i] != nil {
			return nil, errs[i]
		}
		size += len(b) + 1
	}
	buf := make([]byte, 0, size)
	for _, b := range lines {
		buf = append(append(buf, b...), '\n')
	}
	return buf, nil
}
