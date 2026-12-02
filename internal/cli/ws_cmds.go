package cli

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/jaack4/tasker/internal/store"
)

func newWsCmd(openStore func() (*store.Store, error)) *cobra.Command {
	wsCmd := &cobra.Command{
		Use:     "ws",
		Aliases: []string{"workspace", "workspaces"},
		Short:   "Manage workspaces (folders)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWsList(cmd, openStore, false)
		},
	}

	var listJSON bool
	listCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List all workspaces",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWsList(cmd, openStore, listJSON)
		},
	}
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Output JSON")

	var addColor string
	addCmd := &cobra.Command{
		Use:     "add <name>",
		Aliases: []string{"new", "create"},
		Short:   "Create a workspace",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			w, err := s.CreateWorkspace(args[0], addColor)
			if err != nil {
				return err
			}
			dot := lipgloss.NewStyle().Foreground(lipgloss.Color(w.Color)).Render("●")
			fmt.Fprintf(cmd.OutOrStdout(), "%s Created workspace %s %s\n", cliSuccess.Render("+"), dot, cliBold.Render(w.Name))
			return nil
		},
	}
	addCmd.Flags().StringVar(&addColor, "color", "", "Optional hex accent color (e.g. #34D399)")

	var renameColor string
	renameCmd := &cobra.Command{
		Use:   "rename <old-name> <new-name>",
		Short: "Rename a workspace",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			w, err := s.GetWorkspaceByName(args[0])
			if err != nil {
				return err
			}
			updated, err := s.RenameWorkspace(w.ID, args[1], renameColor)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Renamed workspace %q → %q\n", w.Name, updated.Name)
			return nil
		},
	}
	renameCmd.Flags().StringVar(&renameColor, "color", "", "Optional new hex accent color")

	rmCmd := &cobra.Command{
		Use:     "rm <name>",
		Aliases: []string{"delete", "del"},
		Short:   "Delete a workspace (tasks are moved safely to Inbox)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := openStore()
			if err != nil {
				return err
			}
			defer s.Close()

			w, err := s.GetWorkspaceByName(args[0])
			if err != nil {
				return err
			}
			if err := s.DeleteWorkspace(w.ID); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deleted workspace %q (existing tasks moved to Inbox)\n", w.Name)
			return nil
		},
	}

	wsCmd.AddCommand(listCmd, addCmd, renameCmd, rmCmd)
	return wsCmd
}

func runWsList(cmd *cobra.Command, openStore func() (*store.Store, error), asJSON bool) error {
	s, err := openStore()
	if err != nil {
		return err
	}
	defer s.Close()

	ws, err := s.ListWorkspaces()
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), ws)
	}
	out := cmd.OutOrStdout()
	for _, w := range ws {
		dot := lipgloss.NewStyle().Foreground(lipgloss.Color(w.Color)).Render("●")
		fmt.Fprintf(out, "  %s %-18s  %s  %s\n",
			dot,
			cliBold.Render(w.Name),
			cliMuted.Render(fmt.Sprintf("%d active", w.ActiveCount)),
			cliSuccess.Render(fmt.Sprintf("✓ %d done", w.DoneCount)),
		)
	}
	return nil
}
