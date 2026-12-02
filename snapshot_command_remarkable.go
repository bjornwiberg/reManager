//go:build remarkable

package main

import (
	"context"
	"errors"
	"fmt"

	"strings"

	"reManager/internal/snapshot"
)

// snapshotCommand is how the snapshot commands are run over SSH, for when the interface, and with it veManager, does not come up.
const snapshotCommand = "/home/root/xovi/exthome/appload/vemanager/backend/entry snapshot"

const snapshotUsage = `usage: ` + snapshotCommand + ` <command>

  list                 the snapshots, newest first (* is the known good one)
  show <id>            what restoring it would change
  create               take a snapshot of the mods installed now
  restore <id>         put that set of mods back; <id> can be known-good or last
  known-good <id>      make it the known good snapshot
  delete <id>          delete it (and the saved package files only it used)`

func runSnapshotCommand(args []string) error {
	dir, err := configDir()
	if err != nil {
		return err
	}
	store := snapshotStore(dir)
	ctx := context.Background()
	progress := func(step string) { fmt.Println(step + "…") }
	arg := func() (string, error) {
		if len(args) < 2 {
			return "", errors.New(snapshotUsage)
		}
		return args[1], nil
	}
	if len(args) == 0 {
		return errors.New(snapshotUsage)
	}
	switch args[0] {
	case "list":
		snaps := store.List()
		if len(snaps) == 0 {
			fmt.Println("No snapshots yet. veManager takes one before every change it applies; take one now with: " + snapshotCommand + " create")
		}
		for _, s := range snaps {
			mark := " "
			if s.KnownGood {
				mark = "*"
			}
			fmt.Printf("%s %s  %-10s  %d mods  OS %s\n", mark, s.ID, s.Reason, len(s.Packages), s.OS)
		}
	case "show":
		id, err := arg()
		if err != nil {
			return err
		}
		s, err := store.Get(id)
		if err != nil {
			return err
		}
		d, err := store.Diff(s)
		if err != nil {
			return err
		}
		printDiff(d)
	case "create":
		s, err := store.Create(ctx, "manual", progress)
		if err != nil {
			return err
		}
		fmt.Printf("Took snapshot %s (%d mods).\n", s.ID, len(s.Packages))
		if len(s.Unsaved) > 0 {
			fmt.Println("Not saved, so a restore takes the newest from Vellum: " + strings.Join(s.Unsaved, ", "))
		}
	case "restore":
		id, err := arg()
		if err != nil {
			return err
		}
		s, err := store.Get(id)
		if err != nil {
			return err
		}
		d, err := store.Diff(s)
		if err != nil {
			return err
		}
		if d.Empty() {
			fmt.Println("The installed mods already match " + s.ID + ".")
			return nil
		}
		printDiff(d)
		store.Hold(s.ID)
		if _, err := store.Create(ctx, "pre-restore", progress); err != nil {
			fmt.Println("Note: could not save the current mods first: " + err.Error())
		}
		notes, err := store.Restore(ctx, s, true, progress)
		store.Hold("")
		store.Prune()
		for _, n := range notes {
			fmt.Println("Note: " + n)
		}
		if err != nil {
			return err
		}
		fmt.Println("Restored " + s.ID + ".")
	case "delete":
		id, err := arg()
		if err != nil {
			return err
		}
		if err := store.Delete(id); err != nil {
			return err
		}
		fmt.Println("Deleted " + id + ".")
	case "known-good":
		id, err := arg()
		if err != nil {
			return err
		}
		return store.MarkKnownGood(id)
	default:
		return errors.New(snapshotUsage)
	}
	return nil
}

func printDiff(d snapshot.Diff) {
	if d.Empty() {
		fmt.Println("No changes: the installed mods match the snapshot.")
		return
	}
	for _, c := range d.Install {
		if c.From == "" {
			fmt.Printf("  install  %s %s\n", c.Name, c.To)
		} else {
			fmt.Printf("  change   %s %s -> %s\n", c.Name, c.From, c.To)
		}
	}
	for _, name := range d.Remove {
		fmt.Printf("  remove   %s\n", name)
	}
}
