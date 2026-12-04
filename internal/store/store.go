// Package store は items.jsonl と tags.jsonl の読み書きを扱う。
//
// 書き込みは Update で行う。Update は排他ロック（flock）を取り、ロックの中で最新のファイルを読み直し、
// 変更を加えたあと、一時ファイルに書いて fsync してから rename で置き換える。
// 置き換える前の内容は .bak に1世代だけ残す。JSONとして読めない行は、書き戻すときに .broken へ移す。
package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/example/bibou/internal/model"
)

const (
	ItemsFile = "items.jsonl"
	TagsFile  = "tags.jsonl"
	lockFile  = ".lock"

	defaultLockTimeout = 2 * time.Second
	lockRetryInterval  = 10 * time.Millisecond
)

// ErrLockTimeout はロックを待ちきれなかったことを表す。IsIO は true を返す。
var ErrLockTimeout = errors.New("ほかのプロセスが書き込み中のため、ロックを取れませんでした")

// IOError はファイル操作の失敗を表す（終了コード2にあたる）。
type IOError struct {
	Op  string
	Err error
}

func (e *IOError) Error() string { return e.Op + ": " + e.Err.Error() }
func (e *IOError) Unwrap() error { return e.Err }

// IsIO は err がファイル操作の失敗かを返す。
func IsIO(err error) bool {
	var e *IOError
	return errors.As(err, &e)
}

func ioErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return &IOError{Op: op, Err: err}
}

// Warning は読めなかった行の情報。
type Warning struct {
	File string
	Line int
	Msg  string
}

func (w Warning) String() string {
	return fmt.Sprintf("%s:%d: 読めない行を飛ばしました: %s", w.File, w.Line, w.Msg)
}

// DB は読み込んだ項目とタグ。
type DB struct {
	Items    []*model.Item
	Tags     []*model.Tag
	Warnings []Warning

	items, tags fileState
	// 壊れた行（items.jsonl の中と .broken）に含まれていた id の最大値。採番で再利用しないため。
	maxBrokenID int64
}

// fileState は読み込んだときのファイルの状態。
type fileState struct {
	exists bool     // ファイルがあったか（.bak を作るかの判定に使う）
	broken [][]byte // 読めなかった行（書き戻すときに .broken へ移す）
}

// NextID は次に使う id を返す。ファイル内と壊れた行の id の最大値に1を足す。
func (db *DB) NextID() int64 {
	max := db.maxBrokenID
	for _, it := range db.Items {
		if it.ID > max {
			max = it.ID
		}
	}
	return max + 1
}

// Store はデータディレクトリへの読み書きを扱う。
type Store struct {
	Dir         string
	LockTimeout time.Duration

	// テスト用：一時ファイルを書いたあと、置き換える前に呼ぶ。エラーを返すと書き込みをやめる。
	beforeRename func(path string) error
}

func New(dir string) *Store {
	return &Store{Dir: dir, LockTimeout: defaultLockTimeout}
}

// DefaultDir は環境変数 BIBOU_HOME、なければ ~/.bibou を返す。
func DefaultDir() (string, error) {
	if d := os.Getenv("BIBOU_HOME"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ioErr("ホームディレクトリを調べる", err)
	}
	return filepath.Join(home, ".bibou"), nil
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

// Load はロックを取らずに読み込む。rename で置き換えるので、読み込み中に壊れた内容を見ることはない。
func (s *Store) Load() (*DB, error) {
	db := &DB{}
	var err error
	if db.items, err = s.readLines(ItemsFile, db, func(b []byte) error {
		it := &model.Item{}
		if err := it.UnmarshalJSON(b); err != nil {
			return err
		}
		db.Items = append(db.Items, it)
		return nil
	}); err != nil {
		return nil, err
	}
	if db.tags, err = s.readLines(TagsFile, db, func(b []byte) error {
		tg := &model.Tag{}
		if err := tg.UnmarshalJSON(b); err != nil {
			return err
		}
		db.Tags = append(db.Tags, tg)
		return nil
	}); err != nil {
		return nil, err
	}

	for _, b := range db.items.broken {
		db.noteBrokenIDs(b)
	}
	old, err := os.ReadFile(s.path(ItemsFile + ".broken"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, ioErr("読み込み", err)
	}
	db.noteBrokenIDs(old)
	return db, nil
}

var reBrokenID = regexp.MustCompile(`"id"\s*:\s*(\d+)`)

func (db *DB) noteBrokenIDs(b []byte) {
	for _, m := range reBrokenID.FindAllSubmatch(b, -1) {
		if id, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && id > db.maxBrokenID {
			db.maxBrokenID = id
		}
	}
}

func (s *Store) readLines(name string, db *DB, parse func([]byte) error) (fileState, error) {
	var st fileState
	data, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, ioErr("読み込み", err)
	}
	st.exists = true

	for n, rest := 1, data; len(rest) > 0; n++ {
		var ln []byte
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			ln, rest = rest[:i], rest[i+1:]
		} else {
			ln, rest = rest, nil
		}
		if len(bytes.TrimSpace(ln)) == 0 {
			continue
		}
		if err := parse(ln); err != nil {
			st.broken = append(st.broken, ln)
			db.Warnings = append(db.Warnings, Warning{File: name, Line: n, Msg: err.Error()})
		}
	}
	return st, nil
}

// Update はロックを取って最新の内容を読み直し、fn で変更を加えて書き戻す。
// fn がエラーを返したら何も書き込まず、そのエラーをそのまま返す。
// 内容が変わっていないファイルは書き戻さない（.bak を直前の内容のまま残すため）。
func (s *Store) Update(fn func(*DB) error) (*DB, error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, ioErr("データディレクトリの作成", err)
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	db, err := s.Load()
	if err != nil {
		return nil, err
	}
	// 変更の有無は、fn の前後で書き出した結果を比べて判定する。
	// 元のファイルの行と比べると、省略された形で書かれた行があるだけで「変更あり」になるため。
	itemsBefore, tagsBefore, err := encodeDB(db)
	if err != nil {
		return nil, err
	}
	if err := fn(db); err != nil {
		return nil, err
	}
	items, tags, err := encodeDB(db)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(tags, tagsBefore) {
		if err := s.replace(TagsFile, tags, db.tags); err != nil {
			return nil, err
		}
	}
	if !bytes.Equal(items, itemsBefore) {
		if err := s.replace(ItemsFile, items, db.items); err != nil {
			return nil, err
		}
	}
	return db, nil
}

func encodeDB(db *DB) (items, tags []byte, err error) {
	if items, err = encodeLines(db.Items); err != nil {
		return nil, nil, ioErr("書き出し", err)
	}
	if tags, err = encodeLines(db.Tags); err != nil {
		return nil, nil, ioErr("書き出し", err)
	}
	return items, tags, nil
}

func encodeLines[T any](vs []*T) ([]byte, error) {
	var buf bytes.Buffer
	for _, v := range vs {
		b, err := model.Encode(v)
		if err != nil {
			return nil, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func (s *Store) lock() (unlock func(), err error) {
	f, err := os.OpenFile(s.path(lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, ioErr("ロックファイルを開く", err)
	}
	deadline := time.Now().Add(s.LockTimeout)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, ioErr("ロック", err)
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, ioErr("ロック", ErrLockTimeout)
		}
		time.Sleep(lockRetryInterval)
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// replace は name を data で置き換える。
//  1. 壊れた行を name.broken に追記する
//  2. 一時ファイルに書いて fsync する
//  3. 今の name を name.bak にする（ハードリンクで作ってから rename するので、name がなくなる瞬間はない）
//  4. 一時ファイルを name に rename し、ディレクトリを fsync する
func (s *Store) replace(name string, data []byte, st fileState) error {
	path := s.path(name)
	if len(st.broken) > 0 {
		if err := appendBroken(path+".broken", st.broken); err != nil {
			return ioErr("壊れた行の退避", err)
		}
	}

	tmp, err := os.CreateTemp(s.Dir, name+".tmp-*")
	if err != nil {
		return ioErr("一時ファイルの作成", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return ioErr("書き込み", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return ioErr("書き込み", err)
	}
	if err := tmp.Close(); err != nil {
		return ioErr("書き込み", err)
	}
	if s.beforeRename != nil {
		if err := s.beforeRename(path); err != nil {
			return ioErr("書き込み", err)
		}
	}

	if st.exists {
		if err := backup(path); err != nil {
			return ioErr("バックアップ", err)
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return ioErr("置き換え", err)
	}
	ok = true
	return ioErr("ディレクトリの同期", syncDir(s.Dir))
}

func appendBroken(path string, lines [][]byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, ln := range lines {
		buf.Write(ln)
		buf.WriteByte('\n')
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// backup は path の今の内容を path.bak にする。ハードリンクが使えなければコピーする。
func backup(path string) error {
	tmp := path + ".bak.tmp"
	os.Remove(tmp)
	if err := os.Link(path, tmp); err != nil {
		if err := copyFile(path, tmp); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, path+".bak"); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
