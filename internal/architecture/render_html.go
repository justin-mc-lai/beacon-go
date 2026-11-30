package architecture

import (
	"fmt"
	"html"
	"strings"
)

// RenderOptions carries the view identity and the requirement-tree link base.
type RenderOptions struct {
	Version  string
	Hash     string
	TreeHref string   // e.g. "../../tree/v0.0.1/index.html"; empty -> "#node"
	HomeHref string   // link back to the tree workbench root, e.g. "/"
	Warnings []string // validation findings shown as a banner (e.g. stale mappings)
}

func nodeHref(opts RenderOptions, nodeID string) string {
	if opts.TreeHref == "" {
		return "#" + nodeID
	}
	return opts.TreeHref + "#" + nodeID
}

// RenderHTML renders a self-contained, static architecture view. It is a
// derived support view (never requirement truth): entities/relations with
// requirement-node drill-down links into the tree workspace.
func RenderHTML(m Model, opts RenderOptions) []byte {
	m = m.normalized()
	byID := map[string]Entity{}
	for _, e := range m.Entities {
		byID[e.ID] = e
	}
	outRel := map[string][]Relation{}
	inRel := map[string][]Relation{}
	for _, r := range m.Relations {
		outRel[r.From] = append(outRel[r.From], r)
		inRel[r.To] = append(inRel[r.To], r)
	}
	byEntity := map[string][]Mapping{}
	for _, mp := range m.Mappings {
		byEntity[mp.EntityID] = append(byEntity[mp.EntityID], mp)
	}

	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<!-- architecture source: %s -->\n", html.EscapeString(opts.Hash))
	b.WriteString("<title>Architecture</title><style>\n")
	b.WriteString("body{font:14px/1.6 -apple-system,Segoe UI,sans-serif;margin:0;color:#1f2328;background:#fafbfc}")
	b.WriteString("header{padding:16px 24px;border-bottom:1px solid #d0d7de;background:#fff}")
	b.WriteString("main{display:grid;grid-template-columns:260px minmax(0,1fr);gap:24px;padding:24px}")
	b.WriteString("nav a{display:block;padding:4px 8px;color:#1f2328;text-decoration:none;border-radius:6px}")
	b.WriteString("nav a:hover{background:#eaeef2}nav .k{color:#57606a;font-size:12px}")
	b.WriteString("section{border:1px solid #d0d7de;border-radius:8px;padding:16px;margin-bottom:16px;background:#fff}")
	b.WriteString("h2{margin:0 0 4px;font-size:16px}.muted{color:#57606a;font-size:12px}")
	b.WriteString("code{background:#eff1f3;border-radius:4px;padding:1px 4px;font-size:12px}")
	b.WriteString(".rel li,.map li{margin:2px 0}a.node{color:#0969da}.warn{border:1px solid #efd4ad;background:#fffaf1;color:#8a5a12;border-radius:8px;padding:8px 12px;margin:0 24px 0;font-size:12px}</style></head><body>\n")
	fmt.Fprintf(&b, "<header><strong>Architecture</strong> · %s · entities %d · relations %d · mappings %d",
		html.EscapeString(opts.Version), len(m.Entities), len(m.Relations), len(m.Mappings))
	if opts.HomeHref != "" {
		fmt.Fprintf(&b, " · <a href=\"%s\">需求树视图</a>", html.EscapeString(opts.HomeHref))
	}
	fmt.Fprintf(&b, "<br><span class=\"muted\">source hash <code>%s</code></span></header>\n", html.EscapeString(opts.Hash))
	if len(opts.Warnings) > 0 {
		b.WriteString("<div class=\"warn\">")
		for _, w := range opts.Warnings {
			fmt.Fprintf(&b, "<div>%s</div>", html.EscapeString(w))
		}
		b.WriteString("</div>")
	}
	b.WriteString("<main><nav>\n")
	for _, e := range m.Entities {
		fmt.Fprintf(&b, "<a href=\"#entity-%s\">%s <span class=\"k\">%s · %s</span></a>\n",
			html.EscapeString(e.ID), html.EscapeString(e.Name), html.EscapeString(e.Kind), html.EscapeString(string(e.State)))
	}
	b.WriteString("</nav><div>\n")
	for _, e := range m.Entities {
		fmt.Fprintf(&b, "<section id=\"entity-%s\">\n", html.EscapeString(e.ID))
		fmt.Fprintf(&b, "<h2>%s</h2><div class=\"muted\">%s · %s · <code>%s</code>", html.EscapeString(e.Name), html.EscapeString(e.Kind), html.EscapeString(string(e.State)), html.EscapeString(e.ID))
		if e.Source != "" {
			fmt.Fprintf(&b, " · source %s", html.EscapeString(e.Source))
		}
		b.WriteString("</div>\n")
		if rels := outRel[e.ID]; len(rels) > 0 {
			b.WriteString("<div class=\"muted\">outbound</div><ul class=\"rel\">")
			for _, r := range rels {
				fmt.Fprintf(&b, "<li>%s → <a href=\"#entity-%s\">%s</a> (%s)</li>", html.EscapeString(r.Kind), html.EscapeString(r.To), html.EscapeString(r.To), html.EscapeString(string(r.State)))
			}
			b.WriteString("</ul>")
		}
		if rels := inRel[e.ID]; len(rels) > 0 {
			b.WriteString("<div class=\"muted\">inbound</div><ul class=\"rel\">")
			for _, r := range rels {
				fmt.Fprintf(&b, "<li><a href=\"#entity-%s\">%s</a> → %s (%s)</li>", html.EscapeString(r.From), html.EscapeString(r.From), html.EscapeString(r.Kind), html.EscapeString(string(r.State)))
			}
			b.WriteString("</ul>")
		}
		if maps := byEntity[e.ID]; len(maps) > 0 {
			b.WriteString("<div class=\"muted\">requirement nodes</div><ul class=\"map\">")
			for _, mp := range maps {
				fmt.Fprintf(&b, "<li><a class=\"node\" href=\"%s\">%s</a> (%s)</li>", html.EscapeString(nodeHref(opts, mp.NodeID)), html.EscapeString(mp.NodeID), html.EscapeString(string(mp.State)))
			}
			b.WriteString("</ul>")
		}
		b.WriteString("</section>\n")
	}
	b.WriteString("</div></main></body></html>\n")
	return []byte(b.String())
}
