package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/takehikokodama/bibou/internal/model"
)

var created = time.Date(2026, 12, 4, 21, 0, 0, 0, time.FixedZone("", 9*60*60))

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func line(id int64, title string) string {
	b, err := model.Encode(&model.Item{ID: id, Title: title, Status: model.StatusOpen, Created: created, Updated: created})
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}

// addItem は Update の中で新しい項目を1件追加する。
func addItem(db *DB, title string) {
	db.Items = append(db.Items, &model.Item{ID: db.NextID(), Title: title, Status: model.StatusOpen, Created: created, Updated: created})
}

func TestDefaultDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	t.Setenv("BIBOU_HOME", "")
	got, err := DefaultDir()
	if err != nil || got != filepath.Join(home, ".bibou") {
		t.Errorf("DefaultDir() = %q, %v", got, err)
	}

	custom := filepath.Join(home, "data")
	t.Setenv("BIBOU_HOME", custom)
	got, err = DefaultDir()
	if err != nil || got != custom {
		t.Errorf("DefaultDir() = %q, %v", got, err)
	}
}

func TestLoadEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "notyet")
	db, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != 0 || len(db.Tags) != 0 || len(db.Warnings) != 0 {
		t.Errorf("got %+v", db)
	}
	if db.NextID() != 1 {
		t.Errorf("NextID = %d, want 1", db.NextID())
	}
	if exists(dir, "") {
		t.Error("読むだけでディレクトリを作らない")
	}
}

func TestUpdateCreatesDirAndFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	s := New(dir)
	_, err := s.Update(func(db *DB) error {
		addItem(db, "first")
		db.Tags = append(db.Tags, &model.Tag{Name: "work"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, ItemsFile); got != line(1, "first") {
		t.Errorf("items.jsonl = %q", got)
	}
	if got := readFile(t, dir, TagsFile); got != `{"name":"work","description":"","color":"","prefix":""}`+"\n" {
		t.Errorf("tags.jsonl = %q", got)
	}
	fi, err := os.Stat(filepath.Join(dir, ItemsFile))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("items.jsonl のパーミッション = %v, want 0600", fi.Mode().Perm())
	}
	// 初回は直前の内容がないので .bak はない
	if exists(dir, ItemsFile+".bak") {
		t.Error("初回の書き込みで .bak ができた")
	}
}

func TestUnknownFieldsSurviveUpdate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile,
		`{"id":1,"title":"a","status":"open","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","future":{"x":[1,2]}}`+"\n"+
			`{"id":2,"title":"b","status":"open","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00","note":"keep"}`+"\n")
	writeFile(t, dir, TagsFile, `{"name":"work","icon":"briefcase"}`+"\n")

	_, err := New(dir).Update(func(db *DB) error {
		db.Items[0].Title = "changed"
		db.Tags[0].Color = "blue"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	items := readFile(t, dir, ItemsFile)
	for _, want := range []string{`"title":"changed"`, `"future":{"x":[1,2]}`, `"note":"keep"`} {
		if !strings.Contains(items, want) {
			t.Errorf("items.jsonl に %s がない:\n%s", want, items)
		}
	}
	tags := readFile(t, dir, TagsFile)
	if !strings.Contains(tags, `"color":"blue"`) || !strings.Contains(tags, `"icon":"briefcase"`) {
		t.Errorf("tags.jsonl = %s", tags)
	}
}

func TestBrokenLines(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile,
		line(1, "ok1")+
			`{"id":9,"title":"途中で切れた`+"\n"+
			"\n"+ // 空行は警告なしで読み飛ばす
			line(2, "ok2")+
			`{"id":"x","title":"idが文字列"}`+"\n")
	writeFile(t, dir, TagsFile, `{"name":"work"}`+"\n"+`not json`+"\n")

	s := New(dir)
	db, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != 2 || db.Items[0].Title != "ok1" || db.Items[1].Title != "ok2" {
		t.Errorf("items = %+v", db.Items)
	}
	if len(db.Tags) != 1 {
		t.Errorf("tags = %+v", db.Tags)
	}
	var lines []string
	for _, w := range db.Warnings {
		lines = append(lines, fmt.Sprintf("%s:%d", w.File, w.Line))
	}
	if got := strings.Join(lines, ","); got != "items.jsonl:2,items.jsonl:5,tags.jsonl:2" {
		t.Errorf("warnings = %v", db.Warnings)
	}
	// 壊れた行に含まれるidも使用済みとみなす
	if db.NextID() != 10 {
		t.Errorf("NextID = %d, want 10", db.NextID())
	}

	// 書き戻すと壊れた行は .broken に移る
	_, err = s.Update(func(db *DB) error {
		addItem(db, "new")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, dir, ItemsFile), line(1, "ok1")+line(2, "ok2")+line(10, "new"); got != want {
		t.Errorf("items.jsonl =\n%s\nwant\n%s", got, want)
	}
	wantBroken := `{"id":9,"title":"途中で切れた` + "\n" + `{"id":"x","title":"idが文字列"}` + "\n"
	if got := readFile(t, dir, ItemsFile+".broken"); got != wantBroken {
		t.Errorf("items.jsonl.broken = %q", got)
	}
	// 項目だけを変えたので tags.jsonl は書き戻さず、壊れた行もそのまま
	if exists(dir, TagsFile+".broken") {
		t.Error("tags.jsonl を書き戻していないのに .broken ができた")
	}

	// .broken に移ったあとも、そのidは再利用しない
	db, err = s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Warnings) != 1 { // tags.jsonl の1行だけ
		t.Errorf("warnings = %v", db.Warnings)
	}
	writeFile(t, dir, ItemsFile, line(1, "ok1"))
	db, _ = s.Load()
	if db.NextID() != 10 {
		t.Errorf(".broken の id 9 を再利用した: NextID = %d", db.NextID())
	}
}

func TestBrokenFileIsAppended(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile+".broken", "old broken\n")
	writeFile(t, dir, ItemsFile, line(1, "a")+"new broken\n")
	_, err := New(dir).Update(func(db *DB) error {
		db.Items[0].Title = "b"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, ItemsFile+".broken"); got != "old broken\nnew broken\n" {
		t.Errorf(".broken = %q", got)
	}
}

func TestBackupKeepsOneGeneration(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	titles := []string{"v1", "v2", "v3"}
	for _, title := range titles {
		_, err := s.Update(func(db *DB) error {
			if len(db.Items) == 0 {
				addItem(db, title)
			} else {
				db.Items[0].Title = title
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := readFile(t, dir, ItemsFile+".bak"); got != line(1, "v2") {
		t.Errorf(".bak = %q, want v2", got)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, ","); got != ".lock,items.jsonl,items.jsonl.bak" {
		t.Errorf("files = %s（一時ファイルや複数世代のバックアップが残っていないこと）", got)
	}
}

func TestUpdateWithoutChangeDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a"))
	_, err := New(dir).Update(func(db *DB) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	// 書き込んでいれば .bak ができる。変更がなければ .bak を上書きして直前の内容を失わないようにする
	if exists(dir, ItemsFile+".bak") || exists(dir, TagsFile) {
		t.Error("変更がないのに書き込んだ")
	}
}

// 書き込みの途中で強制終了されたプロセスが残した一時ファイルは、ロックを取ったときに黙って消す（決定事項 53）。
// ロックを持つプロセスだけが一時ファイルを作るので、ロックを取った時点で見つかるものは残骸。
func TestUpdateRemovesStaleTempFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a"))
	stale := []string{ItemsFile + ".tmp-123", TagsFile + ".tmp-456"}
	for _, name := range stale {
		writeFile(t, dir, name, "途中まで")
	}
	keep := []string{"notes.tmp-1", ItemsFile + ".bak", ItemsFile + ".broken"}
	for _, name := range keep {
		writeFile(t, dir, name, "x")
	}
	// 何も変えない Update でも消す
	if _, err := New(dir).Update(func(db *DB) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, name := range stale {
		if exists(dir, name) {
			t.Errorf("%s が残っている", name)
		}
	}
	for _, name := range keep {
		if !exists(dir, name) {
			t.Errorf("%s まで消えた", name)
		}
	}
}

func TestUpdateFnErrorWritesNothing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a"))
	errInput := errors.New("入力の誤り")
	_, err := New(dir).Update(func(db *DB) error {
		db.Items[0].Title = "変えたがエラー"
		return errInput
	})
	if err != errInput {
		t.Fatalf("err = %v, want fn のエラーをそのまま返す", err)
	}
	if IsIO(err) {
		t.Error("fn のエラーはファイル操作の失敗ではない")
	}
	if got := readFile(t, dir, ItemsFile); got != line(1, "a") {
		t.Errorf("items.jsonl = %q", got)
	}
}

func TestWriteFailureKeepsOriginal(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "original"))
	s := New(dir)
	s.beforeRename = func(path string) error { return errors.New("ディスクがいっぱい") }
	_, err := s.Update(func(db *DB) error {
		db.Items[0].Title = "changed"
		addItem(db, "new")
		return nil
	})
	if err == nil || !IsIO(err) {
		t.Fatalf("err = %v, want IO error", err)
	}
	if got := readFile(t, dir, ItemsFile); got != line(1, "original") {
		t.Errorf("元のファイルが変わった: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != ItemsFile && e.Name() != ".lock" {
			t.Errorf("余計なファイルが残った: %s", e.Name())
		}
	}
}

func TestUnwritableDirIsIOError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root では書き込みの権限を確かめられない")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	_, err := New(dir).Update(func(db *DB) error {
		addItem(db, "x")
		return nil
	})
	if !IsIO(err) {
		t.Errorf("err = %v, want IO error", err)
	}
}

func TestLockTimeout(t *testing.T) {
	dir := t.TempDir()
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}

	s := New(dir)
	s.LockTimeout = 200 * time.Millisecond
	start := time.Now()
	_, err = s.Update(func(db *DB) error {
		addItem(db, "x")
		return nil
	})
	elapsed := time.Since(start)
	if !errors.Is(err, ErrLockTimeout) || !IsIO(err) {
		t.Fatalf("err = %v, want ErrLockTimeout", err)
	}
	if elapsed < 200*time.Millisecond || elapsed > time.Second {
		t.Errorf("待った時間 = %v", elapsed)
	}
	if exists(dir, ItemsFile) {
		t.Error("ロックが取れないのに書き込んだ")
	}

	// ロックが外れれば書き込める
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	if _, err := s.Update(func(db *DB) error { addItem(db, "x"); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultLockTimeoutIsTwoSeconds(t *testing.T) {
	if got := New(t.TempDir()).LockTimeout; got != 2*time.Second {
		t.Errorf("LockTimeout = %v", got)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	dir := t.TempDir()
	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// 各goroutineで別の Store を使い、別のプロセスと同じ状況にする。
			// 確かめたいのは件数とidの重複なので、ロック待ちは長くする。50件が順に書き込むと、
			// 遅いディスク（CI）では最後の1件の待ち時間が既定の2秒を超えることがある（2秒の時間切れは TestLockTimeout で確かめる）
			s := New(dir)
			s.LockTimeout = time.Minute
			_, err := s.Update(func(db *DB) error {
				addItem(db, fmt.Sprintf("item %d", i))
				return nil
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != n {
		t.Fatalf("件数 = %d, want %d", len(db.Items), n)
	}
	seen := map[int64]bool{}
	for _, it := range db.Items {
		if seen[it.ID] {
			t.Errorf("id %d が重複した", it.ID)
		}
		seen[it.ID] = true
	}
	if len(db.Warnings) != 0 {
		t.Errorf("warnings = %v", db.Warnings)
	}
}

func TestUpdateReturnsNewState(t *testing.T) {
	dir := t.TempDir()
	db, err := New(dir).Update(func(db *DB) error {
		addItem(db, "a")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != 1 || db.Items[0].ID != 1 {
		t.Errorf("db = %+v", db)
	}
}

func TestLoadManyLinesKeepsOrder(t *testing.T) {
	// 並列に読んでも、項目の順番と警告の行番号が保たれること
	dir := t.TempDir()
	var b strings.Builder
	var wantIDs []int64
	var wantWarn []int
	lineNo := 0
	for id := int64(1); id <= 5000; id++ {
		lineNo++
		if id%97 == 0 {
			b.WriteString("{broken\n")
			wantWarn = append(wantWarn, lineNo)
			continue
		}
		b.WriteString(line(id, fmt.Sprintf("item %d", id)))
		wantIDs = append(wantIDs, id)
	}
	writeFile(t, dir, ItemsFile, b.String())
	db, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Items) != len(wantIDs) {
		t.Fatalf("items = %d, want %d", len(db.Items), len(wantIDs))
	}
	for i, it := range db.Items {
		if it.ID != wantIDs[i] || it.Title != fmt.Sprintf("item %d", it.ID) {
			t.Fatalf("items[%d] = %d %q, want %d", i, it.ID, it.Title, wantIDs[i])
		}
	}
	if len(db.Warnings) != len(wantWarn) {
		t.Fatalf("warnings = %d, want %d", len(db.Warnings), len(wantWarn))
	}
	for i, w := range db.Warnings {
		if w.Line != wantWarn[i] {
			t.Fatalf("warnings[%d].Line = %d, want %d", i, w.Line, wantWarn[i])
		}
	}
}

func TestUpdateKeepsUnchangedLinesAsIs(t *testing.T) {
	// 変更のない行は読んだときのまま書き戻す（省略された形の行も、そのまま残す）
	dir := t.TempDir()
	short := `{"id":1,"title":"省略された形","created":"2026-12-04T21:00:00+09:00","updated":"2026-12-04T21:00:00+09:00"}`
	writeFile(t, dir, ItemsFile, short+"\n"+line(2, "b"))
	_, err := New(dir).Update(func(db *DB) error {
		db.Items[1].Title = "changed"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := readFile(t, dir, ItemsFile)
	if want := short + "\n" + line(2, "changed"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestUpdateDetectsRemovedAndReordered(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a")+line(2, "b"))
	s := New(dir)
	if _, err := s.Update(func(db *DB) error {
		db.Items = db.Items[:1]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, ItemsFile); got != line(1, "a") {
		t.Errorf("削除が書き込まれていない: %q", got)
	}
}

func TestLoadSharedReusesUntilFilesChange(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a"))
	s := New(dir)

	db1, err := s.LoadShared()
	if err != nil {
		t.Fatal(err)
	}
	db2, _ := s.LoadShared()
	if db1 != db2 {
		t.Error("ファイルが変わっていなければ前回の結果を使う")
	}

	// 自分の書き込みのあとは、書き込んだ内容をそのまま使う（読み直さない）
	updated, err := s.Update(func(db *DB) error {
		addItem(db, "b")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	db3, _ := s.LoadShared()
	if db3.Items[len(db3.Items)-1].Title != "b" || len(db3.Items) != 2 {
		t.Errorf("書き込んだ内容になっていない: %d件", len(db3.Items))
	}
	if &db3.Items[0] != &updated.Items[0] {
		t.Error("自分の書き込みのあとに読み直した")
	}

	// ほかのプロセス（別の Store）が書き込んだら読み直す
	if _, err := New(dir).Update(func(db *DB) error {
		addItem(db, "c")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	db4, _ := s.LoadShared()
	if len(db4.Items) != 3 {
		t.Errorf("ほかのプロセスの書き込みを読み直していない: %d件", len(db4.Items))
	}

	// tags.jsonl が変わっても読み直す
	writeFile(t, dir, TagsFile, `{"name":"work"}`+"\n")
	db5, _ := s.LoadShared()
	if len(db5.Tags) != 1 {
		t.Error("tags.jsonl の変更を読み直していない")
	}

	// 手で書き換えて大きさが変わった場合も読み直す
	writeFile(t, dir, ItemsFile, line(1, "a")+line(2, "bb"))
	db6, _ := s.LoadShared()
	if len(db6.Items) != 2 || db6.Items[1].Title != "bb" {
		t.Error("書き換えを読み直していない")
	}
}

func TestLoadSharedWarningsAfterUpdate(t *testing.T) {
	// 書き戻して .broken に移した壊れた行の警告は、書き込んだあとは出さない
	dir := t.TempDir()
	writeFile(t, dir, ItemsFile, line(1, "a")+"broken\n")
	writeFile(t, dir, TagsFile, "broken\n")
	s := New(dir)
	if _, err := s.Update(func(db *DB) error {
		addItem(db, "b")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	db, _ := s.LoadShared()
	if len(db.Warnings) != 1 || db.Warnings[0].File != TagsFile {
		t.Errorf("warnings = %v（tags.jsonl は書き戻していないので警告が残る）", db.Warnings)
	}
}
