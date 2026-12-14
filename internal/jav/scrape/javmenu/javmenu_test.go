package javmenu

import (
	"strings"
	"testing"
	"time"

	"javboss/internal/jav/scrape/metadata"

	"golang.org/x/net/html"
)

func TestParseJavMenuMovieInfoFromFixture(t *testing.T) {
	doc := mustParseJavMenuFixture(t)

	info := parseJavMenuMovieInfo(doc, "https://javmenu.com/IPX-228")
	if info == nil {
		t.Fatal("expected info, got nil")
	}
	if info.Provider != metadata.ProviderJavMenu {
		t.Fatalf("unexpected provider: %s", info.Provider.String())
	}
	if info.Code != "IPX-228" {
		t.Fatalf("unexpected code: %q", info.Code)
	}
	if info.CoverURL != "https://javmenu.com/covers/ipx228.jpg" {
		t.Fatalf("unexpected cover: %q", info.CoverURL)
	}
	if info.Title != "中年オヤジと制服美少女の汗だく唾液みどろ特濃ベロキス性交 岬ななみ" {
		t.Fatalf("unexpected title: %q", info.Title)
	}
	if info.Studio != "ティッシュ" {
		t.Fatalf("unexpected studio: %q", info.Studio)
	}
	if info.Series != "中年オヤジと制服美少女の汗だく唾液みどろ特濃ベロキス性交" {
		t.Fatalf("unexpected series: %q", info.Series)
	}

	wantRelease := time.Date(2018, 11, 13, 0, 0, 0, 0, time.UTC).Unix()
	if info.ReleaseUnix != wantRelease {
		t.Fatalf("unexpected release unix: got %d want %d", info.ReleaseUnix, wantRelease)
	}
	if info.DurationMin != 170 {
		t.Fatalf("unexpected duration: %d", info.DurationMin)
	}

	wantTags := []string{"美少女", "淫亂，真實", "數位馬賽克", "接吻", "校服", "流汗"}
	if len(info.Tags) != len(wantTags) {
		t.Fatalf("unexpected tags length: got %d want %d %#v", len(info.Tags), len(wantTags), info.Tags)
	}
	for i, tag := range wantTags {
		if info.Tags[i] != tag {
			t.Fatalf("unexpected tag at %d: got %q want %q", i, info.Tags[i], tag)
		}
	}

	wantActors := []string{"岬奈奈美", "Actress B"}
	if len(info.Actors) != len(wantActors) {
		t.Fatalf("unexpected actors length: got %d want %d %#v", len(info.Actors), len(wantActors), info.Actors)
	}
	for i, actor := range wantActors {
		if info.Actors[i] != actor {
			t.Fatalf("unexpected actor at %d: got %q want %q", i, info.Actors[i], actor)
		}
	}

	wantSampleImages := []metadata.SampleImage{
		{
			ThumbnailURL: "https://c0.jdbstatic.com/samples/kk/kKdRm_s_0.jpg",
			DetailURL:    "https://c0.jdbstatic.com/samples/kk/kKdRm_l_0.jpg",
		},
		{
			ThumbnailURL: "https://javmenu.com/samples/ipx228_s_1.jpg",
			DetailURL:    "https://javmenu.com/samples/ipx228_l_1.jpg",
		},
	}
	if len(info.SampleImages) != len(wantSampleImages) {
		t.Fatalf("unexpected sample image count: got %d want %d", len(info.SampleImages), len(wantSampleImages))
	}
	for i := range wantSampleImages {
		if info.SampleImages[i] != wantSampleImages[i] {
			t.Fatalf("unexpected sample image at %d: got %#v want %#v", i, info.SampleImages[i], wantSampleImages[i])
		}
	}
}

func TestParseJavMenuCoverURL(t *testing.T) {
	for _, tc := range []struct {
		name, page, want string
	}{
		{"open graph first", `<meta property="og:image" content="https://cdn.test/a.jpg"><video id="seo-main-video" poster="/b.jpg"></video>`, "https://cdn.test/a.jpg"},
		{"main video poster", `<meta property="og:image" content="data:image/png;base64,abc"><video id="seo-main-video" poster="//cdn.test/b.jpg"></video>`, "https://cdn.test/b.jpg"},
		{"twitter fallback", `<meta name="twitter:image" content="/c.jpg">`, "https://mirror.test/c.jpg"},
		{"ignore samples and recommendations", `<a data-fancybox="gallery"><img src="/sample.jpg"></a><video poster="/other.jpg"></video>`, ""},
		{"invalid urls", `<meta property="og:image" content="#"><meta name="twitter:image" content="file:///tmp/image">`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := html.Parse(strings.NewReader(tc.page))
			if err != nil {
				t.Fatal(err)
			}
			if got := parseJavMenuCoverURL(doc, "https://mirror.test/GANA-1688"); got != tc.want {
				t.Fatalf("cover = %q, want %q", got, tc.want)
			}
		})
	}
}

func mustParseJavMenuFixture(t *testing.T) *html.Node {
	t.Helper()

	doc, err := html.Parse(strings.NewReader(`
		<html>
			<head>
				<meta property="og:image" content="/covers/ipx228.jpg">
				<title>IPX-228 中年オヤジと制服美少女の汗だく唾液みどろ特濃ベロキス性交 岬ななみ 免費AV在線看</title>
			</head>
			<body>
				<h1>IPX-228 中年オヤジと制服美少女の汗だく唾液みどろ特濃ベロキス性交 岬ななみ</h1>
				<div class="d-flex flex-wrap">
					<a class="tile-item" href="https://c0.jdbstatic.com/samples/kk/kKdRm_l_0.jpg" data-fancybox="gallery">
						<img src="/images/loading.gif" data-src="https://c0.jdbstatic.com/samples/kk/kKdRm_s_0.jpg">
					</a>
					<a class="tile-item" href="/samples/ipx228_l_1.jpg" data-fancybox="gallery">
						<img src="/samples/ipx228_s_1.jpg">
					</a>
				</div>
				<a class="tile-item" href="/recommendation.jpg">
					<img src="/recommendation-thumb.jpg">
				</a>
				<div class="card rounded">
					<div class="card-body">
						<h2>影片資料</h2>
						<div><span>番號:</span> IPX-228</div>
						<div><span>發佈於:</span> 2018-11-13</div>
						<div><span>時長:</span> 170分鐘</div>
						<div><span>出版:</span> <a href="/studio/tissue">ティッシュ</a></div>
						<div><span>系列:</span> <a href="/series/ipx">中年オヤジと制服美少女の汗だく唾液みどろ特濃ベロキス性交</a></div>
						<div>
							<span>類別:</span>
							<a class="genre" href="/genre/1">美少女</a>
							<a class="genre" href="/genre/2">淫亂，真實</a>
							<a class="genre" href="/genre/3">數位馬賽克</a>
							<a class="genre" href="/genre/4">接吻</a>
							<a class="genre" href="/genre/5">校服</a>
							<a class="genre" href="/genre/6">流汗</a>
						</div>
						<div>
							<span>女優:</span>
							<a class="actress" href="/actress/nanami-misaki">岬奈奈美</a>
							<a class="actress text-primary" href="/actor/2">Actor</a>
							<a class="actress" href="/actor/3">Actress B</a>
							<a class="text-primary actress" href="/actor/4">Another actor</a>
						</div>
					</div>
				</div>
			</body>
		</html>`))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return doc
}

func TestJavMenuCensorState(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name, links string
		want        *bool
	}{
		{"censored despite tag text", `<a class="genre" href="https://javmenu.com/censored/genre/1533">無碼破解</a>`, &no},
		{"uncensored series", `<a href="/uncensored/series/EVKuMilH">Series</a>`, &yes},
		{"uncensored maker", `<a href="/uncensored/maker/441">Studio</a>`, &yes},
		{"conflicting", `<a href="/uncensored/genre/1">A</a><a href="/censored/director/1">B</a>`, nil},
		{"unrelated path", `<a href="/actor/a?next=/uncensored/genre/1">Actor</a>`, nil},
		{"FC2", `<a href="/fc2/genre/1492">無碼</a>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := html.Parse(strings.NewReader(`<nav><a href="/censored/play">有碼</a></nav>
 <h1>Example</h1><div class="card rounded"><div class="card-body">
 <h5>影片資料</h5><div>` + tc.links + `</div></div></div>
 <a href="/uncensored/play">無碼</a>`))
			if err != nil {
				t.Fatal(err)
			}
			info := parseJavMenuMovieInfo(doc, DefaultBaseURL+"/ABC-001")
			if info == nil {
				t.Fatal("missing movie")
			}
			if (info.IsUncensored == nil) != (tc.want == nil) || tc.want != nil && *info.IsUncensored != *tc.want {
				t.Fatalf("IsUncensored=%v, want %v", info.IsUncensored, tc.want)
			}
		})
	}
}
