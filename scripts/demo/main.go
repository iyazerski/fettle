// Command demo renders the landing page's demo video with MyGo's render
// plugin. The Fettle panel in it is the app's own view (internal/ui), driven
// by the frame's time. Only the apps around it are mockups.
//
//	go run ./scripts/demo                            # docs/assets/demo-{light,dark}.mp4 and posters
//	go run ./scripts/demo -stills 4.8,14 -o /tmp/demo  # PNGs of frames at those seconds
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	stageW, stageH = 1200, 600 // DIPs, drawn at 2x
	fps            = 60
)

func main() {
	out := flag.String("o", "docs/assets", "directory for the videos and posters, or for the stills")
	only := flag.String("theme", "", "light or dark (both when empty)")
	stills := flag.String("stills", "", "seconds to draw as PNGs, comma separated")
	blur := flag.Int("blur", 6, "motion blur samples, 0 for none")
	flag.Parse()

	for _, dark := range []bool{false, true} {
		name := themeName(dark)
		if *only != "" && *only != name {
			continue
		}
		comp := composition(dark, *blur)
		if *stills != "" {
			for _, part := range strings.Split(*stills, ",") {
				sec, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
				if err != nil {
					log.Fatalf("bad still %q: %v", part, err)
				}
				img, err := render.Still(comp, int(math.Round(sec*fps)), render.Options{})
				if err != nil {
					log.Fatal(err)
				}
				writeImage(filepath.Join(*out, fmt.Sprintf("%s-%05.2f.png", name, sec)), img)
			}
			continue
		}
		if err := os.MkdirAll(*out, 0o755); err != nil {
			log.Fatal(err)
		}
		path := filepath.Join(*out, "demo-"+name+".mp4")
		master := filepath.Join(os.TempDir(), "fettle-demo-"+name+".mov")
		err := render.Video(context.Background(), comp, master, render.Options{
			Encoder: render.FFmpeg, Codec: render.ProRes, ConstantFrameRate: true,
			Progress: func(p render.Progress) {
				if p.Done%120 == 0 || p.Done == p.Frames {
					fmt.Printf("\r%s: %d/%d frames", name, p.Done, p.Frames)
				}
			},
		})
		fmt.Println()
		if err != nil {
			log.Fatal(err)
		}
		// aq-mode=3 spends bits on dark flat areas. Without it, soft shadows on
		// the dark theme turn into visible blocks. The same file is shared on
		// social media, so it errs toward quality over size.
		cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-i", master,
			"-c:v", "libx264", "-preset", "veryslow", "-crf", "18",
			"-x264-params", "aq-mode=3:deblock=-1,-1:colorprim=bt709:transfer=bt709:colormatrix=bt709",
			"-pix_fmt", "yuv420p", "-movflags", "+faststart", "-an", path)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatalf("encoding %s: %v", path, err)
		}
		os.Remove(master)
		poster, err := render.Still(composition(dark, 0), 0, render.Options{})
		if err != nil {
			log.Fatal(err)
		}
		writeImage(filepath.Join(*out, "demo-"+name+"-poster.jpg"), poster)
	}
}

func themeName(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

func composition(dark bool, blur int) render.Composition {
	th := themeFor(dark)
	return render.Composition{
		Width: stageW * 2, Height: stageH * 2, Scale: 2, FPS: fps,
		Frames: int(math.Round(T.end * fps)), Dark: dark, Background: th.bg,
		MotionBlur: render.MotionBlur{Samples: blur},
		View: func(f render.Frame) {
			v := &vid{f: f, th: th}
			v.stage()
		},
	}
}

func writeImage(path string, img *image.RGBA) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if strings.HasSuffix(path, ".jpg") {
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: 88})
	} else {
		err = png.Encode(f, img)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// vid is one build of the view. A view runs once per render worker, so
// per-build state lives here, never in globals.
type vid struct {
	f     render.Frame
	th    theme
	panel *panel
}

func (v *vid) t() float64 { return v.f.Seconds() }

func (v *vid) dyn(fn func(t float64) s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr { return fn(v.t()) })
}

func (v *vid) during(a, b float64, body func()) {
	ui.Show(func() bool { t := v.t(); return t >= a && t < b }, body)
}

func clamp(x float64) float64      { return math.Min(1, math.Max(0, x)) }
func lerp(a, b, t float64) float64 { return a + (b-a)*t }
func prog(t, a, b float64) float64 { return clamp((t - a) / (b - a)) }
func f32(x float64) float32        { return float32(x) }

func outCubic(t float64) float64 { return 1 - math.Pow(1-t, 3) }
func inOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

// fade is 0 before a, 1 from a+d until b, and 0 again after b+d.
func fade(t, a, b, d float64) float64 {
	return math.Min(prog(t, a, a+d), 1-prog(t, b, b+d))
}

func abs(x, y float64) s.Attr {
	return s.Of(s.Position(s.Absolute), s.Left(f32(x)), s.Top(f32(y)))
}

var full = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill))
