package avatar

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v3danth/free-chat/internal/user"
)

// Every flag a person can pick (user.Flags) has colours here, and nothing
// here is a flag they cannot pick.
func TestFlagsMatchTheUserList(t *testing.T) {
	if len(user.Flags) != len(flagStripes) {
		t.Fatalf("%d flags to pick, %d to draw", len(user.Flags), len(flagStripes))
	}
	for _, f := range user.Flags {
		if _, ok := flagStripes[f]; !ok {
			t.Errorf("flag %q has no colours", f)
		}
	}
}

// A flag face is the flag: its stripes are on the mask, the gender colour
// is not, and no finish is drawn over it.
func TestFlagFaceWearsTheFlag(t *testing.T) {
	svg := string(FaceSVG(For3("maya", "flag-trans")))
	for _, c := range []string{"#5bcefa", "#f5a9b8", "#ffffff"} {
		if !strings.Contains(strings.ToLower(svg), c) {
			t.Errorf("trans face has no %s", c)
		}
	}
	if strings.Contains(svg, genderColours["female"]) || strings.Contains(svg, "url(#") {
		t.Error("a flag face shows the gender colour or a finish")
	}
	if string(FaceSVG(For3("maya", "flag-trans"))) != svg {
		t.Error("the same name and flag drew two faces")
	}
}

// Dark stripes are lifted to stand 3:1 on the scene; light ones are kept.
func TestVisibleLiftsOnlyDarkStripes(t *testing.T) {
	for _, c := range []string{"#000000", "#750787", "#0038A8", "#3D1A78", "#2C2C2C"} {
		if got := visible(c); contrast(got, sceneBg) < 3 {
			t.Errorf("visible(%s) = %s, contrast %.2f", c, got, contrast(got, sceneBg))
		}
	}
	if got := visible("#5BCEFA"); got != "#5BCEFA" {
		t.Errorf("a light stripe changed: %s", got)
	}
}

func TestFlagAddress(t *testing.T) {
	if got, want := URLV3("Maya", "female", "trans"), "/avatar/v3/flag-trans/maya"; got != want {
		t.Errorf("URLV3 = %s, want %s", got, want)
	}
	if got, want := URLV3("Maya", "female", ""), "/avatar/v3/female/maya"; got != want {
		t.Errorf("URLV3 = %s, want %s", got, want)
	}
	mux := http.NewServeMux()
	Routes(mux)
	for path, code := range map[string]int{"/avatar/v3/flag-bi/maya": 200, "/avatar/v3/flag-pirate/maya": 400} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != code {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, code)
		}
	}
}
