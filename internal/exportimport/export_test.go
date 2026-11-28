package exportimport

import (
	"strings"
	"testing"
)

func TestGhostExportHTMLAndTaxonomy(t *testing.T) {
	result, err := Parse("ghost", []byte(`{"db":[{"data":{
		"posts":[{"id":"a","title":"Hello","slug":"hello","html":"<p>Hello <img src=\"__GHOST_URL__/content/p.png\"></p>","type":"post","feature_image":"/cover.jpg"},{"id":"b","type":"page"}],
		"tags":[{"id":1,"name":"Release"},{"id":2,"name":"#internal","visibility":"internal"}],
		"posts_tags":[{"post_id":"a","tag_id":1},{"post_id":"a","tag_id":2}],
		"settings":[{"key":"url","value":"https://old.example"}]
	}}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Posts) != 1 || result.Skipped != 1 || strings.Join(result.Posts[0].Tags, ",") != "Release" {
		t.Fatalf("export: %+v", result)
	}
	body := result.Posts[0].HTML
	for _, url := range []string{"https://old.example/content/p.png", "https://old.example/cover.jpg"} {
		if !strings.Contains(body, url) {
			t.Fatalf("missing %s in %s", url, body)
		}
	}
}

func TestGhostEditorBodiesWithoutHTML(t *testing.T) {
	result, err := Parse("ghost", []byte(`{"data":{"posts":[
		{"title":"Modern","lexical":"{\"root\":{\"type\":\"root\",\"children\":[{\"type\":\"heading\",\"tag\":\"h2\",\"children\":[{\"type\":\"text\",\"text\":\"Bold & true\",\"format\":1}]},{\"type\":\"image\",\"src\":\"/pic.png\",\"alt\":\"Alt\"},{\"type\":\"unknown-card\"}]}}"},
		{"title":"Legacy","mobiledoc":"{\"sections\":[[1,\"p\",[[0,[0],1,\"Italic legacy\"]]]],\"markups\":[[\"em\"]]}"}
	]}}`), WebURL("https://old.example"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Posts) != 2 || !strings.Contains(result.Posts[0].HTML, "<h2><strong>Bold &amp; true</strong></h2>") ||
		!strings.Contains(result.Posts[0].HTML, "https://old.example/pic.png") || len(result.Posts[0].Warnings) != 1 ||
		result.Posts[1].HTML != "<p><em>Italic legacy</em></p>" {
		t.Fatalf("editor formats: %+v", result)
	}
}

func TestWordPressExportNamespacesTaxonomyAndSkippedItems(t *testing.T) {
	data := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:w="https://wordpress.org/export/1.2/" xmlns:c="http://purl.org/rss/1.0/modules/content/" xmlns:e="https://wordpress.org/export/1.2/excerpt/">
<channel><link>https://wordpress.example/</link><w:wxr_version>1.2</w:wxr_version>
<item><title><![CDATA[News & Updates]]></title><w:post_type>post</w:post_type><w:status>publish</w:status><w:post_name>caf%C3%A9</w:post_name>
<c:encoded><![CDATA[<!-- wp:paragraph --><p>Body <a href="/about">link</a><img src="photo.png"></p>]]></c:encoded>
<e:encoded><![CDATA[<p>Summary</p>]]></e:encoded>
<category domain="category"><![CDATA[News]]></category><category domain="post_tag"><![CDATA[Release]]></category></item>
<item><w:post_type>attachment</w:post_type></item><item><w:post_type>post</w:post_type><w:status>trash</w:status></item>
</channel></rss>`
	result, err := Parse("wordpress", []byte(data), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Posts) != 1 || result.Skipped != 2 {
		t.Fatalf("export: %+v", result)
	}
	p := result.Posts[0]
	if p.Title != "News & Updates" || p.Slug != "caf%C3%A9" || p.Excerpt != "<p>Summary</p>" ||
		strings.Join(p.Categories, ",") != "News" || strings.Join(p.Tags, ",") != "Release" {
		t.Fatalf("metadata: %+v", p)
	}
	if !strings.Contains(p.HTML, "https://wordpress.example/about") ||
		!strings.Contains(p.HTML, "https://wordpress.example/photo.png") || len(p.Warnings) != 1 {
		t.Fatalf("body: %+v", p)
	}
}

func TestExportRejectsInvalidFiles(t *testing.T) {
	for _, test := range []struct{ format, file string }{
		{"wordpress", "<rss><channel><item><title>RSS feed</title></item></channel></rss>"},
		{"wordpress", "<rss/><rss/>"},
		{"ghost", "{malformed"},
		{"ghost", `{"data":{"posts":[{"title":"Page","type":"page"}]}}`},
		{"other", "{}"},
	} {
		if _, err := Parse(test.format, []byte(test.file), nil); err == nil {
			t.Errorf("accepted invalid %s export: %s", test.format, test.file)
		}
	}
}
