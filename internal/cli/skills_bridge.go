// skills bridge (#56 A): report the host/executor split and print the thin
// project rule that joins them. Detection only. It never installs, upgrades,
// renames or overwrites the upstream executor, and it never calls a model.
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"beacon-go/internal/core"
	"beacon-go/skills"
)

func newSkillsBridgeCmd() *cobra.Command {
	var host, executorRoot, outPath, lockPath, checkLockPath string
	var write, strict, asJSON, outdated bool
	c := &cobra.Command{
		Use:   "bridge",
		Short: "Report the host/executor bridge and the thin project rule (detection only)",
		Long: "Inspect the host skill directory and one installed executor checkout, then\n" +
			"print the thin project rule that keeps the lane split: beacon owns the\n" +
			"requirement baseline, evidence and gates; the executor owns planning and\n" +
			"driving the real application. Nothing is installed, renamed or overwritten.\n" +
			"An executor root is never guessed: pass --executor-root or the report says absent.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if host == "" {
				detected, err := skills.DetectHost("")
				if err != nil {
					return fail(core.ReasonSkillInstallHostUnknown, "skills bridge", err.Error())
				}
				host = detected.Name
			}
			rep, err := skills.DetectBridge(host, "", executorRoot)
			if err != nil {
				return fail(core.ReasonSkillInstallHostUnknown, "skills bridge", err.Error())
			}
			if checkLockPath != "" && !outdated {
				lock, lerr := skills.LoadExecutorLock(checkLockPath)
				if lerr != nil {
					return fail(skills.LockAbsent, "skills bridge", lerr.Error())
				}
				check, cerr := skills.VerifyExecutorLock(executorRoot, lock)
				if cerr != nil {
					return fail(skills.LockAbsent, "skills bridge", cerr.Error())
				}
				if asJSON {
					if err := printJSON(cmd, check); err != nil {
						return err
					}
				} else {
					printLockCheck(cmd, check)
				}
				if !check.Match {
					return fail(skills.LockContentChanged, "skills bridge", "executor does not match the lock")
				}
				return nil
			}
			if lockPath != "" {
				lock, lerr := skills.BuildExecutorLock(executorRoot)
				if lerr != nil {
					return fail(skills.ReasonBridgeExecutorAbsent, "skills bridge", lerr.Error())
				}
				if werr := skills.WriteExecutorLock(lockPath, lock); werr != nil {
					return werr
				}
				if !asJSON {
					fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (version=%s commit=%s content=%s)\n",
						lockPath, dash(lock.Version), shortHash(lock.Commit), shortHash(lock.ContentSHA256))
				}
				if asJSON {
					return printJSON(cmd, lock)
				}
				return nil
			}
			if outdated {
				current := ""
				if checkLockPath != "" {
					lock, lerr := skills.LoadExecutorLock(checkLockPath)
					if lerr != nil {
						return fail(skills.LockAbsent, "skills bridge", lerr.Error())
					}
					current = lock.Version
				}
				rep := skills.ExecutorOutdated(executorRoot, current)
				if asJSON {
					if perr := printJSON(cmd, rep); perr != nil {
						return perr
					}
				} else {
					printOutdated(cmd, rep)
				}
				if !rep.Known {
					return fail(skills.LockAbsent, "skills bridge", rep.Reason)
				}
				return nil
			}
			if write {
				p := outPath
				if p == "" {
					p = filepath.Join(".beacon", "bridge", rep.Host+".md")
				}
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(p, []byte(rep.Contract), 0o644); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s (bridge rule; load it in the project's host instruction file)\n", p)
			}
			if asJSON {
				if perr := printJSON(cmd, rep); perr != nil {
					return perr
				}
			} else if !write {
				printBridge(cmd, rep)
			}
			if strict && rep.Verdict != "ready" {
				code := skills.ReasonBridgeExecutorAbsent
				if len(rep.ReasonCodes) > 0 {
					code = rep.ReasonCodes[0]
				}
				return fail(code, "skills bridge", "bridge is "+rep.Verdict)
			}
			return nil
		},
	}
	c.Flags().StringVar(&host, "host", "", "host name (default: first existing host skill directory)")
	c.Flags().StringVar(&executorRoot, "executor-root", "", "installed executor checkout to inspect (never guessed)")
	c.Flags().BoolVar(&write, "write", false, "write the thin bridge rule under .beacon/bridge/<host>.md")
	c.Flags().StringVar(&outPath, "out", "", "bridge rule path (default .beacon/bridge/<host>.md)")
	c.Flags().StringVar(&lockPath, "lock", "", "pin the executor into this lock file (composer.lock style)")
	c.Flags().StringVar(&checkLockPath, "check-lock", "", "fail when the executor no longer matches this lock file")
	c.Flags().BoolVar(&outdated, "outdated", false, "ask the upstream repository whether a newer tag exists")
	c.Flags().BoolVar(&strict, "strict", false, "fail when the bridge is not ready")
	c.Flags().BoolVar(&asJSON, "json", false, "emit one JSON document")
	return c
}

func printLockCheck(cmd *cobra.Command, check skills.LockCheck) {
	out := cmd.OutOrStdout()
	state := "match"
	if !check.Match {
		state = "drift"
	}
	fmt.Fprintf(out, "executor lock: %s (version=%s commit=%s)\n",
		state, dash(check.Installed.Version), shortHash(check.Installed.Commit))
	for _, change := range check.Changes {
		fmt.Fprintf(out, "  %-16s %s\n", change.Reason, change.Detail)
	}
}

func printBridge(cmd *cobra.Command, rep skills.BridgeReport) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "bridge: %s (host=%s)\n", rep.Verdict, rep.Host)
	fmt.Fprintf(out, "host dir: %s\n", rep.HostDir)
	fmt.Fprintf(out, "beacon skills installed: %d\n", len(rep.Beacon))
	if rep.Executor == nil {
		fmt.Fprintln(out, "executor: not detected (pass --executor-root)")
	} else {
		fmt.Fprintf(out, "executor: %s version=%s commit=%s\n", rep.Executor.Verdict, dash(rep.Executor.Version), dash(rep.Executor.Commit))
		for _, s := range rep.Executor.Surfaces {
			fmt.Fprintf(out, "  surface %-9s %3d  %s\n", s.Kind, s.Count, s.Path)
		}
		for _, kind := range rep.Executor.Missing {
			fmt.Fprintf(out, "  missing %s\n", kind)
		}
		for _, br := range rep.Executor.Broken {
			fmt.Fprintf(out, "  broken ref %s -> %s\n", br.Skill, br.Ref)
		}
	}
	for _, code := range rep.ReasonCodes {
		fmt.Fprintf(out, "reason: %s\n", code)
	}
	fmt.Fprintln(out, rep.LoadHint)
	fmt.Fprintln(out)
	fmt.Fprint(out, rep.Contract)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func printOutdated(cmd *cobra.Command, rep skills.OutdatedReport) {
	out := cmd.OutOrStdout()
	if !rep.Known {
		fmt.Fprintf(out, "executor outdated: unknown (%s)\n", rep.Reason)
		return
	}
	state := "outdated"
	if rep.UpToDate {
		state = "up to date"
	}
	fmt.Fprintf(out, "executor outdated: %s (current=%s latest=%s)\n", state, dash(rep.Current), dash(rep.Latest))
	fmt.Fprintf(out, "remote: %s\n", rep.Remote)
	if !rep.UpToDate {
		fmt.Fprintf(out, "available: %s\n", strings.Join(rep.Available, ", "))
		fmt.Fprintln(out, "upgrade stays with the upstream installer; re-run --lock afterwards")
	}
}
