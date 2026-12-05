package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/takehikokodama/bibou/internal/app"
	"github.com/takehikokodama/bibou/internal/model"
)

func cmdAdd(c *ctx, args []string) error {
	fs := newFlags("add")
	tags := fs.StringP("tags", "t", "", "タグ（カンマ区切り）")
	pri := fs.IntP("priority", "p", 0, "優先度 0-3")
	dueRaw := fs.StringP("due", "d", "", "期限")
	body := fs.StringP("body", "b", "", "本文")
	useEditor := fs.BoolP("edit", "e", false, "$EDITOR で本文を書く")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if fs.Changed("body") && *useEditor {
		return usagef("-b と -e は同時に指定できません")
	}
	title := strings.Join(rest, " ")
	if strings.TrimSpace(title) == "" {
		return usagef("タイトルを指定してください")
	}
	if *useEditor {
		if *body, err = editText(""); err != nil {
			return err
		}
	}
	r, err := c.app.Add(app.AddParams{
		Title: title, Body: *body, Tags: splitTags(*tags), Priority: *pri, Due: *dueRaw,
	})
	if err != nil {
		return err
	}
	return c.printOne(r.Items[0])
}

func cmdLs(c *ctx, args []string) error {
	fs := newFlags("ls")
	var p app.ListParams
	fs.StringVarP(&p.Tag, "tag", "t", "", "タグで絞り込む")
	fs.StringVarP(&p.Query, "query", "q", "", "検索語")
	fs.StringVar(&p.Status, "status", "", "open / done / deleted / all")
	fs.StringVar(&p.Due, "due", "", "today / week / overdue")
	fs.BoolVar(&p.Star, "star", false, "スター付きだけ")
	fs.StringVar(&p.Sort, "sort", "", "pri / due / created / title")
	fs.BoolVarP(&p.Reverse, "reverse", "r", false, "逆順")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if len(rest) > 0 {
		return usagef("引数が多すぎます: %s", strings.Join(rest, " "))
	}
	items, err := c.app.List(p)
	if err != nil {
		return err
	}
	return c.printList(items, true)
}

func cmdShow(c *ctx, args []string) error {
	fs := newFlags("show")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	id, err := oneID(rest)
	if err != nil {
		return err
	}
	it, err := c.app.Get(id)
	if err != nil {
		return err
	}
	if c.json {
		return c.printOne(it)
	}
	fmt.Fprint(c.stdout, formatDetail(it, now()))
	return nil
}

// cmdEdit は項目のフィールドを変える。TUI の r と同じフィールドに加えて本文を変えられる（決定事項 54）。
// -t はタグを置き換える（付け外しは label）。接頭辞は付けない。
func cmdEdit(c *ctx, args []string) error {
	fs := newFlags("edit")
	title := fs.String("title", "", "タイトル")
	body := fs.StringP("body", "b", "", "本文")
	useEditor := fs.BoolP("edit", "e", false, "$EDITOR で本文を編集する")
	tags := fs.StringP("tags", "t", "", "タグ（カンマ区切り。今のタグを置き換える。空ならすべて外す）")
	pri := fs.IntP("priority", "p", 0, "優先度 0-3")
	due := fs.StringP("due", "d", "", "期限（none で外す）")
	star := fs.Bool("star", false, "スターを付ける")
	noStar := fs.Bool("no-star", false, "スターを外す")
	source := fs.String("source", "", "source（空なら外す）")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	id, err := oneID(rest)
	if err != nil {
		return err
	}
	if fs.Changed("body") && *useEditor {
		return usagef("-b と -e は同時に指定できません")
	}
	if *star && *noStar {
		return usagef("--star と --no-star は同時に指定できません")
	}
	var p app.EditParams
	changed := false
	if fs.Changed("title") {
		p.Title, changed = title, true
	}
	if fs.Changed("body") {
		p.Body, changed = body, true
	}
	if fs.Changed("tags") {
		t := splitTags(*tags)
		if t == nil {
			t = []string{}
		}
		p.Tags, changed = &t, true
	}
	if fs.Changed("priority") {
		p.Priority, changed = pri, true
	}
	if fs.Changed("due") {
		p.Due, changed = due, true
	}
	if *star || *noStar {
		v := *star
		p.Star, changed = &v, true
	}
	if fs.Changed("source") {
		p.Source, changed = source, true
	}
	if *useEditor {
		it, err := c.app.Get(id)
		if err != nil {
			return err
		}
		text, err := editText(it.Body)
		if err != nil {
			return err
		}
		p.Body, changed = &text, true
	}
	if !changed {
		return usagef("変更する内容を指定してください（--title、-b、-e、-t、-p、-d、--star、--no-star、--source）")
	}
	r, err := c.app.Edit(id, p)
	if err != nil {
		return err
	}
	return c.printOne(r.Items[0])
}

// multiID は id を複数取るコマンド（done など）を作る。結果は1件でも JSON Lines で出す。
func multiID(op func(a *app.App, ids ...int64) (*app.Result, error)) command {
	return func(c *ctx, args []string) error {
		fs := newFlags("ids")
		rest, help, err := c.parse(fs, args)
		if help || err != nil {
			return err
		}
		ids, err := parseIDs(rest)
		if err != nil {
			return err
		}
		r, err := op(c.app, ids...)
		if err != nil {
			return err
		}
		return c.printList(r.Items, false)
	}
}

func cmdPri(c *ctx, args []string) error {
	fs := newFlags("pri")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if len(rest) < 2 {
		return usagef("優先度を指定してください（bibou pri <id> <0-3>）")
	}
	id, err := oneID(rest[:1])
	if err != nil {
		return err
	}
	if len(rest) > 2 {
		return usagef("引数が多すぎます: %s", strings.Join(rest[2:], " "))
	}
	p, err := strconv.Atoi(rest[1])
	if err != nil {
		return usagef("優先度が不正です: %s（0〜3）", rest[1])
	}
	r, err := c.app.SetPriority(p, id)
	if err != nil {
		return err
	}
	return c.printOne(r.Items[0])
}

func cmdDue(c *ctx, args []string) error {
	fs := newFlags("due")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if len(rest) < 2 {
		return usagef("期限を指定してください（bibou due <id> <期限|none>）")
	}
	id, err := oneID(rest[:1])
	if err != nil {
		return err
	}
	if len(rest) > 2 {
		return usagef("引数が多すぎます: %s", strings.Join(rest[2:], " "))
	}
	r, err := c.app.SetDue(rest[1], id)
	if err != nil {
		return err
	}
	return c.printOne(r.Items[0])
}

// cmdLabel は bibou label <id> +タグ -タグ ... を扱う。-タグ をフラグと区別するため、自前で解析する。
func cmdLabel(c *ctx, args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		c.printUsage()
		return nil
	}
	if len(args) == 0 {
		return usagef("id を指定してください")
	}
	id, err := parseID(args[0])
	if err != nil {
		return err
	}
	var add, remove []string
	for _, a := range args[1:] {
		switch {
		case a == "--":
			continue
		case len(a) > 1 && a[0] == '+':
			add = append(add, a[1:])
		case len(a) > 1 && a[0] == '-':
			remove = append(remove, a[1:])
		default:
			return usagef("タグは +タグ（付ける）か -タグ（外す）の形で指定してください: %s", a)
		}
	}
	r, err := c.app.Label(add, remove, id)
	if err != nil {
		return err
	}
	return c.printOne(r.Items[0])
}

func cmdImport(c *ctx, args []string) error {
	fs := newFlags("import")
	dryRun := fs.Bool("dry-run", false, "書き込まずに、作成される予定の項目を表示する")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if len(rest) > 0 {
		return usagef("引数が多すぎます: %s（入力は標準入力から渡してください）", strings.Join(rest, " "))
	}
	r, err := c.app.Import(c.stdin, *dryRun)
	if err != nil {
		return err
	}
	if err := c.printList(r.Items, false); err != nil || c.json {
		return err
	}
	if *dryRun {
		fmt.Fprintf(c.stdout, "%d件を取り込む予定です（--dry-run のため書き込んでいません）\n", len(r.Items))
	} else {
		fmt.Fprintf(c.stdout, "%d件を取り込みました\n", len(r.Items))
	}
	return nil
}

// ---- tag ----

func cmdTag(c *ctx, args []string) error {
	if len(args) == 0 {
		return usagef("tag のあとに create / ls / edit / rm を指定してください")
	}
	switch args[0] {
	case "create":
		return cmdTagCreate(c, args[1:])
	case "ls":
		return cmdTagLs(c, args[1:])
	case "edit":
		return cmdTagEdit(c, args[1:])
	case "rm":
		return cmdTagRm(c, args[1:])
	case "-h", "--help":
		c.printUsage()
		return nil
	}
	return usagef("知らない tag のコマンドです: %s（create / ls / edit / rm）", args[0])
}

func tagFlags(name string) (*pflag.FlagSet, func() app.TagParams) {
	fs := newFlags(name)
	desc := fs.StringP("description", "d", "", "説明")
	color := fs.String("color", "", "色")
	prefix := fs.String("prefix", "", "接頭辞のテンプレート")
	return fs, func() app.TagParams {
		var p app.TagParams
		if fs.Changed("description") {
			p.Description = desc
		}
		if fs.Changed("color") {
			p.Color = color
		}
		if fs.Changed("prefix") {
			p.Prefix = prefix
		}
		return p
	}
}

func tagName(rest []string) (string, error) {
	switch {
	case len(rest) == 0:
		return "", usagef("タグ名を指定してください")
	case len(rest) > 1:
		return "", usagef("引数が多すぎます: %s", strings.Join(rest[1:], " "))
	}
	return rest[0], nil
}

func cmdTagCreate(c *ctx, args []string) error {
	fs, params := tagFlags("tag create")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	name, err := tagName(rest)
	if err != nil {
		return err
	}
	tg, err := c.app.TagCreate(name, params())
	if err != nil {
		return err
	}
	return c.printTagResult(tg, "タグ %s を登録しました")
}

func cmdTagEdit(c *ctx, args []string) error {
	fs, params := tagFlags("tag edit")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	name, err := tagName(rest)
	if err != nil {
		return err
	}
	p := params()
	if p.Description == nil && p.Color == nil && p.Prefix == nil {
		return usagef("変更する内容を指定してください（-d、--color、--prefix）")
	}
	tg, err := c.app.TagEdit(name, p)
	if err != nil {
		return err
	}
	return c.printTagResult(tg, "タグ %s を変更しました")
}

func cmdTagRm(c *ctx, args []string) error {
	fs := newFlags("tag rm")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	name, err := tagName(rest)
	if err != nil {
		return err
	}
	tg, err := c.app.TagRemove(name)
	if err != nil {
		return err
	}
	return c.printTagResult(tg, "タグ %s を消しました")
}

func cmdTagLs(c *ctx, args []string) error {
	fs := newFlags("tag ls")
	rest, help, err := c.parse(fs, args)
	if help || err != nil {
		return err
	}
	if len(rest) > 0 {
		return usagef("引数が多すぎます: %s", strings.Join(rest, " "))
	}
	usages, err := c.app.Tags()
	if err != nil {
		return err
	}
	if c.json {
		for _, u := range usages {
			b, err := tagWithCount(u)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.stdout, "%s\n", b)
		}
		return nil
	}
	fmt.Fprint(c.stdout, formatTagTable(usages))
	return nil
}

// tagWithCount はタグのJSONの末尾に "count" を加える。
func tagWithCount(u app.TagUsage) ([]byte, error) {
	b, err := model.Encode(u.Tag)
	if err != nil {
		return nil, err
	}
	b = b[:len(b)-1]
	return append(b, fmt.Sprintf(`,"count":%d}`, u.Count)...), nil
}

// ---- 出力 ----

func (c *ctx) printOne(it *model.Item) error {
	if c.json {
		return c.writeJSON(it)
	}
	fmt.Fprint(c.stdout, formatTable([]*model.Item{it}, now()))
	return nil
}

func (c *ctx) printList(items []*model.Item, withCount bool) error {
	if c.json {
		b, err := model.EncodeItems(items)
		if err != nil {
			return err
		}
		_, err = c.stdout.Write(b)
		return err
	}
	if len(items) > 0 {
		fmt.Fprint(c.stdout, formatTable(items, now()))
	}
	if withCount {
		fmt.Fprintf(c.stdout, "%d件\n", len(items))
	}
	return nil
}

func (c *ctx) printTagResult(tg *model.Tag, msg string) error {
	if c.json {
		return c.writeJSON(tg)
	}
	fmt.Fprintf(c.stdout, msg+"\n", tg.Name)
	return nil
}

func (c *ctx) writeJSON(v any) error {
	b, err := model.Encode(v)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "%s\n", b)
	return nil
}
