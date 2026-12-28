package language

import "testing"

func TestTags(t *testing.T) {
	for in, want := range map[string]string{"zh-cn": "zh-CN", "ZH-hant-tw": "zh-Hant-TW", "en": "en", "es-419": "es-419", "de-DE-u-co-phonebk": "de-DE", "und": "und"} {
		if got := Make(in).String(); got != want {
			t.Errorf("Make(%q) = %s, not %s", in, got, want)
		}
	}
	for _, bad := range []string{"", "c", "posix", "7a", "中文"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q is no tag", bad)
		}
	}
	m := NewMatcher([]Tag{Make("en"), Make("zh-Hans"), Make("zh-TW")})
	for _, c := range []struct {
		want []string
		at   int
		c    Confidence
	}{{[]string{"zh-CN"}, 1, High}, {[]string{"zh-HK"}, 2, High}, {[]string{"en-AU", "zh-CN"}, 0, High}, {[]string{"ru", "zh-TW"}, 2, Exact}, {[]string{"ru"}, 0, No}} {
		var want []Tag
		for _, s := range c.want {
			want = append(want, Make(s))
		}
		if _, at, conf := m.Match(want...); at != c.at || conf != c.c {
			t.Errorf("%v matches %d (%d), not %d (%d)", c.want, at, conf, c.at, c.c)
		}
	}
	if s, _ := Make("ar-EG").Script(); s.String() != "Arab" {
		t.Error(s)
	}
	if s, _ := Make("zh-HK").Script(); s.String() != "Hant" {
		t.Error(s)
	}
}
