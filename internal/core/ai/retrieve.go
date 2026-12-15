package ai

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (p Plan) prepareQuestion(task Task, sections []Section, budget int) (Plan, error) {
	empty := promptRequest(p.templates, task, "", 0)
	weightLimit := (budget - requestTokens(empty)) * 40 / 11
	if weightLimit < 4 || len(sections) == 0 {
		return Plan{}, ErrContextLimit
	}
	terms := keywords(task.Instruction)
	type candidate struct{ position, score int }
	parts := splitSections(sections, weightLimit)
	ranked := make([]candidate, len(parts))
	for i, section := range parts {
		score := 0
		for term := range keywords(section.Text) {
			if terms[term] {
				score++
			}
		}
		ranked[i] = candidate{i, score}
	}
	slices.SortStableFunc(ranked, func(a, b candidate) int { return cmp.Compare(b.score, a.score) })
	var indices []int
	remaining := weightLimit
	for _, item := range ranked {
		if len(indices) > 0 && item.score == 0 {
			break
		}
		cost := tokenWeight(parts[item.position].Text)
		if len(indices) > 0 {
			cost += 2
		}
		if cost <= remaining {
			indices = append(indices, item.position)
			remaining -= cost
		}
	}
	slices.Sort(indices)
	selected := make([]Section, 0, len(indices))
	for _, index := range indices {
		section := parts[index]
		selected = append(selected, section)
		if section.Page > 0 {
			p.pages = append(p.pages, section.Page)
		}
	}
	slices.Sort(p.pages)
	p.pages = slices.Compact(p.pages)
	source := joinSections(selected)
	p.requests = []Request{promptRequest(p.templates, task, source, reservedTokens)}
	p.characters = utf8.RuneCountInString(source) + utf8.RuneCountInString(task.Context)
	return p, nil
}

// Use whole words in space-delimited scripts and adjacent pairs in CJK text.
func keywords(text string) map[string]bool {
	result := make(map[string]bool)
	var word strings.Builder
	var previous rune
	flush := func() {
		if word.Len() > 1 {
			switch word.String() {
			case "the", "of", "an", "and", "is", "to", "in", "what", "are", "how", "does", "was":
			default:
				result[word.String()] = true
			}
		}
		word.Reset()
	}
	for _, r := range text {
		r = unicode.ToLower(r)
		switch {
		case runeWeight(r) == 4:
			flush()
			if previous != 0 {
				result[string([]rune{previous, r})] = true
			}
			previous = r
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			previous = 0
			word.WriteRune(r)
		default:
			previous = 0
			flush()
		}
	}
	flush()
	if r := []rune(strings.TrimSpace(text)); len(r) == 1 && runeWeight(r[0]) == 4 {
		result[string(r)] = true
	}
	return result
}
