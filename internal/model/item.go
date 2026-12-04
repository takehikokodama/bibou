package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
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
	extra map[string]json.RawMessage
}

// Deleted は削除の印が付いているかを返す。
func (it *Item) Deleted() bool { return it.DeletedAt != nil }

// Tag は tags.jsonl の1行にあたるタグの定義。
type Tag struct {
	Name        string
	Description string
	Color       string
	Prefix      string

	extra map[string]json.RawMessage
}

// 書き出すときのフィールドの順番を決めるための型。
type itemJSON struct {
	ID        int64    `json:"id"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Tags      []string `json:"tags"`
	Priority  int      `json:"priority"`
	Status    string   `json:"status"`
	Star      bool     `json:"star"`
	Due       *string  `json:"due"`
	Created   string   `json:"created"`
	Updated   string   `json:"updated"`
	DeletedAt *string  `json:"deleted_at"`
	Source    string   `json:"source"`
}

type tagJSON struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Prefix      string `json:"prefix"`
}

func formatTime(t time.Time) string { return t.Format(time.RFC3339) }

// MarshalJSON は既知のフィールドを決まった順に、続けて知らないフィールドをキーの名前順に書く。
func (it Item) MarshalJSON() ([]byte, error) {
	j := itemJSON{
		ID: it.ID, Title: it.Title, Body: it.Body, Tags: it.Tags,
		Priority: it.Priority, Status: it.Status, Star: it.Star,
		Created: formatTime(it.Created), Updated: formatTime(it.Updated), Source: it.Source,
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
	return marshalWithExtra(j, it.extra)
}

func (tg Tag) MarshalJSON() ([]byte, error) {
	j := tagJSON{Name: tg.Name, Description: tg.Description, Color: tg.Color, Prefix: tg.Prefix}
	return marshalWithExtra(j, tg.extra)
}

func marshalWithExtra(v any, extra map[string]json.RawMessage) ([]byte, error) {
	b, err := Encode(v)
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 {
		return b, nil
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b = b[:len(b)-1] // 閉じ括弧を外す
	for _, k := range keys {
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		var vb bytes.Buffer
		if err := json.Compact(&vb, extra[k]); err != nil {
			return nil, err
		}
		b = append(b, ',')
		b = append(b, kb...)
		b = append(b, ':')
		b = append(b, vb.Bytes()...)
	}
	return append(b, '}'), nil
}

// UnmarshalJSON は既知のフィールドを読み、知らないフィールドは extra に残す。
// ないフィールドは既定値（status は open）にする。
func (it *Item) UnmarshalJSON(data []byte) error {
	m, err := decodeObject(data)
	if err != nil {
		return err
	}
	*it = Item{Status: StatusOpen}
	d := fieldDecoder{m: m}
	d.get("id", &it.ID)
	d.get("title", &it.Title)
	d.get("body", &it.Body)
	d.get("tags", &it.Tags)
	d.get("priority", &it.Priority)
	d.get("star", &it.Star)
	d.get("source", &it.Source)
	var status, due, created, updated, deletedAt *string
	d.get("status", &status)
	d.get("due", &due)
	d.get("created", &created)
	d.get("updated", &updated)
	d.get("deleted_at", &deletedAt)
	if d.err != nil {
		return d.err
	}

	if it.ID <= 0 {
		return errors.New("id がないか、正の整数ではありません")
	}
	if status != nil && *status != "" {
		if *status != StatusOpen && *status != StatusDone {
			return fmt.Errorf("status が不正です: %q", *status)
		}
		it.Status = *status
	}
	if due != nil {
		it.Due = *due
	}
	if it.Created, err = parseTime("created", created); err != nil {
		return err
	}
	if it.Updated, err = parseTime("updated", updated); err != nil {
		return err
	}
	if deletedAt != nil {
		t, err := parseTime("deleted_at", deletedAt)
		if err != nil {
			return err
		}
		it.DeletedAt = &t
	}
	it.extra = d.rest()
	return nil
}

func (tg *Tag) UnmarshalJSON(data []byte) error {
	m, err := decodeObject(data)
	if err != nil {
		return err
	}
	*tg = Tag{}
	d := fieldDecoder{m: m}
	d.get("name", &tg.Name)
	d.get("description", &tg.Description)
	d.get("color", &tg.Color)
	d.get("prefix", &tg.Prefix)
	if d.err != nil {
		return d.err
	}
	if !ValidTagName(tg.Name) {
		return fmt.Errorf("タグ名が不正です: %q", tg.Name)
	}
	tg.extra = d.rest()
	return nil
}

func decodeObject(data []byte) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("JSONオブジェクトではありません")
	}
	return m, nil
}

// fieldDecoder は既知のフィールドを1つずつ取り出し、残りを知らないフィールドとして返す。
type fieldDecoder struct {
	m   map[string]json.RawMessage
	err error
}

func (d *fieldDecoder) get(key string, dst any) {
	raw, ok := d.m[key]
	if !ok {
		return
	}
	delete(d.m, key)
	if d.err != nil {
		return
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		d.err = fmt.Errorf("%s が不正です: %w", key, err)
	}
}

func (d *fieldDecoder) rest() map[string]json.RawMessage {
	if len(d.m) == 0 {
		return nil
	}
	return d.m
}

func parseTime(key string, s *string) (time.Time, error) {
	if s == nil || *s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s が日時として読めません: %q", key, *s)
	}
	return t, nil
}

// Encode は v を1行のJSONにする（末尾の改行なし）。< > & はエスケープしない。
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
