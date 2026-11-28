package publicapi

import (
	"strings"
	"testing"
)

func TestFindFormEmbeds(t *testing.T) {
	const mark = `[form slug="demo-talebi"]`
	for _, doc := range []string{
		mark, `<p>` + mark + `</p>`, `<p>   [form slug=&#34;demo-talebi&#34;]   </p>`, `<p>Before</p>` + mark + `<p>After</p>`,
	} {
		refs := findFormEmbeds(doc)
		if len(refs) != 1 || refs[0].slug != "demo-talebi" || !strings.Contains(doc[refs[0].from:refs[0].to], "[form") {
			t.Errorf("findFormEmbeds(%q) = %v", doc, refs)
		}
	}
	for _, doc := range []string{
		"<p>unchanged</p>", `<a href="/test">` + mark + `</a>`, `<pre><p>` + mark + `</p></pre>`, `<code>` + mark + `</code>`,
		`<p>Example: ` + mark + `</p>`, `<p>` + mark + `<br>also text</p>`, `<img alt='[form slug="demo-talebi"]'>`,
		`<p>[form slug="https://other.example"]</p>`, `<!-- ` + mark + ` -->`,
	} {
		if refs := findFormEmbeds(doc); len(refs) != 0 {
			t.Errorf("unexpected shortcode in %q", doc)
		}
	}
}
