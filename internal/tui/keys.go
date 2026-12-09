package tui

// action はキーから決まる操作。
type action int

const (
	actNone action = iota
	actDown
	actUp
	actOpen
	actBack
	actCreate
	actDone
	actDelete
	actStar
	actLabel
	actDue
	actSelect
	actSelectAll
	actSelectNone
	actSearch
	actGoOpen
	actGoAll
	actGoDone
	actGoDeleted
	actHome
	actUndo
	actHelp
	actPriUp
	actPriDown
	actSort
	actEditBody
	actEditFields
	actPageDown
	actPageUp
	actQuit
)

var actionNames = [...]string{
	"none", "down", "up", "open", "back", "create", "done", "delete", "star", "label", "due",
	"select", "selectAll", "selectNone", "search", "goOpen", "goAll", "goDone", "goDeleted", "home",
	"undo", "help", "priUp", "priDown", "sort", "editBody", "editFields", "pageDown", "pageUp", "quit",
}

func (a action) String() string { return actionNames[a] }

// screen は入力欄を除いた画面の種類。入力欄やタグの選択はキーをそれぞれで扱う。
type screen int

const (
	screenList screen = iota
	screenDetail
	screenHelp
	screenHome
)

var listKeys = map[string]action{
	"j": actDown, "down": actDown, "k": actUp, "up": actUp,
	"o": actOpen, "enter": actOpen, "c": actCreate, "e": actDone, "#": actDelete,
	"s": actStar, "l": actLabel, "b": actDue, "x": actSelect, "/": actSearch,
	"z": actUndo, "?": actHelp, "+": actPriUp, "-": actPriDown, "S": actSort,
	"E": actEditBody, "q": actQuit, "ctrl+c": actQuit, "h": actHome,
	"esc": actHome, // 一覧の Esc はホームへ（決定事項 47）
	"r":   actEditFields,
}

// 2打鍵の操作。1打鍵目 → 2打鍵目 → 操作。
var prefixKeys = map[string]map[string]action{
	"g": {"i": actGoOpen, "a": actGoAll, "d": actGoDone, "t": actGoDeleted, "l": actHome},
	"*": {"a": actSelectAll, "n": actSelectNone},
}

// 詳細画面で使えるキー（決定事項 33）。
var detailKeys = map[string]action{
	"e": actDone, "#": actDelete, "s": actStar, "l": actLabel, "b": actDue,
	"+": actPriUp, "-": actPriDown, "E": actEditBody, "z": actUndo,
	"u": actBack, "esc": actBack, "?": actHelp, "q": actQuit, "ctrl+c": actQuit,
	"enter": actEditBody, // 一覧の Enter で詳細、詳細の Enter で本文の編集（決定事項 45）
	"h":     actHome,
	"r":     actEditFields,
	// 本文が長いときのスクロール（決定事項 49）
	"j": actDown, "down": actDown, "k": actUp, "up": actUp,
	"pgdown": actPageDown, "space": actPageDown, "pgup": actPageUp,
}

// ホームで使えるキー。項目に依らない操作だけ（決定事項 46）。2打鍵は g だけ。
var homeKeys = map[string]action{
	"j": actDown, "down": actDown, "k": actUp, "up": actUp, "enter": actOpen, "o": actOpen,
	"c": actCreate, "z": actUndo, "?": actHelp, "q": actQuit, "ctrl+c": actQuit,
	"esc": actQuit,                   // ホームの Esc は q と同じく終了の確認を出す（決定事項 51）
	"+":   actPriUp, "-": actPriDown, // ホームではタグの行を上へ／下へ動かす（決定事項 63）
}

var helpKeys = map[string]action{
	"?": actBack, "u": actBack, "esc": actBack, "q": actQuit, "ctrl+c": actQuit,
}

// keyState は2打鍵の操作（g → i など）の1打鍵目を覚えておく。
type keyState struct {
	prefix string
}

// resolve は画面 s で key が押されたときの操作を返す。2打鍵の1打鍵目なら actNone を返して次を待つ。
func (ks *keyState) resolve(s screen, key string) action {
	switch s {
	case screenDetail:
		ks.prefix = ""
		return detailKeys[key]
	case screenHelp:
		ks.prefix = ""
		return helpKeys[key]
	}
	if p := ks.prefix; p != "" {
		ks.prefix = ""
		if key == "ctrl+c" {
			return actQuit
		}
		return prefixKeys[p][key]
	}
	if _, ok := prefixKeys[key]; ok && (s == screenList || key == "g") {
		ks.prefix = key
		return actNone
	}
	if s == screenHome {
		return homeKeys[key]
	}
	return listKeys[key]
}
