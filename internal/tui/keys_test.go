package tui

import "testing"

func TestResolveListKeys(t *testing.T) {
	tests := []struct {
		keys []string
		want action
	}{
		{[]string{"j"}, actDown},
		{[]string{"down"}, actDown},
		{[]string{"k"}, actUp},
		{[]string{"up"}, actUp},
		{[]string{"o"}, actOpen},
		{[]string{"enter"}, actOpen},
		{[]string{"c"}, actCreate},
		{[]string{"e"}, actDone},
		{[]string{"#"}, actDelete},
		{[]string{"s"}, actStar},
		{[]string{"l"}, actLabel},
		{[]string{"b"}, actDue},
		{[]string{"x"}, actSelect},
		{[]string{"*", "a"}, actSelectAll},
		{[]string{"*", "n"}, actSelectNone},
		{[]string{"/"}, actSearch},
		{[]string{"g", "i"}, actGoOpen},
		{[]string{"g", "a"}, actGoAll},
		{[]string{"g", "d"}, actGoDone},
		{[]string{"g", "t"}, actGoDeleted},
		{[]string{"g", "l"}, actGoTag},
		{[]string{"z"}, actUndo},
		{[]string{"?"}, actHelp},
		{[]string{"+"}, actPriUp},
		{[]string{"-"}, actPriDown},
		{[]string{"S"}, actSort},
		{[]string{"E"}, actEditBody},
		{[]string{"q"}, actQuit},
		{[]string{"ctrl+c"}, actQuit},
		// 2打鍵目が知らないキーなら何もしない。次のキーはふつうに解釈する
		{[]string{"g", "x"}, actNone},
		{[]string{"g", "x", "j"}, actDown},
		{[]string{"*", "j"}, actNone},
		// u は一覧では何もしない
		{[]string{"u"}, actNone},
		{[]string{"Q"}, actNone},
	}
	for _, tt := range tests {
		var ks keyState
		var got action
		for _, k := range tt.keys {
			got = ks.resolve(screenList, k)
		}
		if got != tt.want {
			t.Errorf("%v: got %v, want %v", tt.keys, got, tt.want)
		}
	}
}

func TestResolvePrefixIsPending(t *testing.T) {
	var ks keyState
	if got := ks.resolve(screenList, "g"); got != actNone || ks.prefix != "g" {
		t.Errorf("g の後は2打鍵目を待つ: got %v, prefix %q", got, ks.prefix)
	}
	ks.resolve(screenList, "i")
	if ks.prefix != "" {
		t.Error("2打鍵目で待ちが解除されない")
	}
}

func TestResolveDetailKeys(t *testing.T) {
	// 詳細画面で使えるのは e # s l b + - E z と、戻る・ヘルプ・終了（決定事項 33）
	allowed := map[string]action{
		"e": actDone, "#": actDelete, "s": actStar, "l": actLabel, "b": actDue,
		"+": actPriUp, "-": actPriDown, "E": actEditBody, "z": actUndo,
		"u": actBack, "esc": actBack, "?": actHelp, "q": actQuit, "ctrl+c": actQuit,
		"enter": actEditBody, // 詳細画面の Enter は本文の編集（決定事項 45）
	}
	for k, want := range allowed {
		var ks keyState
		if got := ks.resolve(screenDetail, k); got != want {
			t.Errorf("詳細画面の %q: got %v, want %v", k, got, want)
		}
	}
	for _, k := range []string{"j", "k", "o", "c", "x", "/", "g", "*", "S"} {
		var ks keyState
		if got := ks.resolve(screenDetail, k); got != actNone {
			t.Errorf("詳細画面の %q は何もしない: got %v", k, got)
		}
	}
}

func TestResolveHelpKeys(t *testing.T) {
	for k, want := range map[string]action{"?": actBack, "u": actBack, "esc": actBack, "q": actQuit, "ctrl+c": actQuit, "j": actNone, "e": actNone} {
		var ks keyState
		if got := ks.resolve(screenHelp, k); got != want {
			t.Errorf("ヘルプの %q: got %v, want %v", k, got, want)
		}
	}
}
