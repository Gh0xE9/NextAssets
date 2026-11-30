package scanner

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// MaxScreenshotBytes keeps screenshots small enough to store with the asset.
const MaxScreenshotBytes = 600 << 10

func chromePath() string {
	if p := os.Getenv("CHROME_PATH"); p != "" {
		return p
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// Screenshot renders url in headless Chromium and returns a data: URL (JPEG).
// It returns "" without error when no browser is installed.
func Screenshot(parent context.Context, url string) (string, error) {
	path := chromePath()
	if path == "" {
		return "", nil
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(path),
		chromedp.Flag("ignore-certificate-errors", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.WindowSize(1280, 800),
	)
	actx, cancelA := chromedp.NewExecAllocator(parent, opts...)
	defer cancelA()
	cctx, cancelC := chromedp.NewContext(actx)
	defer cancelC()
	tctx, cancelT := context.WithTimeout(cctx, 20*time.Second)
	defer cancelT()

	var buf []byte
	if err := chromedp.Run(tctx,
		chromedp.Navigate(url),
		chromedp.Sleep(1200*time.Millisecond),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var err error
			buf, err = page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatJpeg).WithQuality(60).Do(ctx)
			return err
		}),
	); err != nil {
		return "", err
	}
	if len(buf) == 0 || len(buf) > MaxScreenshotBytes {
		return "", nil
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf), nil
}
