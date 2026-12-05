package tui

import (
	"fmt"

	"github.com/takehikokodama/bibou/internal/model"
)

// 操作のあとに状態行へ出す知らせ（決定事項 44）。間違えた操作にすぐ気づいて z で戻せるようにする。

const undoHint = "（z で元に戻す）"

// describer は操作の結果（操作したあとの項目）から知らせの文を作る。
// 1件なら「〜しました: タイトル」、複数なら「N件を〜しました」の形にする。
type describer func(items []*model.Item) string

// phrase は1件のときの文と、複数のときの文（%d に件数が入る）から describer を作る。
func phrase(one, many string) describer {
	return func(items []*model.Item) string {
		if len(items) == 1 {
			return one + ": " + items[0].Title
		}
		return fmt.Sprintf(many, len(items))
	}
}

func describeDone(items []*model.Item) string {
	done, open := 0, 0
	for _, it := range items {
		if it.Status == model.StatusDone {
			done++
		} else {
			open++
		}
	}
	switch {
	case open == 0:
		return phrase("完了にしました", "%d件を完了にしました")(items)
	case done == 0:
		return phrase("未完了に戻しました", "%d件を未完了に戻しました")(items)
	}
	return phrase("完了／未完了を切り替えました", "%d件の完了／未完了を切り替えました")(items)
}

func describeStar(items []*model.Item) string {
	if len(items) > 0 && items[0].Star {
		return phrase("スターを付けました", "%d件にスターを付けました")(items)
	}
	return phrase("スターを外しました", "%d件のスターを外しました")(items)
}

func describePriority(up bool) describer {
	return func(items []*model.Item) string {
		if len(items) == 1 {
			name := " " + priorityNames[items[0].Priority] // 「3（低）」の後ろは括弧なので空白を入れない
			if items[0].Priority == 0 {
				name += " "
			}
			return fmt.Sprintf("優先度を%sにしました: %s", name, items[0].Title)
		}
		if up {
			return fmt.Sprintf("%d件の優先度を上げました", len(items))
		}
		return fmt.Sprintf("%d件の優先度を下げました", len(items))
	}
}

func describeDue(items []*model.Item) string {
	if len(items) == 0 || items[0].Due == "" {
		return phrase("期限を外しました", "%d件の期限を外しました")(items)
	}
	d := items[0].Due
	return phrase("期限を "+d+" にしました", "%d件の期限を "+d+" にしました")(items)
}

var (
	describeRemove  = phrase("削除しました", "%d件を削除しました")
	describeRestore = phrase("復元しました", "%d件を復元しました")
	describeLabel   = phrase("タグを変更しました", "%d件のタグを変更しました")
	describeBody    = phrase("本文を更新しました", "%d件の本文を更新しました")
	describeEdit    = phrase("変更しました", "%d件を変更しました")
)
