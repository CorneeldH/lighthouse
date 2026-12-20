package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// usageArgs wraps an Args validator so that its error is a usage error (exit 2); nil and an error
// that is already an *exitError pass unchanged.
func usageArgs(v cobra.PositionalArgs) cobra.PositionalArgs {
	return func(c *cobra.Command, a []string) error {
		err := v(c, a)
		var ee *exitError
		if err == nil || errors.As(err, &ee) {
			return err
		}
		return usageErr(err)
	}
}

// usageExit makes cmd and every descendant report cobra's own usage errors as exit 2, as argparse
// does (cobra's default is 1): a bad flag, and an argument error from a non-nil Args. An error
// that is already an *exitError keeps its code; a nil Args stays nil. Errors from RunE are not
// touched. It returns cmd, so a constructor can end in `return usageExit(cmd)`.
//
// Call it only on a family without a FlagErrorFunc of its own: an existing one cannot be read, so
// it is overwritten on every descendant unconditionally. A command that has its own (or whose
// subtree has) must not call usageExit on itself, nor on a parent of it.
func usageExit(cmd *cobra.Command) *cobra.Command {
	usageSelf(cmd)
	for _, sub := range cmd.Commands() {
		usageExit(sub)
	}
	return cmd
}

// usageSelf makes cmd alone, without its descendants, report a bad flag and an Args error as exit 2.
// It is for a parent whose subcommands carry a FlagErrorFunc of their own, which usageExit would
// overwrite; a descendant without its own FlagErrorFunc inherits this one from cobra.
func usageSelf(cmd *cobra.Command) *cobra.Command {
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	if args := cmd.Args; args != nil {
		cmd.Args = usageArgs(args)
	}
	return cmd
}
