// Package plan contains synk's decision logic as pure functions (architecture guideline L7).
package plan

import "strings"

const (
	blockBegin = "# >>> synk (managed block, do not edit)"
	blockEnd   = "# <<< synk"
)

// ManagedBlock wraps lines in synk's begin/end markers.
func ManagedBlock(lines []string) string {
	var b strings.Builder
	b.WriteString(blockBegin + "\n")
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	b.WriteString(blockEnd + "\n")
	return b.String()
}

// UpsertManagedBlock returns content with synk's managed block replaced by block,
// or block appended if content has none. Everything outside the block is kept as is.
// Applying the same block twice yields the same result (idempotent).
func UpsertManagedBlock(content, block string) string {
	start := strings.Index(content, blockBegin)
	if start >= 0 {
		if rel := strings.Index(content[start:], blockEnd); rel >= 0 {
			end := start + rel + len(blockEnd)
			if end < len(content) && content[end] == '\n' {
				end++
			}
			return content[:start] + block + content[end:]
		}
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if content != "" {
		content += "\n"
	}
	return content + block
}
