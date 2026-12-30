package render_test

import (
	"testing"
	"time"

	"github.com/dlclark/regexp2/v2"

	"github.com/rednafi/rexdiff/internal/render"
	"github.com/rednafi/rexdiff/internal/testgit"
)

func TestMain(m *testing.M) {
	// regexp2 runs one clock goroutine for the whole process. Start it
	// here, so that no synctest bubble owns it.
	re := regexp2.MustCompile("x", regexp2.None)
	re.MatchTimeout = 24 * time.Hour
	_, _ = re.MatchString("x")
	testgit.Main(m)
}

func fileOptions(o render.Options) render.Options {
	return render.Options{Width: o.Width, ScrollX: o.ScrollX, Wrap: o.Wrap, Cache: o.Cache}
}
