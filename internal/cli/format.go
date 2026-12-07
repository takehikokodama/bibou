package cli

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/model"
)

// 表示幅の計算。曖昧な幅の文字（★ ✓ × …）は1桁として扱う（ロケールに左右されないようにする）。
var width = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

const maxTitleWidth = 40

// strWidth は表示幅を返す。ASCII だけの文字列は長さがそのまま幅になるので、計算を省く。
func strWidth(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return width.StringWidth(s)
		}
	}
	return len(s)
}

func padRight(s string, w int) string {
	if d := w - strWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func padLeft(s string, w int) string {
	if d := w - strWidth(s); d > 0 {
		return strings.Repeat(" ", d) + s
	}
	return s
}

// cell は表の1マス。幅を一度だけ計算して持っておく。
type cell struct {
	s string
	w int
}

func newCell(s string) cell { return cell{s, strWidth(s)} }

func appendPad(b []byte, n int) []byte {
	for ; n > 0; n-- {
		b = append(b, ' ')
	}
	return b
}

// timeFmt は作成・更新の日時の形。
const timeFmt = "2006-01-02 15:04"

func overdue(it *model.Item, today string) bool {
	return it.Status == model.StatusOpen && it.Due != "" && it.Due < today
}

// formatTable は ls などの表を作る。
//
//	  ID  P  ★  タイトル         タグ            期限          作成
//	   1  1     見積もり         work,project-a  2026-12-01 !  2026-12-04 21:00
//	✓  4  3     報告書           work            2026-12-04    2026-12-03 09:30
//
// 先頭の印は、完了が ✓、削除済みが ×。期限切れ（未完了のもの）は期限の後ろに ! を付ける。
// 作成は作成日時（決定事項 57）。
func formatTable(items []*model.Item, now time.Time) string {
	today := now.Format("2006-01-02")
	type row struct {
		mark, pri, star, created string
		id, title, tags, due     cell
	}
	rows := make([]row, 0, len(items)+1)
	rows = append(rows, row{mark: " ", id: newCell("ID"), pri: "P", star: "★", title: newCell("タイトル"), tags: newCell("タグ"), due: newCell("期限"), created: "作成"})
	idW, titleW, tagsW, dueW := rows[0].id.w, rows[0].title.w, rows[0].tags.w, rows[0].due.w
	for _, it := range items {
		r := row{mark: " ", id: newCell(strconv.FormatInt(it.ID, 10)), pri: "-", star: " "}
		switch {
		case it.Deleted():
			r.mark = "×"
		case it.Status == model.StatusDone:
			r.mark = "✓"
		}
		if it.Priority != 0 {
			r.pri = strconv.Itoa(it.Priority)
		}
		if it.Star {
			r.star = "★"
		}
		r.title = newCell(it.Title)
		if r.title.w > maxTitleWidth {
			r.title = newCell(width.Truncate(it.Title, maxTitleWidth, "…"))
		}
		r.tags = newCell(strings.Join(it.Tags, ","))
		d := it.Due
		if overdue(it, today) {
			d += " !"
		}
		r.due = cell{d, len(d)} // 期限は ASCII だけ
		r.created = it.Created.Format(timeFmt)
		idW = max(idW, r.id.w)
		titleW = max(titleW, r.title.w)
		tagsW = max(tagsW, r.tags.w)
		dueW = max(dueW, r.due.w)
		rows = append(rows, r)
	}

	var out strings.Builder
	var b []byte
	for _, r := range rows {
		b = append(b[:0], r.mark...)
		b = append(b, ' ')
		b = appendPad(b, idW-r.id.w)
		b = append(b, r.id.s...)
		b = append(b, "  "...)
		b = append(b, r.pri...)
		b = append(b, "  "...)
		b = append(b, r.star...)
		b = append(b, "  "...)
		b = append(b, r.title.s...)
		b = appendPad(b, titleW-r.title.w+2)
		b = append(b, r.tags.s...)
		b = appendPad(b, tagsW-r.tags.w+2)
		b = append(b, r.due.s...)
		b = appendPad(b, dueW-r.due.w+2)
		b = append(b, r.created...)
		out.Write(bytes.TrimRight(b, " "))
		out.WriteByte('\n')
	}
	return out.String()
}

var priorityNames = map[int]string{1: "1（高）", 2: "2（中）", 3: "3（低）"}

// formatDetail は show の詳細表示を作る。
func formatDetail(it *model.Item, now time.Time) string {
	var b strings.Builder
	field := func(label, value string) {
		fmt.Fprintf(&b, "%s%s\n", padRight(label, 10), value)
	}
	fmt.Fprintf(&b, "#%d %s\n", it.ID, it.Title)

	status := "未完了"
	if it.Status == model.StatusDone {
		status = "完了"
	}
	if it.Deleted() {
		status += "（削除済み）"
	}
	field("状態:", status)

	pri := "なし"
	if s, ok := priorityNames[it.Priority]; ok {
		pri = s
	}
	field("優先度:", pri)
	field("スター:", map[bool]string{true: "あり", false: "なし"}[it.Star])

	tags := "なし"
	if len(it.Tags) > 0 {
		tags = strings.Join(it.Tags, ", ")
	}
	field("タグ:", tags)

	d := "なし"
	if it.Due != "" {
		d = it.Due
		if overdue(it, now.Format("2006-01-02")) {
			d += "（期限切れ）"
		}
	}
	field("期限:", d)

	field("作成:", it.Created.Format(timeFmt))
	field("更新:", it.Updated.Format(timeFmt))
	if it.DeletedAt != nil {
		field("削除:", it.DeletedAt.Format(timeFmt))
	}
	if it.Source != "" {
		field("取込元:", it.Source)
	}
	if it.Body != "" {
		b.WriteString("\n")
		b.WriteString(it.Body)
		b.WriteString("\n")
	}
	return b.String()
}

// formatTagTable は tag ls の表を作る。接頭辞は末尾の空白が見えるように引用符で囲む。
func formatTagTable(usages []app.TagUsage) string {
	if len(usages) == 0 {
		return "タグはありません\n"
	}
	type row struct{ name, count, color, prefix, desc string }
	header := row{"名前", "件数", "色", "接頭辞", "説明"}
	rows := []row{header}
	for _, u := range usages {
		r := row{name: u.Tag.Name, count: strconv.Itoa(u.Count), color: u.Tag.Color, desc: u.Tag.Description}
		if u.Tag.Prefix != "" {
			r.prefix = strconv.Quote(u.Tag.Prefix)
		}
		rows = append(rows, r)
	}
	var nameW, countW, colorW, prefixW int
	for _, r := range rows {
		nameW = max(nameW, width.StringWidth(r.name))
		countW = max(countW, width.StringWidth(r.count))
		colorW = max(colorW, width.StringWidth(r.color))
		prefixW = max(prefixW, width.StringWidth(r.prefix))
	}
	var b strings.Builder
	for i, r := range rows {
		count := padLeft(r.count, countW)
		if i == 0 {
			count = padRight(r.count, countW)
		}
		s := padRight(r.name, nameW) + "  " + count + "  " + padRight(r.color, colorW) + "  " +
			padRight(r.prefix, prefixW) + "  " + r.desc
		b.WriteString(strings.TrimRight(s, " "))
		b.WriteByte('\n')
	}
	return b.String()
}
