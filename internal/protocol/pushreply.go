package protocol

import "strings"

// pusherCommand names the workflow pusher in the header of its 🤖 Vraag.
const pusherCommand = "push-workflows"

// PushReply is what tick says to an answer on a pusher 🤖 Vraag that started nothing: the fields
// of the Vraag it answers, so the reply is the open pusher Vraag in its turn.
type PushReply struct {
	SHA, Worktree, Branch, After, Lane, Step string
	Question                                 string // comment URL of the original Vraag with the diff
	Line                                     string // what tick made of the answer (heading key resolved by caller)
	Command                                  string // the push command, "" when none
}

// RenderPushReply renders the reply as a sessionless 🤖 Vraag of the pusher: the header with the
// Vraag's fields and vraag: (the original Vraag), what tick made of the answer, the answers that
// work, the push command and a link to the Vraag. No diff: the link names where it stands.
func RenderPushReply(r PushReply, language string) string {
	h := func(key string) string { return Heading(key, language) }
	lines := []string{Robot + " " + h("kind_question") + " · " + pusherCommand,
		"need: " + NeedDo, "sha: " + headerLine(r.SHA), "worktree: " + headerLine(r.Worktree), "branch: " + headerLine(r.Branch)}
	if r.After != "" {
		lines = append(lines, "after: "+headerLine(r.After))
	}
	if r.Lane != "" {
		lines = append(lines, "lane: "+headerLine(r.Lane))
	}
	lines = append(lines, "step: "+headerLine(r.Step))
	if r.Question != "" {
		lines = append(lines, "vraag: "+headerLine(r.Question))
	}
	lines = append(lines, "", clean(r.Line), "", h("reply_push_works"))
	if r.Command != "" {
		lines = append(lines, "", "**"+h("question_push_command")+":**")
		lines = append(lines, codeBlock(r.Command)...)
	}
	if r.Question != "" {
		lines = append(lines, "", "["+h("reply_push_link")+"]("+headerLine(r.Question)+")")
	}
	return strings.Join(lines, "\n")
}

// headerLine keeps a header value on its own line and out of a session footer.
func headerLine(value string) string {
	return strings.Join(strings.Fields(clean(value)), " ")
}

// RenderPushRepair renders tick's 🤖 Herstel for a human no to a pusher Vraag: the header with the
// Vraag's worktree, branch, after, lane and step and no session footer (as the pusher's own
// Herstel, so repairResume takes it), the step, the human's reason in a text block (the reason a
// repair resume carries) and a link to the Vraag. SHA, Line and Command of r are not used.
func RenderPushRepair(r PushReply, reason, language string) string {
	h := func(key string) string { return Heading(key, language) }
	lines := []string{Robot + " " + h("kind_repair"), "worktree: " + headerLine(r.Worktree), "branch: " + headerLine(r.Branch)}
	if r.After != "" {
		lines = append(lines, "after: "+headerLine(r.After))
	}
	if r.Lane != "" {
		lines = append(lines, "lane: "+headerLine(r.Lane))
	}
	lines = append(lines, "step: "+headerLine(r.Step), "", "**"+h("question_push_step")+":** "+headerLine(r.Step))
	lines = append(lines, textBlock(reason)...)
	if r.Question != "" {
		lines = append(lines, "", "["+h("reply_push_link")+"]("+headerLine(r.Question)+")")
	}
	return strings.Join(lines, "\n")
}

// textBlock is text in a ```text block whose fence is longer than every run of backticks in it,
// with a footer tag neutralised, so neither can end the block or the comment early.
func textBlock(text string) []string {
	block := codeBlock(strings.ReplaceAll(strings.TrimSpace(text), "<sub>", "&lt;sub&gt;"))
	block[0] = strings.TrimSuffix(block[0], "bash") + "text"
	return block
}
