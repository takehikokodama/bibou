package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/takehikokodama/bibou/internal/due"
	"github.com/takehikokodama/bibou/internal/model"
	"github.com/takehikokodama/bibou/internal/store"
)

// LineError は import の入力の1行の誤り。
type LineError struct {
	Line int    // 1から数えた行番号
	Msg  string // 理由
}

// ImportError は import の入力に不正な行があったことを表す。入力の誤り（IsInput）として扱う。
type ImportError struct {
	Lines []LineError
}

func (e *ImportError) Error() string {
	return fmt.Sprintf("%d行が不正なため取り込みませんでした", len(e.Lines))
}

var (
	// 受け付けるフィールド
	importFields = []string{"title", "body", "tags", "priority", "due", "source", "star"}
	// アプリ側で決めるので、入力にあっても無視するフィールド
	importIgnored = []string{"id", "created", "updated", "status"}
)

// importLine は1行を解釈した結果。
type importLine struct {
	line int
	p    AddParams
}

var errDryRun = errors.New("dry run")

// Import は r から1行1件のJSONを読み、項目として取り込む。
//   - 1行でも不正な行があれば何も取り込まず、すべての不正な行を ImportError で返す
//   - 接頭辞は付けない。期限は YYYY-MM-DD だけを受け付ける
//   - dryRun なら書き込まず、作成される予定の項目を返す
func (a *App) Import(r io.Reader, dryRun bool) (*Result, error) {
	now := a.Now()
	var lines []importLine
	var errs []LineError

	br := bufio.NewReader(r)
	for n := 1; ; n++ {
		b, err := br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, &store.IOError{Op: "入力の読み込み", Err: err}
		}
		if len(bytes.TrimSpace(b)) > 0 {
			p, perr := parseImportLine(b, now.Location())
			if perr != nil {
				errs = append(errs, LineError{Line: n, Msg: perr.Error()})
			} else {
				lines = append(lines, importLine{line: n, p: p})
			}
		}
		if err == io.EOF {
			break
		}
	}

	res := &Result{Items: []*model.Item{}, Undo: &Undo{}}
	err := a.update(func(db *store.DB) error {
		// タグは最新の定義と照らすため、ロックの中で確かめる
		for _, l := range lines {
			if err := checkTags(db, l.p.Tags); err != nil {
				errs = append(errs, LineError{Line: l.line, Msg: err.Error()})
			}
		}
		if len(errs) > 0 {
			sort.Slice(errs, func(i, j int) bool { return errs[i].Line < errs[j].Line })
			return &ImportError{Lines: errs}
		}
		for _, l := range lines {
			it := &model.Item{
				ID:       db.NextID(),
				Title:    l.p.Title,
				Body:     l.p.Body,
				Tags:     l.p.Tags,
				Priority: l.p.Priority,
				Status:   model.StatusOpen,
				Star:     l.p.Star,
				Due:      l.p.Due,
				Created:  now,
				Updated:  now,
				Source:   l.p.Source,
			}
			db.Items = append(db.Items, it)
			res.Items = append(res.Items, it)
			res.Undo.created = append(res.Undo.created, it.ID)
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if err != nil && err != errDryRun {
		return nil, err
	}
	return res, nil
}

// parseImportLine は1行を解釈する。タグが登録済みかは呼び出し側で確かめる。
// AddParams.Due には YYYY-MM-DD を入れて返す。
func parseImportLine(b []byte, loc *time.Location) (AddParams, error) {
	var p AddParams
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return p, errors.New("JSONオブジェクトではありません")
		}
		return p, fmt.Errorf("JSONとして読めません: %v", err)
	}
	if m == nil {
		return p, errors.New("JSONオブジェクトではありません")
	}

	var unknown []string
	for k := range m {
		if !slices.Contains(importFields, k) && !slices.Contains(importIgnored, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return p, fmt.Errorf("知らないフィールドです: %s（使えるのは %s）",
			strings.Join(unknown, ", "), strings.Join(importFields, ", "))
	}

	var title, body, dueStr, source *string
	var tags []string
	var priority *int
	var star *bool
	fields := []struct {
		key string
		dst any
	}{
		{"title", &title}, {"body", &body}, {"tags", &tags}, {"priority", &priority},
		{"due", &dueStr}, {"source", &source}, {"star", &star},
	}
	for _, f := range fields {
		raw, ok := m[f.key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(raw, f.dst); err != nil {
			return p, fmt.Errorf("%s が不正です: %s", f.key, raw)
		}
	}

	if title == nil {
		return p, errors.New("title がありません")
	}
	if err := checkTitle(*title); err != nil {
		return p, err
	}
	p.Title = *title
	if body != nil {
		p.Body = *body
	}
	p.Tags = dedupe(tags)
	if priority != nil {
		if err := checkPriority(*priority); err != nil {
			return p, err
		}
		p.Priority = *priority
	}
	if dueStr != nil {
		t, err := due.ParseISO(*dueStr, loc)
		if err != nil {
			return p, err
		}
		p.Due = due.Format(t)
	}
	if source != nil {
		p.Source = *source
	}
	if star != nil {
		p.Star = *star
	}
	return p, nil
}
