package report

import (
	"fmt"
	"time"
)

type Output func(width int) string

func Text(text string) Output {
	return func(int) string { return text }
}

func Tokens(tokens int64) string {
	switch {
	case tokens >= 1_000_000:
		return fmt.Sprintf("%.1fm", float64(tokens)/1_000_000)
	case tokens >= 1_000:
		return fmt.Sprintf("%.1fk", float64(tokens)/1_000)
	default:
		return fmt.Sprintf("%d", tokens)
	}
}

func Count(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", count, noun)
}

func Duration(elapsed time.Duration) string {
	if elapsed > 0 && elapsed < time.Second {
		return "<1s"
	}

	seconds := max(0, int(elapsed/time.Second))
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}

	if seconds < 3600 {
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	}

	return fmt.Sprintf("%dh %dm", seconds/3600, seconds/60%60)
}
