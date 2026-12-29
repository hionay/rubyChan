package quote

import "testing"

func TestLatestQuotePath(t *testing.T) {
	tests := []struct {
		name, html, want string
	}{
		{
			name: "newest quote comes first",
			html: `<nav><a href="/top">Top</a></nav>
<article id="quote-224" class="card">
  <blockquote>&lt;onay&gt; see href=&#34;/quote/1&#34;</blockquote>
  <button type="button" data-copy-link="/quote/224" hidden>Copy link</button>
  <a href="/quote/224" class="permalink"><time>Dec 29, 2026</time></a>
</article>
<article id="quote-223" class="card">
  <a href="/quote/223" class="permalink"><time>Nov 6, 2025</time></a>
</article>`,
			want: "/quote/224",
		},
		{
			name: "no quotes",
			html: `<nav><a href="/top">Top</a></nav>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := latestQuotePath(tt.html)
			if got != tt.want || (err != nil) != (tt.want == "") {
				t.Errorf("latestQuotePath() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}
