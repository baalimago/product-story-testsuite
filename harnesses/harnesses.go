// Package harnesses links every agent harness into psts. Each harness is
// its own package in a folder here and registers itself with
// internal/harness; this file only imports them. One line per harness, so
// harnesses can be added in parallel.
package harnesses

import (
	_ "github.com/baalimago/product-story-testsuite/harnesses/clai"
	_ "github.com/baalimago/product-story-testsuite/harnesses/claude-code"
	_ "github.com/baalimago/product-story-testsuite/harnesses/codex"
	_ "github.com/baalimago/product-story-testsuite/harnesses/deepseek"
	_ "github.com/baalimago/product-story-testsuite/harnesses/gemini"
	_ "github.com/baalimago/product-story-testsuite/harnesses/kimi"
	_ "github.com/baalimago/product-story-testsuite/harnesses/opencode"
	_ "github.com/baalimago/product-story-testsuite/harnesses/pi"
	_ "github.com/baalimago/product-story-testsuite/harnesses/qwen-code"
)
