package product_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/product"
)

func TestFilesOutsideGoSayTheSame(t *testing.T) {
	// The callers that put it after "Shade:" lower the capital and drop the full stop.
	tagline := strings.TrimSuffix(strings.ToLower(product.Tagline[:1])+product.Tagline[1:], ".")
	for path, wants := range map[string][]string{
		"build/versioninfo.json":                        {tagline},
		"build/package/nfpm.yaml":                       {product.Tagline, product.Description},
		"internal/provisiond/account/message.html.tmpl": {product.Tagline},
		"internal/provisiond/account/message.txt.tmpl":  {tagline},
		"panel/lib/product.ts":                          {product.Tagline, product.Description},
		"site/public/index.html":                        {tagline, product.Description},
		"README.md":                                     {product.Tagline, product.Description},
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
	}
}
