package tui

import (
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/fsnotify/fsnotify"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/store"
)

// debounce は、続けて起きたファイルの変更をまとめて1回の読み直しにする間隔。
const debounce = 50 * time.Millisecond

// Run は TUI を起動し、終了するまで戻らない。dir はデータディレクトリ。
func Run(a *app.App, dir string) error {
	// CLI のために止めた GC を元に戻す（TUI は長く動くため）
	debug.SetGCPercent(100)
	debug.SetMemoryLimit(math.MaxInt64)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return &store.IOError{Op: "データディレクトリの作成", Err: err}
	}
	m, err := newModel(a)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m)

	stop, err := watch(dir, func() { p.Send(reloadMsg{}) })
	if err != nil {
		m.message = "ファイルの監視を始められませんでした（ほかのプロセスの変更は自動で反映されません）: " + err.Error()
	} else {
		defer stop()
	}
	_, err = p.Run()
	return err
}

// watch は dir の items.jsonl と tags.jsonl の変更を監視し、変わったら onChange を呼ぶ。
// 書き込みは一時ファイルからの rename で行われるので、ファイルではなくディレクトリを監視する。
func watch(dir string, onChange func()) (stop func(), err error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := w.Add(dir); err != nil {
		w.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var timer *time.Timer
		for {
			select {
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				name := filepath.Base(ev.Name)
				if name != store.ItemsFile && name != store.TagsFile {
					continue
				}
				if timer == nil {
					timer = time.AfterFunc(debounce, onChange)
				} else {
					timer.Reset(debounce)
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return func() {
		w.Close()
		<-done
	}, nil
}
