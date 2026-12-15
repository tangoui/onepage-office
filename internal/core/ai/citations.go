package ai

import (
	"regexp"
	"strconv"
	"sync"
)

var pageReferencePattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`\[第[ \t]*([0-9]+)[ \t]*[页頁]\]`)
})

// PageReference identifies a page citation by its byte range in the answer.
// Page is zero when the cited number cannot be represented as an int.
type PageReference struct {
	Start, End int
	Page       int
}

func PageReferences(answer string) []PageReference {
	var refs []PageReference
	for _, match := range pageReferencePattern().FindAllStringSubmatchIndex(answer, -1) {
		page, err := strconv.Atoi(answer[match[2]:match[3]])
		if err != nil {
			page = 0
		}
		refs = append(refs, PageReference{Start: match[0], End: match[1], Page: page})
	}
	return refs
}
