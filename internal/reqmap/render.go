// Package reqmap renders the single static, human-facing requirement map:
// goal, module cards, architecture lanes and progressive requirement detail.
// It is a derived read-only view; the canonical intent tree stays the only
// requirement authority.
package reqmap

import (
	"fmt"
	"html"
	"sort"
	"strings"
	"unicode/utf8"

	"beacon-go/internal/architecture"
	"beacon-go/internal/intenttree"
)

// Options carries the view identity and the optional architecture support model.
type Options struct {
	Version              string
	SourceHash           string
	Architecture         *architecture.Model
	ArchitectureWarnings []string
	GateVerdicts         map[string][]intenttree.GateVerdictStatus
	TreeHref             string
}

type lane struct {
	title string
	kinds map[intenttree.Kind]bool
	limit int
}

// Render writes one self-contained HTML document. No network, server or
// external asset is required.
func Render(idx intenttree.Index, bodies map[string]intenttree.Node, opts Options) []byte {
	idx = intenttree.SortedIndex(idx)
	children := map[string][]intenttree.IndexEntry{}
	for _, n := range idx.Nodes {
		children[n.ParentID] = append(children[n.ParentID], n)
	}
	for k := range children {
		sort.Slice(children[k], func(i, j int) bool { return children[k][i].Path < children[k][j].Path })
	}
	root := bodies[idx.RootID]
	title := strings.TrimSpace(root.Title)
	if title == "" {
		title = "需求地图"
	}
	goal := strings.TrimSpace(root.Intent)
	if goal == "" {
		goal = firstLine(root.Doc)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">")
	fmt.Fprintf(&b, "<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">")
	fmt.Fprintf(&b, "<title>%s · 需求地图</title><style>%s</style></head><body>\n", esc(title), css)
	b.WriteString(`<div class="page">`)
	fmt.Fprintf(&b, `<header class="hero"><p class="eyebrow">需求地图 · %s</p><h1>%s</h1>`, esc(idx.Version), esc(title))
	if goal != "" {
		fmt.Fprintf(&b, `<p class="goal">%s</p>`, esc(goal))
	}
	modules, features, points := countKinds(idx)
	fmt.Fprintf(&b, `<p class="meta">%d 个模块 · %d 个功能 · %d 个需求点 · %s</p>`, modules, features, points, esc(overallStatus(idx)))
	if opts.TreeHref != "" {
		fmt.Fprintf(&b, `<p class="map-jump"><a href="%s">细节三栏 ↗</a></p>`, esc(opts.TreeHref))
	}
	b.WriteString(`</header>`)

	writeArchitecture(&b, opts.Architecture, bodies)

	b.WriteString(`<main id="requirements"><h2>项目由这些部分组成</h2>`)
	top := children[idx.RootID]
	if len(top) == 0 {
		top = idx.Nodes
	}
	if len(top) == 0 {
		b.WriteString(`<p class="empty">还没有需求节点。</p>`)
	}
	for _, n := range top {
		if n.Kind == intenttree.KindIntent {
			continue
		}
		writeNode(&b, n, bodies, children, 0, opts.TreeHref)
	}
	b.WriteString(`</main>`)
	writeAudit(&b, idx, bodies, opts)
	fmt.Fprintf(&b, `</div><script>%s</script></body></html>`+"\n", js)
	return []byte(b.String())
}

func writeNode(b *strings.Builder, n intenttree.IndexEntry, bodies map[string]intenttree.Node, children map[string][]intenttree.IndexEntry, depth int, treeHref string) {
	body := bodies[n.ID]
	class := "node"
	switch n.Kind {
	case intenttree.KindModule:
		class += " module"
	case intenttree.KindFeature:
		class += " feature"
	default:
		class += " point"
	}
	fmt.Fprintf(b, `<details class="%s" id="node-%s" data-node="%s"><summary>`, class, esc(n.ID), esc(n.ID))
	fmt.Fprintf(b, `<span class="node-title">%s</span>`, esc(n.Title))
	if s := nodeSummary(body); s != "" {
		fmt.Fprintf(b, `<span class="node-summary">%s</span>`, esc(s))
	}
	if n.Status != intenttree.StatusDraft {
		fmt.Fprintf(b, `<span class="pill">%s</span>`, esc(plainStatus(n.Status)))
	}
	b.WriteString(`</summary><div class="node-body">`)
	if treeHref != "" {
		fmt.Fprintf(b, `<p class="jump-link"><a href="%s#%s">查看细节三栏 ↗</a></p>`, esc(treeHref), esc(n.ID))
	}
	if n.Kind == intenttree.KindFeature && strings.TrimSpace(body.Doc) != "" {
		writeParagraphs(b, body.Doc)
	} else if n.Kind == intenttree.KindTouchpoint && body.Intent != "" {
		fmt.Fprintf(b, `<p class="intent">%s</p>`, esc(body.Intent))
	}
	if len(body.ACs) > 0 {
		b.WriteString(`<h3>验收点</h3><ul class="acs">`)
		for _, ac := range body.ACs {
			fmt.Fprintf(b, `<li>%s</li>`, esc(ac.Text))
		}
		b.WriteString(`</ul>`)
	}
	if body.Verification != nil {
		fmt.Fprintf(b, `<p class="verify-kind">验收方式：%s</p>`, esc(verificationLabel(body.Verification.Type)))
	}
	for _, c := range children[n.ID] {
		writeNode(b, c, bodies, children, depth+1, treeHref)
	}
	b.WriteString(`</div></details>`)
}

func writeArchitecture(b *strings.Builder, m *architecture.Model, bodies map[string]intenttree.Node) {
	if m == nil || len(m.Entities) == 0 {
		return
	}
	mapped := map[string][]string{}
	for _, mp := range m.Mappings {
		mapped[mp.EntityID] = append(mapped[mp.EntityID], mp.NodeID)
	}
	lanes := []lane{
		{title: "入口", kinds: map[intenttree.Kind]bool{"app": true}, limit: 1},
		{title: "核心流程", kinds: map[intenttree.Kind]bool{"service": true, "component": true}, limit: 3},
		{title: "数据", kinds: map[intenttree.Kind]bool{"store": true}, limit: 2},
		{title: "外部依赖", kinds: map[intenttree.Kind]bool{"external": true}, limit: 2},
	}
	byLane := make([][]architecture.Entity, len(lanes))
	var core []architecture.Entity
	for _, e := range m.Entities {
		placed := false
		for i, l := range lanes {
			if l.kinds[intenttree.Kind(e.Kind)] {
				byLane[i] = append(byLane[i], e)
				placed = true
				break
			}
		}
		if !placed {
			core = append(core, e)
		}
	}
	byLane[1] = append(byLane[1], core...)

	b.WriteString(`<section class="architecture"><h2>它是怎么组成的</h2><p class="lede">点带需求数量的方块，看它支撑哪些需求。</p><div class="lanes">`)
	hidden := 0
	total := 0
	for i, l := range lanes {
		sort.SliceStable(byLane[i], func(a, b int) bool {
			x, y := byLane[i][a], byLane[i][b]
			if len(mapped[x.ID]) != len(mapped[y.ID]) {
				return len(mapped[x.ID]) > len(mapped[y.ID])
			}
			return x.Name < y.Name
		})
		shown := byLane[i]
		if len(m.Entities) > 8 && len(shown) > l.limit {
			hidden += len(shown) - l.limit
			shown = shown[:l.limit]
		}
		total += len(shown)
		fmt.Fprintf(b, `<div class="lane"><h3>%s</h3>`, esc(l.title))
		for _, e := range shown {
			writeArchBox(b, e, mapped[e.ID], bodies)
		}
		if len(shown) == 0 {
			b.WriteString(`<p class="lane-empty">暂无</p>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div>`)
	if hidden > 0 {
		fmt.Fprintf(b, `<p class="more">另有 %d 个组件收在页面末尾的“系统详情”里。</p>`, hidden)
	}
	if total > 0 {
		b.WriteString(`<button type="button" class="clear-filter" data-clear-filter hidden>清除架构筛选</button>`)
	}
	b.WriteString(`</section>`)
}

func writeArchBox(b *strings.Builder, e architecture.Entity, nodeIDs []string, bodies map[string]intenttree.Node) {
	label := strings.TrimSpace(e.Name)
	if label == "" {
		label = e.ID
	}
	if len(nodeIDs) == 0 {
		fmt.Fprintf(b, `<div class="arch-box static"><span>%s</span></div>`, esc(label))
		return
	}
	fmt.Fprintf(b, `<button type="button" class="arch-box" data-rel="%s" aria-pressed="false"><span>%s</span><small>%d 个需求</small></button>`,
		esc(strings.Join(nodeIDs, " ")), esc(label), len(nodeIDs))
}

func writeAudit(b *strings.Builder, idx intenttree.Index, bodies map[string]intenttree.Node, opts Options) {
	b.WriteString(`<details class="audit"><summary>系统详情（工程与审计）</summary><div class="audit-body">`)
	b.WriteString(`<h3>身份</h3><dl class="facts">`)
	fmt.Fprintf(b, `<dt>需求版本</dt><dd>%s</dd>`, esc(idx.Version))
	fmt.Fprintf(b, `<dt>来源哈希</dt><dd><code>%s</code></dd>`, esc(opts.SourceHash))
	fmt.Fprintf(b, `<dt>节点数</dt><dd>%d</dd>`, len(idx.Nodes))
	b.WriteString(`</dl>`)
	if opts.Architecture != nil {
		fmt.Fprintf(b, `<h3>架构模型</h3><dl class="facts"><dt>实体</dt><dd>%d</dd><dt>关系</dt><dd>%d</dd><dt>映射</dt><dd>%d</dd></dl>`,
			len(opts.Architecture.Entities), len(opts.Architecture.Relations), len(opts.Architecture.Mappings))
		if len(opts.ArchitectureWarnings) > 0 {
			b.WriteString(`<h3>告警</h3><ul class="warnings">`)
			for _, w := range opts.ArchitectureWarnings {
				fmt.Fprintf(b, `<li>%s</li>`, esc(w))
			}
			b.WriteString(`</ul>`)
		}
	}

	b.WriteString(`<h3>节点</h3><div class="table-wrap"><table><thead><tr><th>标题</th><th>类型</th><th>状态</th><th>ID</th><th>指纹</th></tr></thead><tbody>`)
	for _, n := range idx.Nodes {
		fmt.Fprintf(b, `<tr><td>%s</td><td>%s</td><td>%s</td><td><code>%s</code></td><td><code>%s</code></td></tr>`,
			esc(n.Title), esc(string(n.Kind)), esc(string(n.Status)), esc(n.ID), esc(shortHash(n.Fingerprint)))
	}
	b.WriteString(`</tbody></table></div>`)

	b.WriteString(`<div class="gate-panel"><h3>Gate 判定</h3><div class="table-wrap"><table><thead><tr><th>需求</th><th>Gate</th><th>判定</th><th>reason code</th></tr></thead><tbody>`)
	titles := map[string]string{}
	for _, n := range idx.Nodes {
		titles[n.ID] = n.Title
	}
	if len(opts.GateVerdicts) == 0 {
		b.WriteString(`<tr><td>全部节点</td><td>gate</td><td>未评估</td><td></td></tr>`)
	}
	for id, verdicts := range opts.GateVerdicts {
		for _, v := range verdicts {
			fmt.Fprintf(b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
				esc(titles[id]), esc(v.GateType), esc(v.Verdict), esc(strings.Join(v.ReasonCodes, ", ")))
		}
	}
	b.WriteString(`</tbody></table></div></div>`)

	if opts.Architecture != nil {
		b.WriteString(`<h3>全部组件</h3><div class="table-wrap"><table><thead><tr><th>名称</th><th>类型</th><th>状态</th><th>来源</th><th>ID</th></tr></thead><tbody>`)
		for _, e := range opts.Architecture.Entities {
			fmt.Fprintf(b, `<tr><td>%s</td><td>%s</td><td>%s</td><td><code>%s</code></td><td><code>%s</code></td></tr>`,
				esc(e.Name), esc(e.Kind), esc(string(e.State)), esc(e.Source), esc(e.ID))
		}
		b.WriteString(`</tbody></table></div>`)

		if len(opts.Architecture.Relations) > 0 {
			b.WriteString(`<h3>关系</h3><div class="table-wrap"><table><thead><tr><th>从</th><th>到</th><th>类型</th><th>状态</th></tr></thead><tbody>`)
			for _, r := range opts.Architecture.Relations {
				fmt.Fprintf(b, `<tr><td><code>%s</code></td><td><code>%s</code></td><td>%s</td><td>%s</td></tr>`,
					esc(r.From), esc(r.To), esc(r.Kind), esc(string(r.State)))
			}
			b.WriteString(`</tbody></table></div>`)
		}

		if len(opts.Architecture.Mappings) > 0 {
			b.WriteString(`<h3>需求映射</h3><div class="table-wrap"><table><thead><tr><th>组件</th><th>需求节点</th><th>标题</th><th>状态</th></tr></thead><tbody>`)
			for _, mp := range opts.Architecture.Mappings {
				title := ""
				if n, ok := bodies[mp.NodeID]; ok {
					title = n.Title
				}
				fmt.Fprintf(b, `<tr><td><code>%s</code></td><td><code>%s</code></td><td>%s</td><td>%s</td></tr>`,
					esc(mp.EntityID), esc(mp.NodeID), esc(title), esc(string(mp.State)))
			}
			b.WriteString(`</tbody></table></div>`)
		}
	}
	b.WriteString(`</div></details>`)
}

func writeParagraphs(b *strings.Builder, doc string) {
	for _, p := range strings.Split(strings.TrimSpace(doc), "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		fmt.Fprintf(b, `<p>%s</p>`, esc(strings.ReplaceAll(p, "\n", " ")))
	}
}

func nodeSummary(n intenttree.Node) string {
	if s := firstLine(n.Intent); s != "" {
		return s
	}
	if n.Kind == intenttree.KindModule || n.Kind == intenttree.KindFeature {
		return firstLine(n.Doc)
	}
	return ""
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"### ", "## ", "# ", "> ", "- ", "* "} {
			line = strings.TrimPrefix(line, prefix)
		}
		if line == "" {
			continue
		}
		if i := strings.IndexAny(line, "。.!?！？"); i >= 0 {
			_, size := utf8.DecodeRuneInString(line[i:])
			line = line[:i+size]
		}
		r := []rune(line)
		if len(r) > 96 {
			line = string(r[:96]) + "…"
		}
		return line
	}
	return ""
}

func countKinds(idx intenttree.Index) (modules, features, points int) {
	for _, n := range idx.Nodes {
		switch n.Kind {
		case intenttree.KindModule:
			modules++
		case intenttree.KindFeature:
			features++
		case intenttree.KindTouchpoint:
			points++
		}
	}
	return
}

func overallStatus(idx intenttree.Index) string {
	if len(idx.Nodes) == 0 {
		return "空树"
	}
	allDraft := true
	for _, n := range idx.Nodes {
		if n.Status != intenttree.StatusDraft && n.Status != intenttree.StatusChangePending {
			allDraft = false
			break
		}
	}
	if allDraft {
		return "需求待确认"
	}
	return "需求已进入交付"
}

func plainStatus(s intenttree.Status) string {
	switch s {
	case intenttree.StatusDraft:
		return "待确认"
	case intenttree.StatusChangePending:
		return "变更待处理"
	case intenttree.StatusFrozen:
		return "已确认"
	case intenttree.StatusImplemented:
		return "开发中"
	case intenttree.StatusVerified:
		return "待验收"
	case intenttree.StatusDelivered:
		return "已验收"
	case intenttree.StatusDeprecated:
		return "已废弃"
	}
	return string(s)
}

func verificationLabel(t string) string {
	if t == "test" {
		return "自动测试"
	}
	if t == "manual" {
		return "人工检查"
	}
	return t
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func esc(s string) string { return html.EscapeString(s) }

const css = `
:root{--ink:#1f2933;--muted:#667085;--line:#e4e7ec;--bg:#fbfaf7;--card:#fff;--accent:#2f6f4e;--accent-soft:#eef6f1;--warn:#8a5a12}
*{box-sizing:border-box}
html{scroll-behavior:smooth}
body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.7 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Hiragino Sans GB",sans-serif}
.page{max-width:980px;margin:0 auto;padding:56px 24px 72px}
.hero{padding:0 0 28px;border-bottom:1px solid var(--line)}
.eyebrow{margin:0 0 10px;color:var(--muted);font-size:13px;letter-spacing:.08em}
h1{font-size:clamp(30px,5vw,44px);line-height:1.2;margin:0 0 12px;letter-spacing:-.02em}
.goal{font-size:18px;color:#344054;margin:0 0 12px;max-width:72ch}
.meta{margin:0;color:var(--muted);font-size:14px}
.map-jump{margin:12px 0 0}
.map-jump a{color:var(--accent);text-decoration:none;font-size:14px;border-bottom:1px solid #b7d7c5}
.map-jump a:hover{color:#17412c}
.jump-link{margin:2px 0 10px;font-size:13px}
.jump-link a{color:var(--muted);text-decoration:none}
.jump-link a:hover{color:var(--accent);text-decoration:underline}
h2{font-size:21px;margin:40px 0 6px;letter-spacing:-.01em}
.lede{margin:0 0 18px;color:var(--muted);font-size:14px}
.lanes{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
.lane{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:14px}
.lane h3{margin:0 0 10px;font-size:13px;color:var(--muted);font-weight:600}
.lane-empty{margin:0;color:#98a2b3;font-size:13px}
.arch-box{display:block;width:100%;text-align:left;margin:0 0 8px;padding:10px 12px;border:1px solid var(--line);border-radius:10px;background:#fcfcfb;font:inherit;color:var(--ink);cursor:pointer}
.arch-box span{display:block;font-weight:600;font-size:14px;line-height:1.4}
.arch-box small{display:block;margin-top:3px;color:var(--muted);font-size:12px}
.arch-box:hover{border-color:#b7d7c5;background:var(--accent-soft)}
.arch-box[aria-pressed="true"]{border-color:var(--accent);background:var(--accent-soft);box-shadow:0 0 0 2px #d8eadf inset}
.arch-box.static{cursor:default;background:#fafafa}
.arch-box.static:hover{border-color:var(--line);background:#fafafa}
.more{margin:12px 0 0;color:var(--muted);font-size:13px}
.clear-filter{margin-top:12px;border:1px solid var(--line);background:#fff;border-radius:8px;padding:6px 10px;font:inherit;font-size:13px;cursor:pointer}
.clear-filter:hover{background:var(--accent-soft)}
main{padding-top:8px}
details.node{background:var(--card);border:1px solid var(--line);border-radius:14px;margin:12px 0;overflow:hidden}
details.node>summary{display:grid;grid-template-columns:minmax(0,1fr) auto;grid-template-areas:"title pill" "summary pill";gap:2px 12px;align-items:center;padding:16px 18px;cursor:pointer;list-style:none}
details.node>summary::-webkit-details-marker{display:none}
details.node>summary:focus-visible{outline:2px solid var(--accent);outline-offset:-2px}
.node-title{grid-area:title;font-weight:650;font-size:17px;line-height:1.35}
.node-summary{grid-area:summary;color:var(--muted);font-size:14px}
.pill{grid-area:pill;align-self:start;white-space:nowrap;font-size:12px;color:#475467;border:1px solid var(--line);border-radius:999px;padding:2px 9px;background:#fafafa}
details.node[open]>summary{border-bottom:1px solid var(--line);background:#fcfcfa}
.node-body{padding:2px 18px 16px}
details.feature,details.point{border:0;border-top:1px solid var(--line);border-radius:0;margin:0;background:transparent}
details.feature>summary,details.point>summary{padding:12px 0}
details.feature>summary .node-title,details.point>summary .node-title{font-size:15px;font-weight:600}
details.feature .node-body,details.point .node-body{padding:0 0 12px 14px;border-left:2px solid var(--accent-soft);margin-left:2px}
details.point .node-body{padding-left:14px}
.intent{margin:6px 0 6px;color:#344054}
h3{font-size:13px;color:var(--muted);margin:14px 0 4px;font-weight:600}
ul.acs{margin:4px 0 6px;padding-left:20px}
ul.acs li{margin:3px 0}
.verify-kind{margin:4px 0 0;color:var(--muted);font-size:13px}
.empty{color:var(--muted)}
.audit{margin-top:48px;border-top:1px solid var(--line);padding-top:16px;color:var(--muted);font-size:13px}
.audit>summary{cursor:pointer;font-weight:600;color:#475467}
.audit-body{padding-top:8px}
.audit h3{margin-top:18px}
.facts{display:grid;grid-template-columns:120px 1fr;gap:4px 12px;margin:8px 0}
.facts dt{color:#98a2b3}
.facts dd{margin:0;word-break:break-all}
code{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;background:#f2f4f7;border-radius:4px;padding:1px 4px}
.table-wrap{overflow-x:auto}
table{border-collapse:collapse;width:100%;margin:6px 0 12px;font-size:12px}
th,td{text-align:left;border-bottom:1px solid var(--line);padding:6px 8px;vertical-align:top}
th{color:var(--muted);font-weight:500}
.warnings{margin:4px 0 8px;padding-left:20px;color:var(--warn)}
body.filtering details.node{opacity:.35}
body.filtering details.node.hit,body.filtering details.node.has-hit{opacity:1}
body.filtering details.node.hit>summary{background:var(--accent-soft);box-shadow:0 0 0 2px #cfe4d8 inset}
@media (max-width:820px){.lanes{grid-template-columns:repeat(2,minmax(0,1fr))}.page{padding:36px 18px 56px}}
@media (max-width:520px){.lanes{grid-template-columns:1fr}details.node>summary{grid-template-columns:1fr;grid-template-areas:"title" "summary" "pill";gap:4px}.pill{justify-self:start}}
@media print{.clear-filter,.arch-box small{display:none}.page{max-width:none;padding:0}details.node{break-inside:avoid}.audit{display:none}}
`

const js = `
(function(){
  function openAncestors(el){var p=el.parentElement;while(p){if(p.tagName==='DETAILS'){p.open=true;}p=p.parentElement;}}
  function mark(el){el.classList.add('hit');var p=el.parentElement;while(p){if(p.classList&&p.classList.contains('node')){p.classList.add('has-hit');}p=p.parentElement;}}
  function clear(){document.body.classList.remove('filtering');document.querySelectorAll('.hit,.has-hit').forEach(function(el){el.classList.remove('hit','has-hit');});document.querySelectorAll('.arch-box[data-rel]').forEach(function(b){b.setAttribute('aria-pressed','false');});var c=document.querySelector('[data-clear-filter]');if(c){c.hidden=true;}}
  document.querySelectorAll('.arch-box[data-rel]').forEach(function(btn){
    btn.addEventListener('click',function(){
      var on=btn.getAttribute('aria-pressed')!=='true';
      clear();
      if(!on){return;}
      btn.setAttribute('aria-pressed','true');
      document.body.classList.add('filtering');
      var first=null;
      btn.getAttribute('data-rel').split(/\s+/).forEach(function(id){
        if(!id){return;}
        document.querySelectorAll('[data-node="'+id+'"]').forEach(function(el){mark(el);openAncestors(el);if(!first){first=el;}});
      });
      var c=document.querySelector('[data-clear-filter]');if(c){c.hidden=false;}
      if(first){first.scrollIntoView({block:'center',behavior:'smooth'});}
    });
  });
  document.querySelectorAll('[data-clear-filter]').forEach(function(b){b.addEventListener('click',clear);});
  if(location.hash.indexOf('#node-')===0){var el=document.getElementById(location.hash.slice(1));if(el){openAncestors(el);el.scrollIntoView({block:'center'});}}
})();
`
