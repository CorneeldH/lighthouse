package cli

import (
	"fmt"
	"io"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
)

var measureKinds = []questionstat.Kind{questionstat.KindTechnical, questionstat.KindInteraction, questionstat.KindModel, questionstat.KindUnknown}

// renderMeasure prints counts and row numbers only: never the text of a question, an option or an
// answer.
func renderMeasure(out io.Writer, r questionstat.Report, items []questionstat.Item, sampleN int) error {
	if _, err := fmt.Fprintf(out, "prompt_version: %s\n", questionstat.PromptVersion); err != nil {
		return err
	}
	for _, k := range measureKinds {
		kr := r.Kinds[k]
		line := fmt.Sprintf("kind %s:", k)
		for _, o := range questionstat.Outcomes {
			line += fmt.Sprintf(" %s=%d", o, kr.Counts[o])
		}
		line += fmt.Sprintf(" total=%d agreed=%d", kr.Total(), kr.Agreed)
		if kr.Verdict != "" {
			line += " verdict=" + string(kr.Verdict)
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "own_text rows: %d\n", len(r.OwnText)); err != nil {
		return err
	}
	if sampleN <= 0 {
		return nil
	}
	return renderSample(out, r, items, sampleN)
}

// renderSample lists up to n own_text rows, chosen with a fixed seed, by row number and id. The
// id is a session and tool-use id, no text.
func renderSample(out io.Writer, r questionstat.Report, items []questionstat.Item, n int) error {
	rowOf := map[string]int{}
	var own []questionstat.Item
	for _, row := range r.OwnText {
		rowOf[row.ID] = row.Row
	}
	idOf := map[int]string{}
	for id, row := range rowOf {
		idOf[row] = id
	}
	for _, it := range items {
		if _, ok := rowOf[it.ID]; ok {
			own = append(own, it)
		}
	}
	picked := questionstat.ChatSample(own, n, sampleSeed)
	rows := make([]int, 0, len(picked))
	for _, it := range picked {
		rows = append(rows, rowOf[it.ID])
	}
	slices.Sort(rows)
	if _, err := fmt.Fprintf(out, "sample: %d of %d own_text rows\n", len(rows), len(own)); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(out, "sample row %d id %s\n", row, idOf[row]); err != nil {
			return err
		}
	}
	return nil
}
