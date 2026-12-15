package ai

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"
)

// Operation selects the localized instructions for a task.
type Operation string

const (
	Rewrite        Operation = "rewrite"
	Polish         Operation = "polish"
	Shorten        Operation = "shorten"
	Expand         Operation = "expand"
	Translate      Operation = "translate"
	Continue       Operation = "continue"
	Custom         Operation = "custom"
	Summarize      Operation = "summarize"
	Question       Operation = "question"
	Formula        Operation = "formula"
	ExplainFormula Operation = "explainFormula"
	AnalyzeRange   Operation = "analyzeRange"

	summarizeSection Operation = "segment"
	mergeSummaries   Operation = "merge"
	questionPages    Operation = "questionPages"
	analyzeSection   Operation = "analyzeSection"
	mergeAnalyses    Operation = "mergeAnalyses"
)

// Task describes the operation, an optional user instruction (required for a
// question, custom edit, formula or translation target), and reference text
// surrounding the excerpt. The instruction is separate from document data.
type Task struct {
	Operation       Operation
	Instruction     string
	Context         string
	FormulaFeedback string
	pageCitations   bool
}

//go:embed prompts/*.json
var prompts embed.FS

var chinesePrompts = sync.OnceValue(func() map[Operation]string { return loadPrompts("zh") })
var englishPrompts = sync.OnceValue(func() map[Operation]string { return loadPrompts("en") })

func loadPrompts(language string) map[Operation]string {
	content, err := prompts.ReadFile("prompts/" + language + ".json")
	if err != nil {
		panic(err)
	}
	var result map[Operation]string
	if err := json.Unmarshal(content, &result); err != nil {
		panic(err)
	}
	return result
}

var escapeBlocks = strings.NewReplacer(
	"<document>", "‹document›", "</document>", "‹/document›",
	"<context>", "‹context›", "</context>", "‹/context›",
)

func promptRequest(templates map[Operation]string, task Task, source string, maxTokens int) Request {
	user := templates[task.Operation]
	if task.pageCitations {
		user += "\n" + templates[questionPages]
	}
	if task.Instruction != "" {
		user += "\n" + task.Instruction
	}
	if task.Operation == Formula && task.FormulaFeedback != "" {
		user += "\n" + templates["formulaFeedback"] + " " + task.FormulaFeedback
	}
	if task.Context != "" {
		user += "\n<context>\n" + escapeBlocks.Replace(task.Context) + "\n</context>"
	}
	user += "\n<document>\n" + escapeBlocks.Replace(source) + "\n</document>"
	return Request{
		Messages:  []Message{{Role: "system", Content: templates["system"]}, {Role: "user", Content: user}},
		MaxTokens: maxTokens,
	}
}
